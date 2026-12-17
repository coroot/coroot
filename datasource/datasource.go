package datasource

import (
	"context"
	"errors"
	"fmt"

	"github.com/coroot/coroot/clickhouse"
	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/prom"
	"github.com/coroot/coroot/timeseries"
	"k8s.io/klog"
)

var errMulticluster = errors.New("a multicluster project reads through its member projects")

type DataSource interface {
	Info() Info
	Metrics() (prom.Client, error)
	Reader() (Reader, error)
	Sink() Sink
	Members() []DataSource
}

type Info struct {
	Project               string              `json:"project"`
	Type                  db.DataSourceType   `json:"type"`
	Global                bool                `json:"global"`
	Remote                string              `json:"remote,omitempty"`
	Members               []string            `json:"members,omitempty"`
	Configured            bool                `json:"configured"`
	RefreshInterval       timeseries.Duration `json:"refresh_interval"`
	RefreshIntervalGlobal bool                `json:"refresh_interval_global"`
}

type Sink struct {
	RemoteWrite         *Endpoint
	MetricsInClickHouse bool
	ClickHouse          *db.IntegrationClickhouse
}

type Global struct {
	Prometheus *db.IntegrationPrometheus
	ClickHouse *db.IntegrationClickhouse
}

type Resolver struct {
	db     *db.DB
	global Global
}

func NewResolver(database *db.DB, global Global) *Resolver {
	return &Resolver{db: database, global: global}
}

func (r *Resolver) Global() Global {
	return r.global
}

func (r *Resolver) Get(p *db.Project) DataSource {
	switch {
	case p.Multicluster():
		return &memberProjects{r: r, project: p}
	case p.Settings.RemoteCoroot != nil:
		return &remoteCoroot{project: p, cfg: p.Settings.RemoteCoroot}
	}
	promCfg := r.PrometheusConfig(p)
	t := Type(p)
	if promCfg.Global {
		t = db.DataSourcePrometheusClickHouse
		if promCfg.UseClickHouse {
			t = db.DataSourceClickHouse
		}
	}
	if t == db.DataSourceClickHouse {
		return &clickHouseOnly{project: p, prom: promCfg, ch: r.ClickHouseConfig(p), global: promCfg.Global}
	}
	return &prometheusClickHouse{project: p, prom: promCfg, ch: r.ClickHouseConfig(p), global: promCfg.Global}
}

func Type(p *db.Project) db.DataSourceType {
	switch {
	case p.Settings.DataSource != "":
		return p.Settings.DataSource
	case p.Prometheus.UseClickHouse:
		return db.DataSourceClickHouse
	}
	return db.DataSourcePrometheusClickHouse
}

func (r *Resolver) PrometheusConfig(p *db.Project) *db.IntegrationPrometheus {
	cfg := p.Prometheus
	if p.Prometheus.Url == "" && r.global.Prometheus != nil {
		cfg = *r.global.Prometheus
		if !cfg.UseClickHouse {
			cfg.ExtraSelector = fmt.Sprintf(`{coroot_project_id="%s"}`, p.Id)
			cfg.ExtraLabels = map[string]string{"coroot_project_id": string(p.Id)}
		}
	}
	if !cfg.Global || cfg.RefreshInterval <= 0 {
		cfg.RefreshInterval = p.RefreshInterval()
	}
	return &cfg
}

func (r *Resolver) ClickHouseConfig(p *db.Project) *db.IntegrationClickhouse {
	if p.Settings.Integrations.Clickhouse != nil {
		return p.Settings.Integrations.Clickhouse
	}
	if r.global.ClickHouse != nil {
		gc := *r.global.ClickHouse
		gc.Database = "coroot_" + string(p.Id)
		return &gc
	}
	return nil
}

func (r *Resolver) Readers(p *db.Project) (res Readers) {
	ds := r.Get(p)
	sources := ds.Members()
	if sources == nil {
		sources = []DataSource{ds}
	}
	for _, s := range sources {
		rd, err := s.Reader()
		if err != nil {
			if p.Settings.AllowPartial {
				klog.Warningf("skipping the reader of an unavailable member project: %s", err)
				continue
			}
			res.Close()
			return Readers{Error: err}
		}
		if rd != nil {
			res.Readers = append(res.Readers, rd)
		}
	}
	return res
}

func (r *Resolver) Reader(p *db.Project, clusterId string) (Reader, error) {
	ds := r.Get(p)
	if members := ds.Members(); members != nil {
		if clusterId == "" {
			return nil, errors.New("invalid member project id")
		}
		for _, m := range members {
			if m.(*memberProject).project.ClusterId() == clusterId {
				return m.Reader()
			}
		}
		return nil, fmt.Errorf("member project not found: %s", clusterId)
	}
	return ds.Reader()
}

type prometheusClickHouse struct {
	project *db.Project
	prom    *db.IntegrationPrometheus
	ch      *db.IntegrationClickhouse
	global  bool
}

func (ds *prometheusClickHouse) Info() Info {
	return Info{Project: ds.project.Name, Type: db.DataSourcePrometheusClickHouse, Global: ds.prom.Global, Configured: ds.prom.Url != "", RefreshInterval: ds.prom.RefreshInterval, RefreshIntervalGlobal: ds.global}
}

func (ds *prometheusClickHouse) Metrics() (prom.Client, error) {
	return prom.NewClient(ds.prom)
}

func (ds *prometheusClickHouse) Reader() (Reader, error) {
	return clickHouseReader(ds.ch, ds.project)
}

func (ds *prometheusClickHouse) Sink() Sink {
	s := Sink{ClickHouse: ds.ch}
	if u := ds.prom.RemoteWriteUrl; u != "" || ds.prom.Url != "" {
		if u == "" {
			u = joinUrl(ds.prom.Url, "/api/v1/write")
		}
		s.RemoteWrite = &Endpoint{Url: u, BasicAuth: ds.prom.BasicAuth, TlsSkipVerify: ds.prom.TlsSkipVerify, Headers: ds.prom.CustomHeaders, ExtraLabels: ds.prom.ExtraLabels}
	}
	return s
}

func (ds *prometheusClickHouse) Members() []DataSource { return nil }

type clickHouseOnly struct {
	project *db.Project
	prom    *db.IntegrationPrometheus
	ch      *db.IntegrationClickhouse
	global  bool
}

func (ds *clickHouseOnly) Info() Info {
	return Info{Project: ds.project.Name, Type: db.DataSourceClickHouse, Global: ds.prom.Global, Configured: ds.ch != nil, RefreshInterval: ds.prom.RefreshInterval, RefreshIntervalGlobal: ds.global}
}

func (ds *clickHouseOnly) Metrics() (prom.Client, error) {
	return prom.NewClickHouseClient(ds.ch, ds.prom.RefreshInterval)
}

func (ds *clickHouseOnly) Reader() (Reader, error) {
	return clickHouseReader(ds.ch, ds.project)
}

func (ds *clickHouseOnly) Sink() Sink {
	return Sink{ClickHouse: ds.ch, MetricsInClickHouse: ds.ch != nil}
}

func (ds *clickHouseOnly) Members() []DataSource { return nil }

type memberProjects struct {
	r       *Resolver
	project *db.Project
}

func (ds *memberProjects) Info() Info {
	return Info{Project: ds.project.Name, Type: db.DataSourceMemberProjects, Members: ds.project.Settings.MemberProjects, Configured: true, RefreshInterval: ds.r.PrometheusConfig(ds.project).RefreshInterval}
}

func (ds *memberProjects) Metrics() (prom.Client, error) { return nil, errMulticluster }
func (ds *memberProjects) Reader() (Reader, error)       { return nil, errMulticluster }
func (ds *memberProjects) Sink() Sink                    { return Sink{} }

func (ds *memberProjects) Members() []DataSource {
	res := []DataSource{}
	projects, err := ds.r.db.GetProjects()
	if err != nil {
		klog.Errorln(err)
		return res
	}
	for _, name := range ds.project.Settings.MemberProjects {
		if p := projects[name]; p != nil && !p.Multicluster() {
			res = append(res, &memberProject{DataSource: ds.r.Get(p), project: p})
		}
	}
	return res
}

type memberProject struct {
	DataSource
	project *db.Project
}

func clickHouseReader(cfg *db.IntegrationClickhouse, project *db.Project) (Reader, error) {
	if cfg == nil {
		return nil, nil
	}
	c, err := clickhouse.NewClient(cfg, project)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func Ping(ctx context.Context, ds DataSource) (metricsErr, readerErr error) {
	if ds.Info().Configured {
		c, err := ds.Metrics()
		if err == nil {
			err = c.Ping(ctx)
			c.Close()
		}
		metricsErr = err
	}
	rd, err := ds.Reader()
	if err == nil && rd != nil {
		err = rd.Ping(ctx)
		_ = rd.Close()
	}
	return metricsErr, err
}

func SourceNames(ds DataSource) (string, string) {
	switch ds.Info().Type {
	case db.DataSourceClickHouse:
		return "ClickHouse", "ClickHouse"
	case db.DataSourceRemoteCoroot:
		return "Remote Coroot", "Remote Coroot"
	default:
		return "Prometheus", "ClickHouse"
	}
}

func UnscopedMetrics(ds DataSource) (prom.Client, string, error) {
	if pc, ok := ds.(*prometheusClickHouse); ok && pc.prom.ExtraSelector != "" {
		cfg := *pc.prom
		cfg.ExtraSelector = ""
		c, err := prom.NewClient(&cfg)
		return c, pc.prom.ExtraSelector, err
	}
	c, err := ds.Metrics()
	return c, "", err
}
