package refresher_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/refresher"
)

// TestSweepRecordJSONRoundTrip checks that a sweep record, with its embedded
// summary counts flattened beside the completion time, survives a JSON round
// trip unchanged.
func TestSweepRecordJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := refresher.SweepRecord{
		Summary: refresher.Summary{
			Checked: 10,
			Changed: 2,
			Failed:  1,
			Busy:    3,
			Missing: 4,
		},
		CompletedAt: time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var fields map[string]any
	require.NoError(t, json.Unmarshal(data, &fields))
	require.Contains(t, fields, "checked", "the embedded summary must be flattened into the record")
	require.NotContains(t, fields, "Summary", "the embedded summary must not be nested")

	var decoded refresher.SweepRecord
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "SweepRecord must survive a JSON round trip unchanged")
}
