package store_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/store"
)

// TestSubscriptionJSONRoundTrip checks that a subscription survives a JSON
// round trip unchanged, and that its signing secret is never written out.
func TestSubscriptionJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := store.Subscription{
		ID:          "sub_1",
		Network:     "testnet",
		ContractIDs: []string{"CABC", "CDEF"},
		URL:         "https://example.com/hook",
		Active:      true,
		CreatedAt:   time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
	}

	withSecret := original
	withSecret.Secret = "whsec_do_not_leak"

	data, err := json.Marshal(withSecret)
	require.NoError(t, err)
	require.NotContains(t, string(data), "whsec_do_not_leak", "the secret must never be written to JSON")

	var decoded store.Subscription
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Subscription must survive a JSON round trip unchanged")
}

// TestSubscribeRequestJSONRoundTrip checks that a subscribe request survives
// a JSON round trip unchanged.
func TestSubscribeRequestJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := store.SubscribeRequest{
		ContractIDs: []string{"CABC"},
		URL:         "https://example.com/hook",
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded store.SubscribeRequest
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "SubscribeRequest must survive a JSON round trip unchanged")
}

// TestNetworkStatsJSONRoundTrip checks that a network's stats survive a JSON
// round trip unchanged.
func TestNetworkStatsJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := store.NetworkStats{
		Network:   "mainnet",
		Contracts: 3,
		Versions:  5,
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded store.NetworkStats
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "NetworkStats must survive a JSON round trip unchanged")
}

// TestContractJSONRoundTrip checks that a contract, with every serialized
// field set, survives a JSON round trip unchanged.
func TestContractJSONRoundTrip(t *testing.T) {
	t.Parallel()

	verified := time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC).Add(2 * time.Hour)
	missing := time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC).Add(3 * time.Hour)
	deprecated := time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC).Add(4 * time.Hour)

	original := store.Contract{
		ContractID:       "CABC",
		Network:          "testnet",
		CurrentWasmHash:  "aa11",
		Name:             "counter",
		SourceURL:        "https://github.com/example/counter",
		SourceCommit:     "0123abc",
		FirstSeen:        time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
		LastRefreshed:    time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC).Add(time.Hour),
		Creator:          "GABC",
		CreatedLedger:    100,
		VerifiedBy:       "GDEF",
		VerifiedAt:       &verified,
		VerifiedWasmHash: "aa11",
		MissingSince:     &missing,
		Implements:       []string{"sep41"},
		Tags:             []string{"token"},
		DeprecatedSince:  &deprecated,
		Successor:        "CDEF",
		DeprecationNote:  "Use CDEF.",
		Matches:          []string{"transfer"},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded store.Contract
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Contract must survive a JSON round trip unchanged")
}
