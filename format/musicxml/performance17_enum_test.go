package musicxml_test

import (
	"testing"

	"github.com/go-muse/musex/score"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Literal cases transcribed from the accepted performance-values table.
func TestPerformance17EnumeratedScalarReadings(t *testing.T) {
	t.Parallel()
	for _, tc := range perf17EnumCases {
		t.Run(tc.schema+"/"+tc.value, func(t *testing.T) {
			t.Parallel()
			_, d := perf17Read(t, onePart(meas("1", attributes(divisions("4"), timeSig("4", "4")), tc.xml, rest("4", "quarter"))), false)
			f := perf17Field(t, perf17Only(t, d, tc.kind), tc.field)
			assert.Equal(t, tc.schema, f.SchemaType)
			assert.Equal(t, "explicit", f.Basis)
			require.NotNil(t, f.Raw)
			require.NotNil(t, f.Value)
			assert.Equal(t, "token", f.Value.Kind)
			assert.Equal(t, tc.value, f.Value.Text)
			assert.Equal(t, score.ResolutionResolved, f.Reading.Resolution)
		})
	}
}
