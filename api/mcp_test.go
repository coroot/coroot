package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/coroot/coroot/api/views/overview"
	"github.com/coroot/coroot/model"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
)

func TestTracesErrorsKeepsDenominatorWhenTruncated(t *testing.T) {
	// Each group fits, but the two together exceed the response budget.
	sample := strings.Repeat("x", mcpListBudgetBytes/2)
	result, err := mcpTracesErrorsResult(&overview.Traces{
		Errors: []model.TraceErrorsStat{
			{Count: 2, SampleError: sample},
			{Count: 5, SampleError: sample, SampleTraceId: "cart"},
		},
		TotalErrors: 7,
	})
	require.NoError(t, err)
	var data struct {
		Total       int
		TotalErrors int `json:"total_errors"`
		Truncated   bool
		Items       []mcpTraceError
	}
	require.NoError(t, json.Unmarshal([]byte(result.Content[0].(mcp.TextContent).Text), &data))
	require.True(t, data.Truncated)
	require.Equal(t, 2, data.Total)
	require.Equal(t, 7, data.TotalErrors)
	require.Len(t, data.Items, 1)
	require.Equal(t, "cart", data.Items[0].SampleTraceId)
	require.InDelta(t, 5, data.Items[0].Count, 1e-6)
	require.InDelta(t, 5.0/7, data.Items[0].Share, 1e-6)
}
