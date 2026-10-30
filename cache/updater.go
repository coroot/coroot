package cache

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/coroot/coroot/cache/chunk"
	"github.com/coroot/coroot/constructor"
	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/prom"
	"github.com/coroot/coroot/timeseries"
	"github.com/coroot/coroot/utils"
	"k8s.io/klog"
)

const (
	QueryConcurrency     = 10
	BackFillInterval     = 4 * timeseries.Hour
	MinRefreshInterval   = timeseries.Minute
	backfillConcurrency  = 8
	updateCheckpointSize = 64
)

var (
	backfillSlots      = make(chan struct{}, backfillConcurrency)
	rangeBoundaryQuery = regexp.MustCompile(`(?i)\b(start|end)\s*\(`)
)

func (c *Cache) updater() {
	workers := &sync.Map{}
	for range time.Tick(time.Second) {
		projects, err := c.db.GetProjects()
		if err != nil {
			klog.Errorln("failed to get projects:", err)
			continue
		}
		c.reconcileWorkers(workers, projects)
	}
}

func (c *Cache) reconcileWorkers(workers *sync.Map, projects map[string]*db.Project) {
	ids := map[db.ProjectId]bool{}
	for _, project := range projects {
		if project.Multicluster() {
			continue
		}
		ids[project.Id] = true
		if _, ok := workers.Load(project.Id); ok {
			workers.Store(project.Id, project)
			continue
		}
		promClient, err := c.getPromClient(project)
		if err != nil {
			klog.Warningln(err)
			continue
		}
		step, err := getScrapeInterval(promClient)
		promClient.Close()
		if err != nil {
			klog.Errorln(err)
			continue
		}
		workers.Store(project.Id, project)
		go c.updaterWorker(workers, project.Id, step)
	}
	workers.Range(func(key, value interface{}) bool {
		if !ids[key.(db.ProjectId)] {
			workers.Delete(key)
		}
		return true
	})
}

type UpdateTask struct {
	query constructor.Query
	state *PrometheusQueryState
}

func (c *Cache) getPromClient(project *db.Project) (prom.Client, error) {
	return prom.NewClient(project.PrometheusConfig(c.globalPrometheus), project.ClickHouseConfig(c.globalClickHouse))
}

func (c *Cache) projectUpdateIteration(project *db.Project, step timeseries.Duration) error {
	states, err := c.loadStates(project.Id)
	if err != nil {
		return fmt.Errorf("could not get query states: %w", err)

	}
	checkConfigs, err := c.db.GetCheckConfigs(project.Id)
	if err != nil {
		return fmt.Errorf("could not get check configs: %w", err)
	}

	queries := slices.Clone(constructor.QUERIES)
	for appId := range checkConfigs {
		availabilityCfg, _ := checkConfigs.GetAvailability(appId)
		if availabilityCfg.Custom {
			queries = append(queries, constructor.Q("", availabilityCfg.Total()), constructor.Q("", availabilityCfg.Failed()))
		}
		latencyCfg, _ := checkConfigs.GetLatency(appId, project.CalcApplicationCategory(appId))
		if latencyCfg.Custom {
			queries = append(queries, constructor.Q("", latencyCfg.Histogram(), "le"))
		}
	}

	var recordingRules []constructor.Query
	for q := range constructor.RecordingRules {
		recordingRules = append(recordingRules, constructor.Q("", q))
	}

	actualQueries := map[string]bool{}
	now := timeseries.Now()
	for _, q := range append(queries, recordingRules...) {
		actualQueries[q.Query] = true
		state := states[q.Query]
		if state == nil {
			state = &PrometheusQueryState{ProjectId: project.Id, Query: q.Query, LastTs: now.Add(-BackFillInterval)}
			if err := c.saveState(state); err != nil {
				return fmt.Errorf("failed to create query state: %w", err)
			}
			states[q.Query] = state
		}
	}
	for q, s := range states {
		if actualQueries[q] {
			continue
		}
		if err := c.deleteState(s); err != nil {
			klog.Warningln("failed to delete obsolete query state:", err)
			continue
		}
	}

	promClient, err := c.getPromClient(project)
	if err != nil {
		return err
	}
	defer promClient.Close()
	si, err := getScrapeInterval(promClient)
	if err != nil {
		klog.Errorln(err)
	} else if si != step {
		step = si
		c.lock.Lock()
		if c.byProject[project.Id] == nil {
			c.lock.Unlock()
			return fmt.Errorf("unknown project: %s", project.Id)
		}
		c.byProject[project.Id].step = step
		c.lock.Unlock()
	}
	tasks := make([]UpdateTask, 0, len(queries))
	for _, q := range queries {
		tasks = append(tasks, UpdateTask{query: q, state: states[q.Query]})
	}
	err = runUpdateBatches(tasks, timeseries.Now, func(now timeseries.Time, task UpdateTask) {
		c.download(now.Add(-step), promClient, project.Id, step, task)
	}, func() error {
		cacheTo, err := c.getMinUpdateTimeWithoutRecordingRules(project.Id)
		if err != nil {
			return err
		}
		if !cacheTo.IsZero() {
			c.processRecordingRules(cacheTo, project, step, states)
		}
		return nil
	})
	if err != nil {
		return err
	}
	select {
	case c.updates <- project.Id:
	default:
	}
	return nil
}

// runUpdateBatches keeps slow sweeps from freezing the minimum cache watermark
// at the previous sweep's start. Checkpoints never overlap in-flight batch reads.
func runUpdateBatches(tasks []UpdateTask, now func() timeseries.Time, download func(timeseries.Time, UpdateTask), checkpoint func() error) error {
	for first := 0; first < len(tasks); first += updateCheckpointSize {
		batch := tasks[first:min(first+updateCheckpointSize, len(tasks))]
		queue := make(chan UpdateTask)
		var workers sync.WaitGroup
		for i := 0; i < min(QueryConcurrency, len(batch)); i++ {
			workers.Add(1)
			go func() {
				defer workers.Done()
				for task := range queue {
					download(now(), task)
				}
			}()
		}
		for _, task := range batch {
			queue <- task
		}
		close(queue)
		workers.Wait()
		if err := checkpoint(); err != nil {
			return err
		}
	}
	return nil
}

func (c *Cache) updaterWorker(projects *sync.Map, projectId db.ProjectId, step timeseries.Duration) {
	c.lock.Lock()
	if projData := c.byProject[projectId]; projData == nil {
		projData = newProjectData()
		projData.step = step
		c.byProject[projectId] = projData
		projectDir := path.Join(c.cfg.Path, string(projectId))
		if err := utils.CreateDirectoryIfNotExists(projectDir); err != nil {
			c.lock.Unlock()
			klog.Errorln(err)
			return
		}
	}
	c.lock.Unlock()

	for {
		start := time.Now()
		p, ok := projects.Load(projectId)
		if !ok {
			klog.Infoln("stopping worker for project:", projectId)
			return
		}
		project := p.(*db.Project)
		if err := c.projectUpdateIteration(project, step); err != nil {
			klog.Errorln(err)
		}
		duration := time.Since(start)
		klog.Infof("%s: cache updated in %s", projectId, duration.Truncate(time.Millisecond))
		refreshInterval := step
		if refreshInterval < MinRefreshInterval {
			refreshInterval = MinRefreshInterval
		}
		time.Sleep(refreshInterval.ToStandard() - duration)
	}
}

func (c *Cache) download(to timeseries.Time, promClient prom.Client, projectId db.ProjectId, step timeseries.Duration, task UpdateTask) {
	hash, jitter := QueryId(projectId, task.query.Query)
	pointsCount := int(chunk.Size / step)
	from := task.state.LastTs
	if to.Sub(from) > BackFillInterval {
		from = to.Add(-BackFillInterval)
	}
	ctx := context.Background()
	intervals := calcIntervals(from, step, to, jitter)
	if len(intervals) == 0 {
		return
	}
	batchSize := 1
	_, isPrometheus := promClient.(*prom.HttpClient)
	if isPrometheus && len(intervals) > 1 && !rangeBoundaryQuery.MatchString(task.query.Query) {
		// Bound the number of retained multi-chunk responses while fetching and writing.
		backfillSlots <- struct{}{}
		defer func() { <-backfillSlots }()
		batchSize = len(intervals)
	}
	for first := 0; first < len(intervals); {
		last := min(first+batchSize, len(intervals))
		batch := intervals[first:last]
		vs, err := promClient.QueryRange(ctx, task.query.Query, task.query.Labels.Has, batch[0].chunkTs, batch[len(batch)-1].toTs, step)
		if err != nil {
			var gateway *prom.HTTPError
			if len(batch) > 1 && (errors.Is(err, io.ErrUnexpectedEOF) || (errors.As(err, &gateway) && (gateway.StatusCode == 502 || gateway.StatusCode == 504))) {
				batchSize = (len(batch) + 1) / 2
				klog.Warningf("backfill gateway failure; reducing range to %d cache chunks", batchSize)
				continue
			}
			klog.Errorln("failed to query prometheus:", err)
			task.state.LastError = err.Error()
			if err = c.saveState(task.state); err != nil {
				klog.Errorln("failed to save query state:", err)
			}
			return
		}
		for _, i := range batch {
			chunkEnd := i.chunkTs.Add(timeseries.Duration(pointsCount-1) * step)
			finalized := chunkEnd == i.toTs
			err = c.writeChunk(projectId, hash, i.chunkTs, pointsCount, step, finalized, vs)
			if err != nil {
				klog.Errorln("failed to save chunk:", err)
				return
			}

			task.state.LastTs = i.toTs
			task.state.LastError = ""
			err = c.saveState(task.state)
			if err != nil {
				klog.Errorln("failed to save state:", err)
				return
			}
		}
		first = last
	}
}

func (c *Cache) writeChunk(projectId db.ProjectId, queryHash string, from timeseries.Time, pointsCount int, step timeseries.Duration, finalized bool, metrics []*model.MetricValues) error {
	if len(metrics) == 0 {
		return nil
	}
	c.lock.Lock()
	projData := c.byProject[projectId]
	if projData == nil {
		c.lock.Unlock()
		return fmt.Errorf("unknown project: %s", projectId)
	}
	qData := projData.queries[queryHash]
	if qData == nil {
		qData = newQueryData()
		projData.queries[queryHash] = qData
	}
	c.lock.Unlock()

	projectDir := path.Join(c.cfg.Path, string(projectId))
	chunkFilePath := path.Join(projectDir, fmt.Sprintf(
		"%s-%s-%d-%d-%d.db",
		projectId, queryHash, from, pointsCount, step))
	dir, file := filepath.Split(chunkFilePath)
	if dir == "" {
		dir = "."
	}
	f, err := os.CreateTemp(dir, file)
	if err != nil {
		return err
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(f.Name())
	}()
	if err = chunk.Write(f, from, pointsCount, step, finalized, metrics); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}

	c.lock.Lock()
	defer c.lock.Unlock()
	if err = os.Rename(f.Name(), chunkFilePath); err != nil {
		return err
	}
	qData.chunksOnDisk[chunkFilePath] = &chunk.Meta{
		Path:        chunkFilePath,
		From:        from,
		PointsCount: uint32(pointsCount),
		Step:        step,
		Finalized:   finalized,
		Created:     timeseries.Now(),
	}
	return nil
}

func (c *Cache) processRecordingRules(to timeseries.Time, project *db.Project, step timeseries.Duration, states map[string]*PrometheusQueryState) {
	var from timeseries.Time
	for query, state := range states {
		if constructor.RecordingRules[query] == nil {
			continue
		}
		if from.IsZero() || state.LastTs.Before(from) {
			from = state.LastTs
		}
	}
	if to.Sub(from) > BackFillInterval {
		from = to.Add(-BackFillInterval)
	}
	jitter := chunkJitter(project.Id, "")
	intervals := calcIntervals(from, step, to, jitter)
	if len(intervals) == 0 {
		return
	}
	cacheClients := map[db.ProjectId]constructor.Cache{project.Id: c.GetCacheClient(project.Id)}

	pointsCount := int(chunk.Size / step)
	for _, i := range intervals {
		ctr := constructor.New(c.db, project, cacheClients, nil, constructor.OptionLoadInstanceToInstanceConnections, constructor.OptionDoNotLoadRawSLIs, constructor.OptionLoadContainerLogs, constructor.OptionDoNotLoadAppDBData)
		world, err := ctr.LoadWorld(context.TODO(), i.chunkTs, i.toTs, step, nil)
		if err != nil {
			klog.Errorln("failed to load world:", err)
			return
		}
		chunkEnd := i.chunkTs.Add(timeseries.Duration(pointsCount-1) * step)
		finalized := chunkEnd == i.toTs
		for name, rule := range constructor.RecordingRules {
			hash := queryHash(name)
			mvs := rule(c.db, project, world)
			err = c.writeChunk(project.Id, hash, i.chunkTs, pointsCount, step, finalized, mvs)
			if err != nil {
				klog.Errorln("failed to save chunk:", err)
				return
			}
			state := states[name]
			state.LastTs = i.toTs
			state.LastError = ""
			err = c.saveState(state)
			if err != nil {
				klog.Errorln("failed to save state:", err)
				return
			}
		}
	}
}

type interval struct {
	chunkTs, toTs timeseries.Time
}

func (i interval) String() string {
	format := "2006-01-02T15:04:05"
	return fmt.Sprintf(`(%s %s)`, i.chunkTs.ToStandard().Format(format), i.toTs.ToStandard().Format(format))
}

func calcIntervals(lastSavedTime timeseries.Time, scrapeInterval timeseries.Duration, now timeseries.Time, jitter timeseries.Duration) []interval {
	to := now.Truncate(scrapeInterval)
	from := lastSavedTime.Add(scrapeInterval)
	if to <= from {
		return nil
	}
	var res []interval
	for f := from.Add(-jitter).Truncate(chunk.Size).Add(jitter).Truncate(scrapeInterval); f < to; f = f.Add(chunk.Size) {
		i := interval{chunkTs: f, toTs: f.Add(chunk.Size)}
		if i.toTs > to {
			i.toTs = to
		}
		i.toTs = i.toTs.Add(-scrapeInterval)
		if i.chunkTs > i.toTs {
			continue
		}
		res = append(res, i)
	}
	return res
}

func getScrapeInterval(promClient prom.Client) (timeseries.Duration, error) {
	step, _ := promClient.GetStep(0, 0)
	if step == 0 {
		klog.Warningln("step is zero")
		step = MinRefreshInterval
	}
	to := timeseries.Now()
	from := to.Add(-timeseries.Hour)
	query := fmt.Sprintf("timestamp(node_info)-%d", from)
	mvs, err := promClient.QueryRange(context.Background(), query, prom.FilterLabelsDropAll, from, to, step)
	if err != nil {
		return step, err
	}
	var minDelta float32
	for _, mv := range mvs {
		mv.Values.Reduce(func(t timeseries.Time, v1 float32, v2 float32) float32 {
			delta := v2 - v1
			if delta > 0 && (delta < minDelta || minDelta == 0) {
				minDelta = delta
			}
			return v2
		})
	}
	scrapeInterval := timeseries.Duration(math.Round(float64(minDelta)/float64(step)) * float64(step))
	if scrapeInterval > step {
		return scrapeInterval, nil
	}
	return step, nil
}
