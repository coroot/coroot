package watchers

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/coroot/coroot/clickhouse"
	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/prom"
	"github.com/coroot/coroot/timeseries"
	"github.com/coroot/coroot/utils"
	"k8s.io/klog"
)

const (
	dataSourceProbeTimeout = 30 * time.Second
	alertDetailDescription = "Description"
)

type dataSourceFailure struct {
	project string
	source  string
	err     string
	since   timeseries.Time
}

type DataSources struct {
	globalPrometheus *db.IntegrationPrometheus
	globalClickHouse *db.IntegrationClickhouse

	lock     sync.Mutex
	probing  bool
	failures map[db.ProjectId][]dataSourceFailure
}

func NewDataSources(globalPrometheus *db.IntegrationPrometheus, globalClickHouse *db.IntegrationClickhouse) *DataSources {
	return &DataSources{globalPrometheus: globalPrometheus, globalClickHouse: globalClickHouse}
}

func (ds *DataSources) Probe(projects map[string]*db.Project) {
	ds.lock.Lock()
	defer ds.lock.Unlock()
	if ds.probing {
		return
	}
	ds.probing = true
	go func() {
		failures := map[db.ProjectId][]dataSourceFailure{}
		var lock sync.Mutex
		var wg sync.WaitGroup
		for _, p := range projects {
			if p.Multicluster() {
				continue
			}
			wg.Go(func() {
				fs := ds.probe(p)
				lock.Lock()
				failures[p.Id] = fs
				lock.Unlock()
			})
		}
		wg.Wait()
		ds.lock.Lock()
		now := timeseries.Now()
		for id, fs := range failures {
			for i := range fs {
				fs[i].since = now
				for _, prev := range ds.failures[id] {
					if prev.source == fs[i].source {
						fs[i].since = prev.since
					}
				}
			}
		}
		ds.failures = failures
		ds.probing = false
		ds.lock.Unlock()
	}()
}

func (ds *DataSources) probe(p *db.Project) []dataSourceFailure {
	ctx, cancel := context.WithTimeout(context.Background(), dataSourceProbeTimeout)
	defer cancel()
	var res []dataSourceFailure
	if cfg := p.PrometheusConfig(ds.globalPrometheus); cfg.Url != "" || cfg.UseClickHouse {
		c, err := prom.NewClient(cfg, p.ClickHouseConfig(ds.globalClickHouse))
		if err == nil {
			err = c.Ping(ctx)
			c.Close()
		}
		if err != nil {
			res = append(res, dataSourceFailure{project: p.Name, source: "Prometheus", err: err.Error()})
		}
	}
	if cfg := p.ClickHouseConfig(ds.globalClickHouse); cfg != nil {
		c, err := clickhouse.NewClient(cfg, p)
		if err == nil {
			err = c.Ping(ctx)
			_ = c.Close()
		}
		if err != nil {
			res = append(res, dataSourceFailure{project: p.Name, source: "ClickHouse", err: err.Error()})
		}
	}
	return res
}

func (ds *DataSources) projectFailures(project *db.Project, projects map[string]*db.Project) ([]dataSourceFailure, bool) {
	ds.lock.Lock()
	defer ds.lock.Unlock()
	if !project.Multicluster() {
		fs, ok := ds.failures[project.Id]
		return fs, ok
	}
	var res []dataSourceFailure
	for _, mp := range project.Settings.MemberProjects {
		p := projects[mp]
		if p == nil {
			continue
		}
		fs, ok := ds.failures[p.Id]
		if !ok {
			return nil, false
		}
		res = append(res, fs...)
	}
	return res, true
}

func (w *Alerts) CheckDataSources(project *db.Project, failures []dataSourceFailure) {
	rules, err := w.db.GetAlertingRules(project.Id)
	if err != nil {
		klog.Errorln("failed to get alerting rules:", err)
		return
	}
	now := timeseries.Now()
	for _, rule := range rules {
		if rule.Source.Type != model.AlertSourceTypeDataSources {
			continue
		}
		active := map[string]bool{}
		if rule.Enabled {
			for _, f := range failures {
				active[w.evaluateDataSourceAlert(project, rule, f, now)] = true
			}
		}
		alerts, err := w.db.GetLatestAlertsByRule(project.Id, string(rule.Id))
		if err != nil {
			klog.Errorln("failed to get alerts for rule:", err)
			continue
		}
		for _, a := range alerts {
			if active[a.Fingerprint] || a.Suppressed {
				continue
			}
			if rule.Enabled && rule.KeepFiringFor > 0 && now.Sub(a.UpdatedAt) < rule.KeepFiringFor {
				continue
			}
			a.ResolvedAt = now
			if err := w.db.ResolveAlert(project.Id, a.Id, now); err != nil {
				klog.Errorln("failed to resolve data source alert:", err)
			} else if a.ManuallyResolvedAt == 0 {
				w.notifier.Enqueue(project, nil, a, rule, now)
			}
		}
	}
}

func (w *Alerts) evaluateDataSourceAlert(project *db.Project, rule *model.AlertingRule, f dataSourceFailure, now timeseries.Time) string {
	fingerprint := calcFingerprint(string(rule.Id), "", map[string]string{"project": f.project, "source": f.source})
	existing, err := w.db.GetActiveOrSuppressedAlertByFingerprint(project.Id, fingerprint)
	if err != nil {
		klog.Errorln("failed to get alert:", err)
		return fingerprint
	}
	if existing != nil && existing.Suppressed {
		return fingerprint
	}
	severity := rule.Severity
	if severity == model.UNKNOWN {
		severity = model.WARNING
	}
	summary := f.source + " is unavailable"
	if f.project != project.Name {
		summary = fmt.Sprintf("%s of the member project %s is unavailable", f.source, f.project)
	}
	details := []model.AlertDetail{{Name: "Cluster", Value: f.project}}
	if rule.Templates.Description != "" {
		details = append(details, model.AlertDetail{Name: alertDetailDescription, Value: rule.Templates.Description})
	}
	details = append(details, model.AlertDetail{Name: "Error", Value: utils.Truncate(f.err, alertDetailValueMaxLen), Code: true})

	if existing != nil {
		existing.Severity = severity
		existing.Summary = summary
		existing.Details = details
		if err := w.db.UpdateAlert(project.Id, existing); err != nil {
			klog.Errorln("failed to update data source alert:", err)
		}
		return fingerprint
	}
	if now.Sub(f.since) < rule.For {
		return fingerprint
	}
	alert := &model.Alert{
		Id:            utils.NanoId(12),
		Fingerprint:   fingerprint,
		RuleId:        string(rule.Id),
		ProjectId:     string(project.Id),
		ApplicationId: model.ApplicationIdZero,
		Severity:      severity,
		Summary:       summary,
		Details:       details,
	}
	if err := w.db.CreateAlert(project.Id, alert); err != nil {
		klog.Errorln("failed to create data source alert:", err)
	} else {
		w.notifier.Enqueue(project, nil, alert, rule, now)
	}
	return fingerprint
}
