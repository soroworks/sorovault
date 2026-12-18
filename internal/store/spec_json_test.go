package store_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/model"
	"github.com/soroworks/sorovault/internal/store"
)

// TestSpecJSONRoundTrip checks that a spec, with its interface and observed
// ledger, survives a JSON round trip unchanged.
func TestSpecJSONRoundTrip(t *testing.T) {
	t.Parallel()

	ledger := uint32(123456)

	original := store.Spec{
		ID:         42,
		ContractID: "CABC",
		Network:    "testnet",
		WasmHash:   "aa11",
		Interface: &model.Interface{
			ABIVersion: model.ABIVersion,
			Functions:  []model.Function{{Name: "hello", Inputs: []model.Param{}, Outputs: []model.Type{}}},
			Types:      model.Types{},
			Events:     []model.Event{},
		},
		DecodedAt:      time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
		ObservedLedger: &ledger,
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded store.Spec
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Spec must survive a JSON round trip unchanged")
}
