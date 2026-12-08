package cache

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"sync"
	"testing"
	"time"

	"github.com/coroot/coroot/cache/chunk"
	"github.com/coroot/coroot/constructor"
	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/prom"
	"github.com/coroot/coroot/timeseries"
	"github.com/prometheus/prometheus/promql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCacheUpdater_calcIntervals(t *testing.T) {
	scrapeInterval := 30 * timeseries.Second
	jitter := 12 * timeseries.Minute

	ts := func(s string) timeseries.Time {
		if s == "" {
			return 0
		}
		res, err := time.Parse("2006-01-02T15:04:05", s)
		assert.NoError(t, err)
		return timeseries.Time(res.Unix())
	}

	calc := func(lastSaved, now string) string {
		return fmt.Sprintf(`%s`, calcIntervals(ts(lastSaved), scrapeInterval, ts(now), jitter))
	}

	assert.Equal(t, // initial fetching
		"[(2020-11-13T09:42:00 2020-11-13T09:51:30) (2020-11-13T09:52:00 2020-11-13T10:01:30) (2020-11-13T10:02:00 2020-11-13T10:11:30) (2020-11-13T10:12:00 2020-11-13T10:21:30) (2020-11-13T10:22:00 2020-11-13T10:31:30) (2020-11-13T10:32:00 2020-11-13T10:41:30) (2020-11-13T10:42:00 2020-11-13T10:51:30) (2020-11-13T10:52:00 2020-11-13T11:01:30) (2020-11-13T11:02:00 2020-11-13T11:11:30) (2020-11-13T11:12:00 2020-11-13T11:21:30) (2020-11-13T11:22:00 2020-11-13T11:31:30) (2020-11-13T11:32:00 2020-11-13T11:41:30) (2020-11-13T11:42:00 2020-11-13T11:48:30)]",
		calc("2020-11-13T09:49:11", "2020-11-13T11:49:11"),
	)
	assert.Equal(t, // two new points
		"[(2020-11-13T11:42:00 2020-11-13T11:49:30)]",
		calc("2020-11-13T11:48:30", "2020-11-13T11:50:11"),
	)
	assert.Equal(t, // skipped more than two chunk intervals
		"[(2020-11-13T11:42:00 2020-11-13T11:51:30) (2020-11-13T11:52:00 2020-11-13T12:01:30) (2020-11-13T12:02:00 2020-11-13T12:11:30) (2020-11-13T12:12:00 2020-11-13T12:21:30) (2020-11-13T12:22:00 2020-11-13T12:31:30) (2020-11-13T12:32:00 2020-11-13T12:41:30) (2020-11-13T12:42:00 2020-11-13T12:51:30) (2020-11-13T12:52:00 2020-11-13T13:01:30) (2020-11-13T13:02:00 2020-11-13T13:11:30) (2020-11-13T13:12:00 2020-11-13T13:21:30) (2020-11-13T13:22:00 2020-11-13T13:31:30) (2020-11-13T13:32:00 2020-11-13T13:41:30) (2020-11-13T13:42:00 2020-11-13T13:48:30)]",
		calc("2020-11-13T11:50:00", "2020-11-13T13:49:11"),
	)
	assert.Equal(t, // one new point
		"[(2020-11-13T12:12:00 2020-11-13T12:12:30)]",
		calc("2020-11-13T12:12:00", "2020-11-13T12:13:05"),
	)
	assert.Equal(t, // two new points
		"[(2020-11-13T12:12:00 2020-11-13T12:12:30)]",
		calc("2020-11-13T12:11:30", "2020-11-13T12:13:05"),
	)
	assert.Equal(t, // re-fetch finished chunk
		"[(2020-11-13T12:02:00 2020-11-13T12:11:30)]",
		calc("2020-11-13T12:11:00", "2020-11-13T12:12:05"),
	)
	assert.Equal(t, // re-fetch finished chunk and one new point
		"[(2020-11-13T12:02:00 2020-11-13T12:11:30) (2020-11-13T12:12:00 2020-11-13T12:12:00)]",
		calc("2020-11-13T12:11:00", "2020-11-13T12:12:35"),
	)
	assert.Equal(t, // re-fetch finished chunk and two new points
		"[(2020-11-13T12:02:00 2020-11-13T12:11:30) (2020-11-13T12:12:00 2020-11-13T12:12:30)]",
		calc("2020-11-13T12:11:00", "2020-11-13T12:13:05"),
	)
	assert.Equal(t, // too early - nothing to do
		"[]",
		calc("2020-11-13T12:11:30", "2020-11-13T12:12:25"),
	)

	scrapeInterval = 2 * timeseries.Minute
	jitter = 11 * timeseries.Minute
	assert.Equal(t,
		"[(2020-11-13T09:50:00 2020-11-13T09:58:00) (2020-11-13T10:00:00 2020-11-13T10:08:00) (2020-11-13T10:10:00 2020-11-13T10:18:00) (2020-11-13T10:20:00 2020-11-13T10:28:00) (2020-11-13T10:30:00 2020-11-13T10:38:00) (2020-11-13T10:40:00 2020-11-13T10:48:00) (2020-11-13T10:50:00 2020-11-13T10:58:00) (2020-11-13T11:00:00 2020-11-13T11:08:00) (2020-11-13T11:10:00 2020-11-13T11:18:00) (2020-11-13T11:20:00 2020-11-13T11:28:00) (2020-11-13T11:30:00 2020-11-13T11:38:00) (2020-11-13T11:40:00 2020-11-13T11:46:00)]",
		calc("2020-11-13T09:49:11", "2020-11-13T11:49:11"),
	)

	scrapeInterval = 5 * timeseries.Minute
	jitter = 11 * timeseries.Minute
	assert.Equal(t,
		"[(2020-11-13T09:50:00 2020-11-13T09:55:00) (2020-11-13T10:00:00 2020-11-13T10:05:00) (2020-11-13T10:10:00 2020-11-13T10:15:00) (2020-11-13T10:20:00 2020-11-13T10:25:00) (2020-11-13T10:30:00 2020-11-13T10:35:00) (2020-11-13T10:40:00 2020-11-13T10:45:00) (2020-11-13T10:50:00 2020-11-13T10:55:00) (2020-11-13T11:00:00 2020-11-13T11:05:00) (2020-11-13T11:10:00 2020-11-13T11:15:00) (2020-11-13T11:20:00 2020-11-13T11:25:00) (2020-11-13T11:30:00 2020-11-13T11:35:00) (2020-11-13T11:40:00 2020-11-13T11:40:00)]",
		calc("2020-11-13T09:49:11", "2020-11-13T11:49:11"),
	)
}

type fakePromClient struct {
	prom.Client
	calls   []interval
	respond func(i interval) error
}

func (f *fakePromClient) QueryRange(_ context.Context, _ string, _ prom.FilterLabelsF, from, to timeseries.Time, step timeseries.Duration) ([]*model.MetricValues, error) {
	i := interval{chunkTs: from, toTs: to}
	f.calls = append(f.calls, i)
	if err := f.respond(i); err != nil {
		return nil, err
	}
	ts := timeseries.New(from, int(to.Sub(from)/step)+1, step)
	for t := from; t <= to; t = t.Add(step) {
		ts.Set(t, 1)
	}
	return []*model.MetricValues{{Labels: model.Labels{"l": "v"}, LabelsHash: 1, Values: ts}}, nil
}

func TestCacheUpdater_downloadSkipsTimedOutChunk(t *testing.T) {
	const projectId = db.ProjectId("p1")
	step := 30 * timeseries.Second
	query := constructor.Q("q", "up")
	_, jitter := QueryId(projectId, query.Query)
	now := timeseries.Time(1700000000)
	lastTs := now.Add(-timeseries.Hour)
	intervals := calcIntervals(lastTs, step, now, jitter)
	first, second, last := intervals[0], intervals[1], intervals[len(intervals)-1]
	timeout := promql.ErrQueryTimeout("expression evaluation")

	type cache struct {
		*Cache
		timeouts *sync.Map
	}
	newCache := func(lastTs timeseries.Time) cache {
		dir := t.TempDir()
		state, err := db.NewSqlite(dir, true)
		require.NoError(t, err)
		t.Cleanup(func() { _ = state.DB().Close() })
		require.NoError(t, state.Migrator().Migrate(&PrometheusQueryState{}))
		require.NoError(t, os.MkdirAll(path.Join(dir, string(projectId)), 0755))
		c := &Cache{cfg: Config{Path: dir}, byProject: map[db.ProjectId]*projectData{projectId: newProjectData()}, state: state.DB()}
		require.NoError(t, c.saveState(&PrometheusQueryState{ProjectId: projectId, Query: query.Query, LastTs: lastTs}))
		return cache{Cache: c, timeouts: &sync.Map{}}
	}
	// cycle mimics one updater iteration: it loads the persisted state and runs download()
	cycle := func(c cache, now timeseries.Time, errs map[timeseries.Time]error) ([]interval, *PrometheusQueryState) {
		states, err := c.loadStates(projectId)
		require.NoError(t, err)
		client := &fakePromClient{respond: func(i interval) error { return errs[i.chunkTs] }}
		c.download(now, client, projectId, step, UpdateTask{query: query, state: states[query.Query]}, c.timeouts)
		states, err = c.loadStates(projectId)
		require.NoError(t, err)
		return client.calls, states[query.Query]
	}
	written := func(c cache, i interval) bool {
		for _, qd := range c.byProject[projectId].queries {
			for _, m := range qd.chunksOnDisk {
				if m.From == i.chunkTs {
					return true
				}
			}
		}
		return false
	}

	t.Run("skipped after consecutive timeouts", func(t *testing.T) {
		for _, err := range []error{timeout, fmt.Errorf("query: %w", timeout)} {
			c := newCache(lastTs)
			for range maxChunkTimeouts - 1 {
				calls, state := cycle(c, now, map[timeseries.Time]error{first.chunkTs: err})
				assert.Equal(t, []interval{first}, calls)
				assert.Equal(t, lastTs, state.LastTs)
				assert.Equal(t, err.Error(), state.LastError)
			}
			calls, state := cycle(c, now, map[timeseries.Time]error{first.chunkTs: err})
			assert.Equal(t, intervals, calls, "the chunk is skipped and the rest is fetched")
			assert.Equal(t, last.toTs, state.LastTs)
			assert.Empty(t, state.LastError)
			assert.False(t, written(c, first))
			assert.True(t, written(c, second))
			_, tracked := c.timeouts.Load(query.Query)
			assert.False(t, tracked)
		}
	})

	t.Run("other errors are retried", func(t *testing.T) {
		for _, err := range []error{errors.New("connection refused"), fmt.Errorf("expanding series: %w", context.DeadlineExceeded), promql.ErrQueryCanceled("expression evaluation")} {
			c := newCache(lastTs)
			for range maxChunkTimeouts + 1 {
				_, state := cycle(c, now, map[timeseries.Time]error{first.chunkTs: err})
				assert.Equal(t, lastTs, state.LastTs, err)
			}
		}
	})

	t.Run("only consecutive timeouts of the same chunk count", func(t *testing.T) {
		c := newCache(lastTs)
		for range maxChunkTimeouts - 1 {
			cycle(c, now, map[timeseries.Time]error{first.chunkTs: timeout})
		}
		cycle(c, now, map[timeseries.Time]error{first.chunkTs: errors.New("connection refused")})
		for range maxChunkTimeouts - 1 {
			cycle(c, now, map[timeseries.Time]error{first.chunkTs: timeout})
		}
		_, state := cycle(c, now, map[timeseries.Time]error{first.chunkTs: timeout, second.chunkTs: timeout})
		assert.Equal(t, first.toTs, state.LastTs, "the first chunk is skipped, the second one gets its own retries")
		for range maxChunkTimeouts - 2 {
			_, state = cycle(c, now, map[timeseries.Time]error{second.chunkTs: timeout})
			assert.Equal(t, first.toTs, state.LastTs)
		}
		_, state = cycle(c, now, map[timeseries.Time]error{second.chunkTs: timeout})
		assert.Equal(t, last.toTs, state.LastTs)
	})

	t.Run("in-progress chunk is never skipped", func(t *testing.T) {
		now, lastTs := now, now.Add(-3*timeseries.Minute)
		for n := 0; ; n++ {
			require.Less(t, n, 20)
			if ivs := calcIntervals(lastTs, step, now, jitter); len(ivs) == 1 && ivs[0].toTs != ivs[0].chunkTs.Add(chunk.Size-step) {
				break
			}
			now, lastTs = now.Add(timeseries.Minute), lastTs.Add(timeseries.Minute)
		}
		c := newCache(lastTs)
		i := calcIntervals(lastTs, step, now, jitter)[0]
		for range maxChunkTimeouts + 1 {
			_, state := cycle(c, now, map[timeseries.Time]error{i.chunkTs: timeout})
			assert.Equal(t, lastTs, state.LastTs)
		}
	})
}

func TestCacheUpdater_countTimeout(t *testing.T) {
	timeouts := &sync.Map{}
	a := interval{chunkTs: 0, toTs: 570}
	b := interval{chunkTs: 600, toTs: 1170}
	assert.Equal(t, 1, countTimeout(timeouts, "q", a))
	assert.Equal(t, 2, countTimeout(timeouts, "q", a))
	assert.Equal(t, 1, countTimeout(timeouts, "q", b), "another chunk starts a new count")
	assert.Equal(t, 1, countTimeout(timeouts, "q2", b), "counts are per query")
	assert.Equal(t, 2, countTimeout(timeouts, "q", b))
}
