package store_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/model"
	"github.com/soroworks/sorovault/internal/store"
)

// wasmRoundTrip marshals v, unmarshals the result into a fresh value of the
// same type, and returns that value together with the top-level JSON keys.
func wasmRoundTrip[T any](t *testing.T, v T) (T, map[string]json.RawMessage) {
	t.Helper()

	data, err := json.Marshal(v)
	require.NoError(t, err)

	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &raw), "value must marshal to a JSON object")

	var decoded T
	require.NoError(t, json.Unmarshal(data, &decoded))
	return decoded, raw
}

func wasmKeys(raw map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	return keys
}

func TestWasmContractPageJSONRoundTrip(t *testing.T) {
	t.Parallel()

	verifiedAt := time.Date(2025, 4, 1, 8, 0, 0, 0, time.UTC)
	original := store.WasmContractPage{
		Contracts: []store.WasmContract{
			{
				Contract: store.Contract{
					ContractID:      "C1",
					Network:         "testnet",
					CurrentWasmHash: "h1",
					Name:            "first",
					FirstSeen:       time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
					LastRefreshed:   time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC),
					VerifiedBy:      "GVERIFIER",
					VerifiedAt:      &verifiedAt,
					Tags:            []string{"token"},
				},
				Current: true,
			},
			{
				Contract: store.Contract{
					ContractID:      "C2",
					Network:         "mainnet",
					CurrentWasmHash: "h2",
					FirstSeen:       time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC),
					LastRefreshed:   time.Date(2025, 2, 2, 0, 0, 0, 0, time.UTC),
				},
				Current: false,
			},
		},
		Total: 9,
	}

	decoded, raw := wasmRoundTrip(t, original)
	assert.Equal(t, original, decoded)
	assert.ElementsMatch(t, []string{"contracts", "total"}, wasmKeys(raw))

	// A page with no contracts still carries both keys.
	empty, emptyRaw := wasmRoundTrip(t, store.WasmContractPage{})
	assert.Equal(t, store.WasmContractPage{}, empty)
	assert.ElementsMatch(t, []string{"contracts", "total"}, wasmKeys(emptyRaw))
}

func TestWasmSpecJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := store.WasmSpec{
		Network:  "testnet",
		WasmHash: "abc123",
		Interface: &model.Interface{
			ABIVersion: model.ABIVersion,
			Meta:       map[string]string{"rsver": "1.80.0"},
			Functions:  []model.Function{{Name: "transfer", Doc: "Move tokens."}},
			Events:     []model.Event{},
		},
		DecodedAt: time.Date(2025, 5, 6, 7, 8, 9, 0, time.UTC),
	}

	decoded, raw := wasmRoundTrip(t, original)
	assert.Equal(t, original, decoded)
	assert.ElementsMatch(t, []string{"network", "wasm_hash", "interface", "decoded_at"}, wasmKeys(raw))
	assert.JSONEq(t, `"2025-05-06T07:08:09Z"`, string(raw["decoded_at"]))

	// A spec without an interface keeps the key, encoded as null, and
	// decodes back to a nil pointer.
	bare := store.WasmSpec{Network: "testnet", WasmHash: "abc123"}
	bareDecoded, bareRaw := wasmRoundTrip(t, bare)
	assert.Equal(t, bare, bareDecoded)
	assert.Nil(t, bareDecoded.Interface)
	assert.JSONEq(t, `null`, string(bareRaw["interface"]))
}
