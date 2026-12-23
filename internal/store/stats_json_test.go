package store_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/store"
)

// TestStatsJSONRoundTrip checks that the registry stats, with per-network
// counts and the latest contract, survive a JSON round trip unchanged.
func TestStatsJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := store.Stats{
		Networks: []store.NetworkStats{
			{Network: "mainnet", Contracts: 3, Versions: 5},
			{Network: "testnet", Contracts: 1, Versions: 1},
		},
		Contracts: 4,
		Versions:  6,
		Latest: &store.Contract{
			ContractID:      "CABC",
			Network:         "testnet",
			CurrentWasmHash: "aa11",
			FirstSeen:       time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
			LastRefreshed:   time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
		},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded store.Stats
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Stats must survive a JSON round trip unchanged")
}

// TestSpecVersionJSONRoundTrip checks that a spec version, with its flags and
// observed ledger, survives a JSON round trip unchanged.
func TestSpecVersionJSONRoundTrip(t *testing.T) {
	t.Parallel()

	ledger := uint32(98765)

	original := store.SpecVersion{
		WasmHash:       "aa11",
		InterfaceID:    "sep41",
		Builtin:        true,
		DecodedAt:      time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
		Current:        true,
		ObservedLedger: &ledger,
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded store.SpecVersion
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "SpecVersion must survive a JSON round trip unchanged")
}

// TestContractPageJSONRoundTrip checks that a page of contracts, with its
// total and next cursor, survives a JSON round trip unchanged.
func TestContractPageJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := store.ContractPage{
		Contracts: []store.Contract{
			{ContractID: "CABC", Network: "testnet", CurrentWasmHash: "aa11", FirstSeen: time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC), LastRefreshed: time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC)},
			{ContractID: "CDEF", Network: "testnet", CurrentWasmHash: "bb22", FirstSeen: time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC), LastRefreshed: time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC)},
		},
		Total: 7,
		Next:  "cursor-2",
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded store.ContractPage
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "ContractPage must survive a JSON round trip unchanged")
}
