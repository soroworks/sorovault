package registry_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/registry"
)

// TestBackfillSummaryJSONRoundTrip checks that an origin backfill summary,
// with every count set, survives a JSON round trip unchanged.
func TestBackfillSummaryJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := registry.BackfillSummary{
		Checked: 9,
		Found:   5,
		Unknown: 3,
		Failed:  1,
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded registry.BackfillSummary
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "BackfillSummary must survive a JSON round trip unchanged")
}
