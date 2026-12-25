package store_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/model"
	"github.com/soroworks/sorovault/internal/store"
)

// TestContractSnapshotJSONRoundTrip checks that a contract snapshot, with its
// contract and versions, survives a JSON round trip unchanged.
func TestContractSnapshotJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := store.ContractSnapshot{
		Contract: store.Contract{
			ContractID:      "CABC",
			Network:         "testnet",
			CurrentWasmHash: "aa11",
			Name:            "counter",
			FirstSeen:       time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
			LastRefreshed:   time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC).Add(time.Hour),
		},
		Versions: []store.SpecSnapshot{{
			WasmHash: "aa11",
			Interface: &model.Interface{
				ABIVersion: model.ABIVersion,
				Functions:  []model.Function{{Name: "hello", Inputs: []model.Param{}, Outputs: []model.Type{}}},
				Types:      model.Types{},
				Events:     []model.Event{},
			},
			DecodedAt: time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
		}},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded store.ContractSnapshot
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "ContractSnapshot must survive a JSON round trip unchanged")
}
