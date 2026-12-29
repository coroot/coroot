package clickhouse

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMessageTokensExprCaseVariants(t *testing.T) {
	for _, tc := range []struct {
		token string
		want  []string
	}{
		{"ZAHLUNG", []string{"ZAHLUNG", "zahlung", "Zahlung"}},
		{"zAHLUNG", []string{"zAHLUNG", "zahlung", "ZAHLUNG", "Zahlung"}},
		{"PAYMENT", []string{"PAYMENT", "payment", "Payment"}},
		{"ZOË", []string{"ZOË", "zoë", "Zoë"}},
	} {
		t.Run(tc.token, func(t *testing.T) {
			var args []any
			expr := messageTokensExpr([]string{tc.token}, "token", &args)
			require.Len(t, args, len(tc.want))
			assert.Equal(t, len(tc.want), strings.Count(expr, "hasToken(Body,"))
			rendered := fmt.Sprintf("%v", args)
			for _, want := range tc.want {
				assert.Contains(t, rendered, want)
			}
		})
	}
}
