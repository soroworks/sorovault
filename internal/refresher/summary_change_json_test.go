package refresher_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/refresher"
)

// TestSummaryJSONRoundTrip checks that a sweep summary, with every count set,
// survives a JSON round trip unchanged.
func TestSummaryJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := refresher.Summary{
		Checked: 10,
		Changed: 2,
		Failed:  1,
		Busy:    3,
		Missing: 4,
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded refresher.Summary
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Summary must survive a JSON round trip unchanged")
}

// TestChangeJSONRoundTrip checks that a webhook change notice survives a
// JSON round trip unchanged, so subscribers decode what was sent.
func TestChangeJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := refresher.Change{
		ContractID:   "CABC",
		Network:      "testnet",
		OldWasmHash:  "aa11",
		NewWasmHash:  "bb22",
		InterfaceURL: "/v1/contracts/testnet/CABC/interface",
		ChangedAt:    time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded refresher.Change
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Change must survive a JSON round trip unchanged")
}
