package datasource

import (
	"context"

	"github.com/coroot/coroot/clickhouse"
	"github.com/coroot/coroot/db"
	"github.com/coroot/coroot/model"
	"github.com/coroot/coroot/timeseries"
)

type Reader interface {
	Project() *db.Project
	ClusterId() string
	Ping(ctx context.Context) error
	Close() error

	GetServicesFromLogs(ctx context.Context, from timeseries.Time) ([]string, error)
	GetLogSources(ctx context.Context, from timeseries.Time) ([]string, bool, error)
	GetLogsHistogram(ctx context.Context, query clickhouse.LogQuery) ([]model.LogHistogramBucket, error)
	GetLogs(ctx context.Context, query clickhouse.LogQuery) ([]*model.LogEntry, error)
	GetLogFilters(ctx context.Context, query clickhouse.LogQuery, name string) ([]string, error)
	GetKubernetesEvents(ctx context.Context, from, to timeseries.Time, limit int, extraFilters ...clickhouse.LogFilter) ([]*model.LogEntry, error)

	GetServicesFromTraces(ctx context.Context, from timeseries.Time) ([]string, error)
	GetRootSpansHistogram(ctx context.Context, q clickhouse.SpanQuery) ([]model.HistogramBucket, error)
	GetRootSpans(ctx context.Context, q clickhouse.SpanQuery) ([]*model.TraceSpan, error)
	GetTraceSpanStats(ctx context.Context, q clickhouse.SpanQuery) (map[model.TraceSpanKey]*model.TraceSpanStats, error)
	GetTraceErrors(ctx context.Context, q clickhouse.SpanQuery) (map[model.TraceSpanKey]*model.TraceErrorsStat, error)
	GetSpansByServiceNameHistogram(ctx context.Context, q clickhouse.SpanQuery) ([]model.HistogramBucket, error)
	GetSpansByServiceName(ctx context.Context, q clickhouse.SpanQuery) ([]*model.TraceSpan, error)
	GetInboundSpansHistogram(ctx context.Context, q clickhouse.SpanQuery, clients []string, listens []model.Listen) ([]model.HistogramBucket, error)
	GetInboundSpans(ctx context.Context, q clickhouse.SpanQuery, clients []string, listens []model.Listen) ([]*model.TraceSpan, error)
	GetParentSpans(ctx context.Context, spans []*model.TraceSpan) ([]*model.TraceSpan, error)
	GetSpansByTraceId(ctx context.Context, traceId string) ([]*model.TraceSpan, error)
	GetTracesViolatingSLOs(ctx context.Context, from, to timeseries.Time, world *model.World, app *model.Application) (*model.Trace, *model.Trace, error)
	GetSelectionAndBaselineTraces(ctx context.Context, q clickhouse.SpanQuery) ([]*model.Trace, []*model.Trace, error)

	GetProfileTypes(ctx context.Context, from timeseries.Time) (map[string][]model.ProfileType, error)
	GetProfile(ctx context.Context, q clickhouse.ProfileQuery) (*model.FlameGraphNode, error)
}

var _ Reader = (*clickhouse.Client)(nil)

type Readers struct {
	Readers []Reader
	Error   error
}

func (rs Readers) Close() {
	for _, r := range rs.Readers {
		_ = r.Close()
	}
}
