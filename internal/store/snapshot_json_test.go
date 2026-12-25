package store_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/model"
	"github.com/soroworks/sorovault/internal/store"
)

// TestSpecSnapshotJSONRoundTrip checks that a spec snapshot, with its
// interface, survives a JSON round trip unchanged.
func TestSpecSnapshotJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := store.SpecSnapshot{
		WasmHash: "aa11",
		Interface: &model.Interface{
			ABIVersion: model.ABIVersion,
			Functions:  []model.Function{{Name: "hello", Inputs: []model.Param{}, Outputs: []model.Type{}}},
			Types:      model.Types{},
			Events:     []model.Event{},
		},
		DecodedAt: time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded store.SpecSnapshot
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "SpecSnapshot must survive a JSON round trip unchanged")
}

// TestSnapshotJSONRoundTrip checks that a registry snapshot, with its
// contracts and their versions, survives a JSON round trip unchanged.
func TestSnapshotJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := store.Snapshot{
		Version: 1,
		Contracts: []store.ContractSnapshot{{
			Contract: store.Contract{
				ContractID:      "CABC",
				Network:         "testnet",
				CurrentWasmHash: "aa11",
				FirstSeen:       time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
				LastRefreshed:   time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
			},
			Versions: []store.SpecSnapshot{{WasmHash: "aa11", Interface: &model.Interface{
				ABIVersion: model.ABIVersion,
				Functions:  []model.Function{{Name: "hello", Inputs: []model.Param{}, Outputs: []model.Type{}}},
				Types:      model.Types{},
				Events:     []model.Event{},
			}, DecodedAt: time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC)}},
		}},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded store.Snapshot
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Snapshot must survive a JSON round trip unchanged")
}
