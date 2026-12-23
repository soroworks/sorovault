package model_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/model"
)

// TestEventParamJSONRoundTrip checks that an event parameter, with its type
// and location, survives a JSON round trip unchanged.
func TestEventParamJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.EventParam{
		Name:     "amount",
		Doc:      "How much moved.",
		Type:     model.Type{Kind: model.KindI128, Display: "i128"},
		Location: "data",
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.EventParam
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "EventParam must survive a JSON round trip unchanged")
}

// TestEventJSONRoundTrip checks that an event, including its topic prefix and
// parameters, survives a JSON round trip unchanged.
func TestEventJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.Event{
		Name:   "Transfer",
		Doc:    "Published on every transfer.",
		Lib:    "contracts/token",
		Prefix: []string{"transfer"},
		Params: []model.EventParam{
			{Name: "from", Type: model.Type{Kind: model.KindAddress, Display: "Address"}, Location: "topic-list"},
			{Name: "amount", Doc: "How much moved.", Type: model.Type{Kind: model.KindI128, Display: "i128"}, Location: "data"},
		},
		DataFormat: "single-value",
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.Event
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Event must survive a JSON round trip unchanged")
}
