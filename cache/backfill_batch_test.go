package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/coroot/coroot/cache/chunk"
	"github.com/coroot/coroot/constructor"
	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/prom"
	"github.com/coroot/coroot/timeseries"
	"github.com/stretchr/testify/require"
)

type unbatchedClient struct{ prom.Client }

const truncatedRangeResponse = -1

func backfillCache(t *testing.T) (*Cache, db.ProjectId) {
	t.Helper()
	dir := t.TempDir()
	state, err := db.NewSqlite(dir, true)
	require.NoError(t, err)
	require.NoError(t, state.Migrator().Migrate(&PrometheusQueryState{}))
	t.Cleanup(func() { _ = state.DB().Close() })
	p := db.ProjectId("project")
	require.NoError(t, os.Mkdir(filepath.Join(dir, string(p)), 0700))
	return &Cache{cfg: Config{Path: dir}, state: state.DB(), byProject: map[db.ProjectId]*projectData{p: newProjectData()}}, p
}

func backfillServer(t *testing.T, to timeseries.Time, failure bool) (prom.Client, func() []interval) {
	t.Helper()
	return backfillGatewayServer(t, to, failure, 0, 0)
}

func backfillGatewayServer(t *testing.T, to timeseries.Time, failure bool, gateway int, maxRange timeseries.Duration) (prom.Client, func() []interval) {
	t.Helper()
	var lock sync.Mutex
	var calls []interval
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		f, err := strconv.ParseInt(r.Form.Get("start"), 10, 64)
		require.NoError(t, err)
		e, err := strconv.ParseInt(r.Form.Get("end"), 10, 64)
		require.NoError(t, err)
		s, err := strconv.ParseInt(r.Form.Get("step"), 10, 64)
		require.NoError(t, err)
		lock.Lock()
		calls = append(calls, interval{chunkTs: timeseries.Time(f), toTs: timeseries.Time(e)})
		lock.Unlock()
		if gateway != 0 && e-f >= int64(maxRange) {
			if gateway == truncatedRangeResponse {
				w.Header().Set("Content-Length", "1000")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"status":"success",`))
				return
			}
			w.WriteHeader(gateway)
			if gateway == http.StatusGatewayTimeout {
				_, _ = w.Write([]byte("<html>gateway timeout</html>"))
			} else {
				_, _ = w.Write([]byte(`{"status":"error","error":"gateway fixture"}`))
			}
			return
		}
		if failure {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"status":"error","error":"test throttled"}`))
			return
		}
		result := []map[string]any{}
		for _, name := range []string{"steady", "late"} {
			values := [][]any{}
			for ts := f; ts <= e; ts += s {
				if ts/s%7 == 0 || name == "late" && ts < int64(to.Add(-15*timeseries.Minute)) {
					continue
				}
				values = append(values, []any{ts, fmt.Sprintf("%d", ts%97)})
			}
			if len(values) > 0 {
				result = append(result, map[string]any{"metric": map[string]string{"machine_id": name}, "values": values})
			}
		}
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": "matrix", "result": result}}))
	}))
	t.Cleanup(srv.Close)
	client, err := prom.NewClient(&db.IntegrationPrometheus{Url: srv.URL, RefreshInterval: 15 * timeseries.Second}, nil)
	require.NoError(t, err)
	t.Cleanup(client.Close)
	return client, func() []interval { lock.Lock(); defer lock.Unlock(); return append([]interval(nil), calls...) }
}

func backfillTask(p db.ProjectId, query string, last timeseries.Time) UpdateTask {
	return UpdateTask{query: constructor.Q("", query, "machine_id"), state: &PrometheusQueryState{ProjectId: p, Query: query, LastTs: last, LastError: "old failure"}}
}

func cachedValues(t *testing.T, c *Cache, p db.ProjectId, query string, from, to timeseries.Time, fill timeseries.FillFunc) map[string]string {
	t.Helper()
	values, err := c.GetCacheClient(p).QueryRange(context.Background(), query, from, to, 15*timeseries.Second, fill)
	require.NoError(t, err)
	result := map[string]string{}
	for _, mv := range values {
		result[mv.MachineID] = mv.Values.String()
	}
	return result
}

func TestBackfillBatchesPreserveChunkReads(t *testing.T) {
	step := 15 * timeseries.Second
	to := timeseries.Time(1700000000).Truncate(step)
	from := to.Add(-BackFillInterval)
	batched, p := backfillCache(t)
	legacy, _ := backfillCache(t)
	client, calls := backfillServer(t, to, false)
	task := backfillTask(p, "test_metric", from)
	batched.download(to, client, p, step, task)
	require.Len(t, calls(), 1)
	legacyTask := backfillTask(p, "test_metric", from)
	legacy.download(to, unbatchedClient{client}, p, step, legacyTask)
	_, jitter := QueryId(p, task.query.Query)
	intervals := calcIntervals(from, step, to, jitter)
	require.Greater(t, len(intervals), 20)
	require.Len(t, calls(), 1+len(intervals))
	require.Equal(t, legacyTask.state.LastTs, task.state.LastTs)
	require.Empty(t, task.state.LastError)
	for _, i := range intervals {
		for _, fill := range []timeseries.FillFunc{timeseries.FillAny, timeseries.FillSum, timeseries.FillAvg} {
			require.Equal(t, cachedValues(t, legacy, p, task.query.Query, i.chunkTs, i.toTs, fill), cachedValues(t, batched, p, task.query.Query, i.chunkTs, i.toTs, fill))
		}
	}
	for _, c := range []*Cache{batched, legacy} {
		hash, _ := QueryId(p, task.query.Query)
		for _, meta := range c.byProject[p].queries[hash].chunksOnDisk {
			require.Equal(t, meta.To() <= task.state.LastTs && meta.PointsCount == uint32(chunk.Size/step), meta.Finalized)
		}
	}
}

func TestBackfillFailureNeverAdvancesState(t *testing.T) {
	c, p := backfillCache(t)
	step := 15 * timeseries.Second
	to := timeseries.Time(1700000000).Truncate(step)
	task := backfillTask(p, "test_metric", to.Add(-BackFillInterval))
	before := task.state.LastTs
	require.NoError(t, c.saveState(task.state))
	client, calls := backfillServer(t, to, true)
	c.download(to, client, p, step, task)
	require.Len(t, calls(), 1)
	states, err := c.loadStates(p)
	require.NoError(t, err)
	require.Equal(t, before, states[task.query.Query].LastTs)
	require.Equal(t, "test throttled", states[task.query.Query].LastError)
	require.Empty(t, c.byProject[p].queries)
}

func TestBackfillCommitsOnlyWrittenChunksAndResumes(t *testing.T) {
	c, p := backfillCache(t)
	step := 15 * timeseries.Second
	to := timeseries.Time(1700000000).Truncate(step)
	task := backfillTask(p, "test_metric", to.Add(-BackFillInterval))
	hash, jitter := QueryId(p, task.query.Query)
	intervals := calcIntervals(task.state.LastTs, step, to, jitter)
	blocker := filepath.Join(c.cfg.Path, string(p), fmt.Sprintf("%s-%s-%d-%d-%d.db", p, hash, intervals[1].chunkTs, int(chunk.Size/step), step))
	require.NoError(t, os.Mkdir(blocker, 0700))
	client, _ := backfillServer(t, to, false)
	c.download(to, client, p, step, task)
	states, err := c.loadStates(p)
	require.NoError(t, err)
	require.Equal(t, intervals[0].toTs, states[task.query.Query].LastTs)
	require.Len(t, c.byProject[p].queries[hash].chunksOnDisk, 1)
	require.NoError(t, os.Remove(blocker))
	c.download(to, client, p, step, task)
	require.Equal(t, intervals[len(intervals)-1].toTs, task.state.LastTs)
	require.Len(t, c.byProject[p].queries[hash].chunksOnDisk, len(intervals))
}

func TestBackfillKeepsRangeBoundaryQueriesSeparate(t *testing.T) {
	for _, query := range []string{"test_metric @ end()", "test_metric @ start ()"} {
		c, p := backfillCache(t)
		to := timeseries.Time(1700000000).Truncate(15 * timeseries.Second)
		client, calls := backfillServer(t, to, false)
		c.download(to, client, p, 15*timeseries.Second, backfillTask(p, query, to.Add(-BackFillInterval)))
		require.Greater(t, len(calls()), 20)
	}
}

func TestBackfillBoundsConcurrentWideResponses(t *testing.T) {
	// Empty data still exercises the response admission limit without extra disk work.
	entered := make(chan struct{}, backfillConcurrency+1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[]}}`))
	}))
	defer srv.Close()
	client, err := prom.NewClient(&db.IntegrationPrometheus{Url: srv.URL}, nil)
	require.NoError(t, err)
	defer client.Close()
	var wg sync.WaitGroup
	for n := 0; n < backfillConcurrency+1; n++ {
		c, p := backfillCache(t)
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.download(1700000000, client, p, 15*timeseries.Second, backfillTask(p, "test_metric", 1699985600))
		}()
	}
	for n := 0; n < backfillConcurrency; n++ {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			close(release)
			t.Fatal("wide request did not start")
		}
	}
	select {
	case <-entered:
		t.Error("wide response concurrency limit exceeded")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	wg.Wait()
}

func TestBackfillSplitsGatewayFailuresWithoutChangingSamples(t *testing.T) {
	for _, status := range []int{http.StatusBadGateway, http.StatusGatewayTimeout, truncatedRangeResponse} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			step := 15 * timeseries.Second
			to := timeseries.Time(1700000000).Truncate(step)
			from := to.Add(-BackFillInterval)
			adaptive, p := backfillCache(t)
			legacy, _ := backfillCache(t)
			client, calls := backfillGatewayServer(t, to, false, status, timeseries.Hour)
			normal, _ := backfillServer(t, to, false)
			task := backfillTask(p, "test_metric", from)
			reference := backfillTask(p, "test_metric", from)
			adaptive.download(to, client, p, step, task)
			legacy.download(to, unbatchedClient{normal}, p, step, reference)
			_, jitter := QueryId(p, task.query.Query)
			intervals := calcIntervals(from, step, to, jitter)
			require.Greater(t, len(calls()), 1)
			require.Less(t, len(calls()), len(intervals))
			require.Equal(t, reference.state.LastTs, task.state.LastTs)
			require.Empty(t, task.state.LastError)
			for _, i := range intervals {
				for _, fill := range []timeseries.FillFunc{timeseries.FillAny, timeseries.FillSum, timeseries.FillAvg} {
					require.Equal(t, cachedValues(t, legacy, p, task.query.Query, i.chunkTs, i.toTs, fill), cachedValues(t, adaptive, p, task.query.Query, i.chunkTs, i.toTs, fill))
				}
			}
		})
	}
}

func TestBackfillGatewayOutageIsBoundedAndNeverAdvancesState(t *testing.T) {
	for _, status := range []int{http.StatusBadGateway, http.StatusGatewayTimeout, truncatedRangeResponse, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusServiceUnavailable} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			c, p := backfillCache(t)
			step := 15 * timeseries.Second
			to := timeseries.Time(1700000000).Truncate(step)
			task := backfillTask(p, "test_metric", to.Add(-BackFillInterval))
			before := task.state.LastTs
			require.NoError(t, c.saveState(task.state))
			client, calls := backfillGatewayServer(t, to, false, status, 0)
			c.download(to, client, p, step, task)
			require.Equal(t, before, task.state.LastTs)
			require.Empty(t, c.byProject[p].queries)
			states, err := c.loadStates(p)
			require.NoError(t, err)
			require.Equal(t, before, states[task.query.Query].LastTs)
			require.NotEmpty(t, states[task.query.Query].LastError)
			if status == http.StatusBadGateway || status == http.StatusGatewayTimeout || status == truncatedRangeResponse {
				require.LessOrEqual(t, len(calls()), 6)
				require.Greater(t, len(calls()), 1)
				require.Less(t, calls()[len(calls())-1].toTs.Sub(calls()[len(calls())-1].chunkTs), chunk.Size)
			} else {
				require.Len(t, calls(), 1)
			}
		})
	}
}
