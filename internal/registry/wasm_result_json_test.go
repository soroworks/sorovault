package registry_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/model"
	"github.com/soroworks/sorovault/internal/registry"
)

// TestWasmResultJSONRoundTrip checks that a decoded WASM result, with its
// interface, survives a JSON round trip unchanged.
func TestWasmResultJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := registry.WasmResult{
		Network:  "testnet",
		WasmHash: "aa11",
		Interface: &model.Interface{
			ABIVersion: model.ABIVersion,
			Functions:  []model.Function{{Name: "hello", Inputs: []model.Param{}, Outputs: []model.Type{}}},
			Types:      model.Types{},
			Events:     []model.Event{},
		},
		DecodedAt: time.Date(2026, time.March, 4, 5, 6, 7, 0, time.UTC),
		Created:   true,
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded registry.WasmResult
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "WasmResult must survive a JSON round trip unchanged")
}
