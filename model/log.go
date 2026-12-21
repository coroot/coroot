package model

import (
	"sort"
	"time"

	"github.com/coroot/coroot/utils"

	"github.com/coroot/coroot/timeseries"
	"github.com/coroot/logparser"
)

type LogSource string

const NodeLogsService = "/node"

const (
	LogSourceOtel  LogSource = "otel"
	LogSourceAgent LogSource = "agent"
)

type LogMessages struct {
	Messages *timeseries.TimeSeries
	Patterns map[string]*LogPattern
}

type LogPattern struct {
	Pattern              *logparser.Pattern
	Sample               string
	Multiline            bool
	Messages             *timeseries.TimeSeries
	SimilarPatternHashes *utils.StringSet
}

type LogEntry struct {
	ServiceName        string            `json:"service_name"`
	Timestamp          time.Time         `json:"timestamp"`
	Severity           Severity          `json:"severity"`
	SeverityText       string            `json:"severity_text"`
	Body               string            `json:"body"`
	TraceId            string            `json:"trace_id,omitempty"`
	LogAttributes      map[string]string `json:"log_attributes,omitempty"`
	ResourceAttributes map[string]string `json:"resource_attributes,omitempty"`
	ClusterId          string            `json:"cluster_id,omitempty"`
	ClusterName        string            `json:"cluster_name,omitempty"`
}

func (e *LogEntry) AllAttributes() map[string]string {
	out := make(map[string]string, len(e.LogAttributes)+len(e.ResourceAttributes))
	for k, v := range e.LogAttributes {
		if k != "" && v != "" {
			out[k] = v
		}
	}
	for k, v := range e.ResourceAttributes {
		if k != "" && v != "" {
			out[k] = v
		}
	}
	return out
}

type LogHistogramBucket struct {
	Severity     Severity
	SeverityText string
	Timeseries   *timeseries.TimeSeries
}

type LogPatternSummary struct {
	Source   string `json:"source,omitempty"`
	Severity string `json:"severity"`
	Color    string `json:"color"`
	Sample   string `json:"sample"`
	Sum      uint64 `json:"sum"`
	Chart    *Chart `json:"chart"`
	Hash     string `json:"hash"`
}

func LogPatternSummaries(messages map[Severity]*LogMessages, ctx timeseries.Context) ([]*LogPatternSummary, *Chart) {
	var patterns []*LogPatternSummary
	bySeverity := map[Severity]*timeseries.Aggregate{}
	for severity, msgs := range messages {
		for hash, pattern := range msgs.Patterns {
			sum := pattern.Messages.Reduce(timeseries.NanSum)
			if timeseries.IsNaN(sum) || sum == 0 {
				continue
			}
			if bySeverity[severity] == nil {
				bySeverity[severity] = timeseries.NewAggregate(timeseries.NanSum)
			}
			bySeverity[severity].Add(pattern.Messages)
			p := &LogPatternSummary{
				Severity: severity.String(),
				Color:    severity.Color(),
				Sample:   pattern.Sample,
				Sum:      uint64(sum),
				Chart:    NewChart(ctx, "").AddSeries(severity.String(), pattern.Messages, severity.Color()).Column().Legend(false),
				Hash:     hash,
			}
			patterns = append(patterns, p)
		}
	}
	sort.Slice(patterns, func(i, j int) bool {
		return patterns[i].Sum > patterns[j].Sum
	})
	var chart *Chart
	if len(bySeverity) > 0 {
		chart = NewChart(ctx, "").Column()
		for severity, ts := range bySeverity {
			chart.AddSeries(severity.String(), ts.Get(), severity.Color())
		}
	}
	return patterns, chart
}
