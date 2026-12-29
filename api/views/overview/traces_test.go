package overview

import (
	"context"
	"testing"

	"github.com/coroot/coroot/clickhouse"
	"github.com/coroot/coroot/datasource"
	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
	"github.com/stretchr/testify/require"
)

type traceErrorReader struct {
	datasource.Reader
}

func (traceErrorReader) GetRootSpansHistogram(context.Context, clickhouse.SpanQuery) ([]model.HistogramBucket, error) {
	return nil, nil
}

func (traceErrorReader) GetServicesFromTraces(context.Context, timeseries.Time) ([]string, error) {
	return []string{"shop"}, nil
}

func (traceErrorReader) GetTraceErrors(_ context.Context, q clickhouse.SpanQuery) (map[model.TraceSpanKey]*model.TraceErrorsStat, error) {
	out := map[model.TraceSpanKey]*model.TraceErrorsStat{}
	for span, n := range map[string]float32{"GET /cart": 5, "POST /pay": 2} {
		if len(q.Filters) > 0 && q.Filters[0].Value != span {
			continue
		}
		key := model.TraceSpanKey{ServiceName: "shop", SpanName: span}
		out[key] = &model.TraceErrorsStat{TraceSpanKey: key, Count: n}
	}
	return out, nil
}

func TestTraceErrorCounts(t *testing.T) {
	chs := datasource.Readers{Readers: []datasource.Reader{traceErrorReader{}}}
	w := &model.World{}
	for _, tc := range []struct {
		name   string
		query  string
		counts map[string]float32
		total  float32
	}{
		{"both", `{"view":"errors","include_aux":true}`, map[string]float32{"GET /cart": 5, "POST /pay": 2}, 7},
		{"cart", `{"view":"errors","include_aux":true,"filters":[{"field":"SpanName","op":"=","value":"GET /cart"}]}`, map[string]float32{"GET /cart": 5}, 5},
		{"pay", `{"view":"errors","include_aux":true,"filters":[{"field":"SpanName","op":"=","value":"POST /pay"}]}`, map[string]float32{"POST /pay": 2}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The MCP tool consumes the counts, but the web progress bars need fractions.
			raw := RenderTraces(t.Context(), chs, w, tc.query, true)
			web := Render(t.Context(), chs, &db.Project{}, w, "traces", tc.query).Traces
			require.Len(t, web.Errors, len(tc.counts))
			for _, group := range web.Errors {
				require.InDelta(t, tc.counts[group.SpanName]/tc.total, group.Count, 1e-6)
			}
			require.Len(t, raw.Errors, len(tc.counts))
			for _, group := range raw.Errors {
				require.InDelta(t, tc.counts[group.SpanName], group.Count, 1e-6)
			}
		})
	}
}
