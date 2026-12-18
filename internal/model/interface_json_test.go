package model_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/model"
)

// TestFunctionJSONRoundTrip checks that a function, with its inputs and
// output, survives a JSON round trip unchanged.
func TestFunctionJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.Function{
		Name: "transfer",
		Doc:  "Moves an amount from one address to another.",
		Inputs: []model.Param{
			{Name: "from", Doc: "The sender.", Type: model.Type{Kind: model.KindAddress, Display: "Address"}},
			{Name: "amount", Type: model.Type{Kind: model.KindI128, Display: "i128"}},
		},
		Outputs: []model.Type{{Kind: model.KindBool, Display: "bool"}},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.Function
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Function must survive a JSON round trip unchanged")
}

// TestStructJSONRoundTrip checks that a struct, including its fields and
// tuple flag, survives a JSON round trip unchanged.
func TestStructJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.Struct{
		Name: "Listing",
		Doc:  "A listing for sale.",
		Lib:  "contracts/listing",
		Fields: []model.StructField{
			{Name: "seller", Doc: "Who sells it.", Type: model.Type{Kind: model.KindAddress, Display: "Address"}},
			{Name: "price", Type: model.Type{Kind: model.KindU64, Display: "u64"}},
		},
		IsTuple: true,
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.Struct
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Struct must survive a JSON round trip unchanged")
}

// TestTypesJSONRoundTrip checks that the group of user-defined types, with
// one of each kind, survives a JSON round trip unchanged.
func TestTypesJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.Types{
		Structs: []model.Struct{{
			Name:   "Point",
			Fields: []model.StructField{{Name: "x", Type: model.Type{Kind: model.KindI32, Display: "i32"}}},
		}},
		Unions: []model.Union{{
			Name: "Shape",
			Cases: []model.UnionCase{
				{Name: "Empty", Values: []model.Type{}},
				{Name: "Dot", Values: []model.Type{{Kind: model.KindUDT, Display: "Point", Name: "Point"}}},
			},
		}},
		Enums: []model.Enum{{
			Name:  "Color",
			Cases: []model.EnumCase{{Name: "Red", Value: 1}},
		}},
		ErrorEnums: []model.ErrorEnum{{
			Name:  "Error",
			Cases: []model.EnumCase{{Name: "NotFound", Doc: "No such shape.", Value: 4}},
		}},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.Types
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Types must survive a JSON round trip unchanged")
}

// TestInterfaceJSONRoundTrip checks that a complete interface, with metadata,
// functions, types and events, survives a JSON round trip unchanged.
func TestInterfaceJSONRoundTrip(t *testing.T) {
	t.Parallel()

	envMeta := model.NewEnvMeta(25, 1)
	original := model.Interface{
		ABIVersion: model.ABIVersion,
		Builtin:    true,
		Source:     "https://example.com/spec",
		Meta:       map[string]string{"rsver": "1.81.0", "rssdkver": "22.0.0"},
		EnvMeta:    &envMeta,
		Functions: []model.Function{{
			Name:    "balance",
			Inputs:  []model.Param{{Name: "id", Type: model.Type{Kind: model.KindAddress, Display: "Address"}}},
			Outputs: []model.Type{{Kind: model.KindI128, Display: "i128"}},
		}},
		Types: model.Types{
			Structs: []model.Struct{{Name: "Point", Fields: []model.StructField{}}},
		},
		Events: []model.Event{{
			Name:       "Transfer",
			Prefix:     []string{"transfer"},
			Params:     []model.EventParam{{Name: "amount", Type: model.Type{Kind: model.KindI128, Display: "i128"}, Location: "data"}},
			DataFormat: "single-value",
		}},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.Interface
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Interface must survive a JSON round trip unchanged")
}
