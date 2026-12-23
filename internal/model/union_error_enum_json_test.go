package model_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/model"
)

// TestUnionJSONRoundTrip checks that a union, including a void case and a
// case with values, survives a JSON round trip unchanged.
func TestUnionJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.Union{
		Name: "Asset",
		Doc:  "Something that can be held.",
		Lib:  "contracts/asset",
		Cases: []model.UnionCase{
			{Name: "Native", Values: []model.Type{}},
			{Name: "Token", Doc: "A token contract.", Values: []model.Type{{Kind: model.KindAddress, Display: "Address"}}},
		},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.Union
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Union must survive a JSON round trip unchanged")
}

// TestErrorEnumJSONRoundTrip checks that an error enum, including its cases,
// survives a JSON round trip unchanged.
func TestErrorEnumJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.ErrorEnum{
		Name: "Error",
		Doc:  "Errors the contract can return.",
		Lib:  "contracts/asset",
		Cases: []model.EnumCase{
			{Name: "NotFound", Doc: "No such asset.", Value: 1},
			{Name: "Unauthorized", Value: 2},
		},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.ErrorEnum
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "ErrorEnum must survive a JSON round trip unchanged")
}
