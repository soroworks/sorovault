package store_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/store"
)

// jsonRoundTrip marshals v, checks it is a JSON object, and unmarshals it into
// a fresh value of the same type. It returns the decoded value and the raw
// object so a test can also check the field names.
func jsonRoundTrip[T any](t *testing.T, v T) (T, map[string]json.RawMessage) {
	t.Helper()

	data, err := json.Marshal(v)
	require.NoError(t, err)

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &raw), "value must marshal to a JSON object")

	var decoded T
	require.NoError(t, json.Unmarshal(data, &decoded))
	return decoded, raw
}

// jsonKeys returns the field names of a marshalled object.
func jsonKeys(raw map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	return keys
}

func TestSubscriptionListItemJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := store.SubscriptionListItem{
		ID:        "sub-1",
		Network:   "testnet",
		Contracts: 3,
		Active:    true,
		CreatedAt: "2025-01-02T03:04:05Z",
	}

	decoded, raw := jsonRoundTrip(t, original)
	assert.Equal(t, original, decoded)
	assert.ElementsMatch(t, []string{"id", "network", "contracts", "active", "created_at"}, jsonKeys(raw))

	// None of the fields is omitempty, so the zero value keeps every key.
	zero, zeroRaw := jsonRoundTrip(t, store.SubscriptionListItem{})
	assert.Equal(t, store.SubscriptionListItem{}, zero)
	assert.Len(t, zeroRaw, 5)
	assert.JSONEq(t, `false`, string(zeroRaw["active"]))
}

func TestUpgradeJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := store.Upgrade{
		ContractID:  "CDZZXVGUCLBUTE3WDD6TF2NXPTBPOYTVPPBBIZMSPVIQLUG226XJ4PAN",
		Network:     "testnet",
		OldWasmHash: "aaaa",
		NewWasmHash: "bbbb",
		ObservedAt:  time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC),
	}

	decoded, raw := jsonRoundTrip(t, original)
	assert.Equal(t, original, decoded)
	assert.True(t, original.ObservedAt.Equal(decoded.ObservedAt))
	assert.ElementsMatch(t, []string{"contract_id", "network", "old_wasm_hash", "new_wasm_hash", "observed_at"}, jsonKeys(raw))
	assert.JSONEq(t, `"2025-03-04T05:06:07Z"`, string(raw["observed_at"]))
}

func TestUpgradePageJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := store.UpgradePage{
		Upgrades: []store.Upgrade{
			{ContractID: "C1", Network: "testnet", OldWasmHash: "h1", NewWasmHash: "h2", ObservedAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
			{ContractID: "C2", Network: "mainnet", OldWasmHash: "h3", NewWasmHash: "h4", ObservedAt: time.Date(2025, 2, 1, 12, 30, 0, 0, time.UTC)},
		},
		Total: 7,
	}

	decoded, raw := jsonRoundTrip(t, original)
	assert.Equal(t, original, decoded)
	assert.ElementsMatch(t, []string{"upgrades", "total"}, jsonKeys(raw))

	// A page with no upgrades still carries a total and an upgrades key.
	empty, emptyRaw := jsonRoundTrip(t, store.UpgradePage{})
	assert.Equal(t, store.UpgradePage{}, empty)
	assert.ElementsMatch(t, []string{"upgrades", "total"}, jsonKeys(emptyRaw))
}

func TestWasmContractJSONRoundTrip(t *testing.T) {
	t.Parallel()

	verifiedAt := time.Date(2025, 4, 1, 8, 0, 0, 0, time.UTC)
	missingSince := time.Date(2025, 4, 2, 9, 0, 0, 0, time.UTC)
	deprecatedSince := time.Date(2025, 4, 3, 10, 0, 0, 0, time.UTC)
	ledger := uint32(42)

	original := store.WasmContract{
		Contract: store.Contract{
			ContractID:       "CDZZXVGUCLBUTE3WDD6TF2NXPTBPOYTVPPBBIZMSPVIQLUG226XJ4PAN",
			Network:          "testnet",
			CurrentWasmHash:  "abc123",
			Name:             "zkvote",
			SourceURL:        "https://github.com/example/zkvote",
			SourceCommit:     "deadbeef",
			FirstSeen:        time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			LastRefreshed:    time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC),
			Creator:          "GCREATOR",
			CreatedLedger:    1234,
			VerifiedBy:       "GVERIFIER",
			VerifiedAt:       &verifiedAt,
			VerifiedWasmHash: "abc123",
			MissingSince:     &missingSince,
			Implements:       []string{"sep41"},
			Tags:             []string{"token"},
			DeprecatedSince:  &deprecatedSince,
			Successor:        "CSUCCESSOR",
			DeprecationNote:  "use the successor",
			Matches:          []string{"transfer"},
		},
		Current: true,
	}

	decoded, raw := jsonRoundTrip(t, original)
	assert.Equal(t, original, decoded)

	// The embedded Contract is flattened into the same object as "current".
	assert.ElementsMatch(t, []string{
		"contract_id", "network", "current_wasm_hash", "name", "source_url",
		"source_commit", "first_seen", "last_refreshed", "creator",
		"created_ledger", "verified_by", "verified_at", "verified_wasm_hash",
		"missing_since", "implements", "tags", "deprecated_since", "successor",
		"deprecation_note", "matches", "current",
	}, jsonKeys(raw))

	// ObservedLedger is tagged json:"-" and must never be encoded.
	withLedger := original
	withLedger.ObservedLedger = &ledger
	got, gotRaw := jsonRoundTrip(t, withLedger)
	assert.NotContains(t, jsonKeys(gotRaw), "observed_ledger")
	assert.Nil(t, got.ObservedLedger)

	// Optional fields are omitted when unset, while the rest stay.
	minimal := store.WasmContract{Contract: store.Contract{ContractID: "C1", Network: "testnet"}}
	minDecoded, minRaw := jsonRoundTrip(t, minimal)
	assert.Equal(t, minimal, minDecoded)
	assert.ElementsMatch(t, []string{
		"contract_id", "network", "current_wasm_hash", "first_seen", "last_refreshed", "current",
	}, jsonKeys(minRaw))
}
