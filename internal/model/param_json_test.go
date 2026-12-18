package model_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/model"
)

// TestTypeJSONRoundTrip checks that a composite type, with every nested field
// group populated, survives a JSON round trip unchanged.
func TestTypeJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.Type{
		Kind:    model.KindResult,
		Display: "Result<Map<Symbol, Vec<Option<BytesN<32>>>>, (u32, Error)>",
		Ok: &model.Type{
			Kind:    model.KindMap,
			Display: "Map<Symbol, Vec<Option<BytesN<32>>>>",
			Key:     &model.Type{Kind: model.KindSymbol, Display: "Symbol"},
			Value: &model.Type{
				Kind:    model.KindVec,
				Display: "Vec<Option<BytesN<32>>>",
				Element: &model.Type{
					Kind:    model.KindOption,
					Display: "Option<BytesN<32>>",
					Inner:   &model.Type{Kind: model.KindBytesN, Display: "BytesN<32>", N: 32},
				},
			},
		},
		Error: &model.Type{
			Kind:    model.KindTuple,
			Display: "(u32, Error)",
			Elements: []model.Type{
				{Kind: model.KindU32, Display: "u32"},
				{Kind: model.KindUDT, Display: "Error", Name: "Error"},
			},
		},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.Type
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Type must survive a JSON round trip unchanged")
}

// TestStructFieldJSONRoundTrip checks that a struct field, with its doc and
// type, survives a JSON round trip unchanged.
func TestStructFieldJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.StructField{
		Name: "owner",
		Doc:  "Who owns the record.",
		Type: model.Type{Kind: model.KindAddress, Display: "Address"},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.StructField
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "StructField must survive a JSON round trip unchanged")
}

// TestParamJSONRoundTrip checks that a function parameter, with its doc and
// type, survives a JSON round trip unchanged.
func TestParamJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.Param{
		Name: "ids",
		Doc:  "The records to read.",
		Type: model.Type{
			Kind:    model.KindVec,
			Display: "Vec<u64>",
			Element: &model.Type{Kind: model.KindU64, Display: "u64"},
		},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.Param
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Param must survive a JSON round trip unchanged")
}
