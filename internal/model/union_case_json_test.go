package model_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/model"
)

// TestUnionCaseJSONRoundTrip checks that a union case, with its payload
// values, survives a JSON round trip unchanged.
func TestUnionCaseJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.UnionCase{
		Name: "Pair",
		Doc:  "Two values together.",
		Values: []model.Type{
			{Kind: model.KindU32, Display: "u32"},
			{Kind: model.KindString, Display: "String"},
		},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.UnionCase
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "UnionCase must survive a JSON round trip unchanged")
}
