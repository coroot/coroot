package cache

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/prom"
	"github.com/coroot/coroot/timeseries"
	"github.com/stretchr/testify/require"
)

// Retained raw and derived SQLite watermarks exercise the exact one-hour
// admission predicate used by Api.LoadWorld, without sleeping through two sweeps.
func TestSlowSweepsStayInsideDefaultInventoryWindow(t *testing.T) {
	for _, improved := range []bool{false, true} {
		t.Run(fmt.Sprintf("dispatch_checkpoints_%v", improved), func(t *testing.T) {
			c, project := backfillCache(t)
			step := 15 * timeseries.Second
			c.byProject[project].step = step
			start := timeseries.Time(1700000000).Truncate(step)
			clock := start
			var clockMu sync.Mutex
			var reads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reads.Add(1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[]}}`))
			}))
			defer server.Close()
			client, err := prom.NewClient(&db.IntegrationPrometheus{Url: server.URL, RefreshInterval: step}, nil)
			require.NoError(t, err)
			defer client.Close()
			tasks := make([]UpdateTask, 130)
			for i := range tasks {
				tasks[i] = backfillTask(project, fmt.Sprintf("metric_%d", i), start.Add(-10*timeseries.Minute))
				tasks[i].state.LastError = ""
				require.NoError(t, c.saveState(tasks[i].state))
			}
			derived := &PrometheusQueryState{ProjectId: project, Query: "rr_freshness_fixture", LastTs: start.Add(-10 * timeseries.Minute)}
			require.NoError(t, c.saveState(derived))
			var maxLag timeseries.Duration
			for sweep := 0; sweep < 2; sweep++ {
				sweepStart := clock
				completed := atomic.Int32{}
				err := runUpdateBatches(tasks, func() timeseries.Time {
					clockMu.Lock()
					defer clockMu.Unlock()
					at := clock
					clock = clock.Add(15 * timeseries.Second)
					return at
				}, func(at timeseries.Time, task UpdateTask) {
					if !improved {
						at = sweepStart
					}
					c.download(at.Add(-step), client, project, step, task)
					completed.Add(1)
				}, func() error {
					// Observe the derived watermark before the next checkpoint; the old
					// end-only control becomes unavailable during its second sweep.
					cacheTo, err := c.GetCacheClient(project).GetTo()
					if err != nil {
						return err
					}
					lag := clock.Sub(cacheTo)
					if lag > maxLag {
						maxLag = lag
					}
					if improved || completed.Load() == int32(len(tasks)) {
						rawTo, err := c.getMinUpdateTimeWithoutRecordingRules(project)
						if err != nil {
							return err
						}
						derived.LastTs = rawTo
						return c.saveState(derived)
					}
					return nil
				})
				require.NoError(t, err)
				require.EqualValues(t, len(tasks), completed.Load())
			}
			require.EqualValues(t, 260, reads.Load(), "same query count for both controls")
			if improved {
				require.Less(t, maxLag, timeseries.Hour, "inventory must remain inside the default API window")
			} else {
				require.Greater(t, maxLag, timeseries.Hour, "the old sweep clock must reproduce empty inventory")
			}
			for _, task := range tasks {
				require.Empty(t, task.state.LastError)
			}
		})
	}
}

func TestCheckpointWaitsForCompletedReadsAndStopsOnFailure(t *testing.T) {
	entered := make(chan struct{}, QueryConcurrency)
	gate := make(chan struct{})
	var active, total atomic.Int32
	expected := errors.New("checkpoint failed")
	done := make(chan error, 1)
	go func() {
		done <- runUpdateBatches(make([]UpdateTask, updateCheckpointSize+1), timeseries.Now,
			func(_ timeseries.Time, _ UpdateTask) {
				n := total.Add(1)
				active.Add(1)
				if n <= QueryConcurrency {
					entered <- struct{}{}
				}
				<-gate
				active.Add(-1)
			}, func() error {
				if active.Load() != 0 {
					return errors.New("checkpoint overlapped downloads")
				}
				return expected
			})
	}()
	for i := 0; i < QueryConcurrency; i++ {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			close(gate)
			t.Fatal("bounded worker pool did not start")
		}
	}
	require.EqualValues(t, QueryConcurrency, active.Load())
	close(gate)
	select {
	case err := <-done:
		require.ErrorIs(t, err, expected)
	case <-time.After(5 * time.Second):
		t.Fatal("workers leaked after checkpoint failure")
	}
	require.Zero(t, active.Load())
	require.EqualValues(t, updateCheckpointSize, total.Load(), "later batch must not run after failure")
}
