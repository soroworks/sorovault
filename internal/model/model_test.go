package model_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/model"
)

func ptr(t model.Type) *model.Type { return &t }

func TestRender(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   model.Type
		want string
	}{
		{"scalar u32", model.Scalar(model.KindU32), "u32"},
		{"scalar void", model.Scalar(model.KindVoid), "()"},
		{"scalar address", model.Scalar(model.KindAddress), "Address"},
		{"scalar muxed address", model.Scalar(model.KindMuxedAddress), "MuxedAddress"},
		{
			name: "vec of u32",
			in:   model.Type{Kind: model.KindVec, Element: ptr(model.Scalar(model.KindU32))},
			want: "Vec<u32>",
		},
		{
			name: "option of vec",
			in: model.Type{Kind: model.KindOption, Inner: ptr(model.Type{
				Kind: model.KindVec, Element: ptr(model.Scalar(model.KindU32)),
			})},
			want: "Option<Vec<u32>>",
		},
		{
			name: "map",
			in: model.Type{
				Kind:  model.KindMap,
				Key:   ptr(model.Scalar(model.KindSymbol)),
				Value: ptr(model.Scalar(model.KindI128)),
			},
			want: "Map<Symbol, i128>",
		},
		{
			name: "result",
			in: model.Type{
				Kind:  model.KindResult,
				Ok:    ptr(model.Scalar(model.KindVoid)),
				Error: ptr(model.Scalar(model.KindError)),
			},
			want: "Result<(), Error>",
		},
		{
			name: "bytesN",
			in:   model.Type{Kind: model.KindBytesN, N: 32},
			want: "BytesN<32>",
		},
		{
			name: "udt",
			in:   model.Type{Kind: model.KindUDT, Name: "Balance"},
			want: "Balance",
		},
		{
			name: "empty tuple",
			in:   model.Type{Kind: model.KindTuple},
			want: "()",
		},
		{
			name: "tuple",
			in: model.Type{Kind: model.KindTuple, Elements: []model.Type{
				model.Scalar(model.KindAddress),
				model.Scalar(model.KindU64),
			}},
			want: "(Address, u64)",
		},
		{
			name: "deeply nested",
			in: model.Type{Kind: model.KindMap,
				Key: ptr(model.Scalar(model.KindSymbol)),
				Value: ptr(model.Type{Kind: model.KindVec, Element: ptr(model.Type{
					Kind: model.KindOption, Inner: ptr(model.Type{Kind: model.KindBytesN, N: 4}),
				})}),
			},
			want: "Map<Symbol, Vec<Option<BytesN<4>>>>",
		},
		{
			// A container missing its child should still render rather
			// than panic, since the model is public and hand-buildable.
			name: "vec with nil element",
			in:   model.Type{Kind: model.KindVec},
			want: "Vec<?>",
		},
		// Edge cases: nil children on other container kinds.
		{
			name: "option with nil inner",
			in:   model.Type{Kind: model.KindOption},
			want: "Option<?>",
		},
		{
			name: "result with nil ok arm",
			in:   model.Type{Kind: model.KindResult, Error: ptr(model.Scalar(model.KindError))},
			want: "Result<?, Error>",
		},
		{
			name: "result with nil error arm",
			in:   model.Type{Kind: model.KindResult, Ok: ptr(model.Scalar(model.KindVoid))},
			want: "Result<(), ?>",
		},
		{
			name: "map with nil key",
			in:   model.Type{Kind: model.KindMap, Value: ptr(model.Scalar(model.KindU64))},
			want: "Map<?, u64>",
		},
		{
			// An unknown kind (not in scalarDisplay and not a composite)
			// falls through to the default branch and renders as its string.
			name: "unknown kind",
			in:   model.Type{Kind: model.Kind("custom_kind")},
			want: "custom_kind",
		},
		{
			name: "bytesN with N zero",
			in:   model.Type{Kind: model.KindBytesN, N: 0},
			want: "BytesN<0>",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, model.Render(tt.in))
		})
	}
}

func TestScalarPanicsOnComposite(t *testing.T) {
	t.Parallel()

	assert.Panics(t, func() { model.Scalar(model.KindVec) },
		"Scalar must reject composite kinds rather than return a type with no Display")
}

// TestScalarEdgeCases covers the inputs the happy-path table in TestRender does
// not: an unknown kind, an empty kind, and every registered scalar kind being
// accepted rather than just the handful that table happens to use.
func TestScalarEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("panics on a kind that is not scalar", func(t *testing.T) {
		t.Parallel()

		// A misspelled or newer kind must fail loudly: the panic is the guard
		// that stops a Type with an empty Display reaching a renderer.
		assert.Panics(t, func() { model.Scalar(model.Kind("u33")) })
	})

	t.Run("panics on the empty kind", func(t *testing.T) {
		t.Parallel()

		// The zero Kind is what an unfinished decoder produces, so it is the
		// most likely bad input in practice.
		assert.Panics(t, func() { model.Scalar(model.Kind("")) })
	})

	t.Run("accepts every registered scalar kind with a non-empty display", func(t *testing.T) {
		t.Parallel()

		kinds := []model.Kind{
			model.KindVal, model.KindBool, model.KindVoid, model.KindError,
			model.KindU32, model.KindI32, model.KindU64, model.KindI64,
			model.KindTimepoint, model.KindDuration,
			model.KindU128, model.KindI128, model.KindU256, model.KindI256,
			model.KindBytes, model.KindString, model.KindSymbol,
			model.KindAddress, model.KindMuxedAddress,
		}

		for _, kind := range kinds {
			got := model.Scalar(kind)

			assert.Equal(t, kind, got.Kind, "Scalar must preserve the kind it was given")
			assert.NotEmpty(t, got.Display, "kind %q must render to something", kind)
			// Render recomputes Display from structure, so the two agreeing
			// proves Scalar filled in the same value the renderer would.
			assert.Equal(t, got.Display, model.Render(got),
				"kind %q: Display and Render must agree", kind)
		}
	})
}

func TestSignature(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		fn   model.Function
		want string
	}{
		{
			name: "no args, no return",
			fn:   model.Function{Name: "reset"},
			want: "fn reset()",
		},
		{
			name: "args and return",
			fn: model.Function{
				Name: "transfer",
				Inputs: []model.Param{
					{Name: "from", Type: model.Scalar(model.KindAddress)},
					{Name: "to", Type: model.Scalar(model.KindAddress)},
					{Name: "amount", Type: model.Scalar(model.KindI128)},
				},
				Outputs: []model.Type{model.Scalar(model.KindVoid)},
			},
			want: "fn transfer(from: Address, to: Address, amount: i128) -> ()",
		},
		{
			name: "nested types render inline",
			fn: model.Function{
				Name:   "balances",
				Inputs: []model.Param{{Name: "who", Type: model.Scalar(model.KindAddress)}},
				Outputs: []model.Type{{
					Kind: model.KindVec, Element: ptr(model.Scalar(model.KindI128)),
				}},
			},
			want: "fn balances(who: Address) -> Vec<i128>",
		},
		{
			name: "zero-value function",
			fn:   model.Function{},
			// The empty function is what an unfinished decoder produces, so the
			// renderer must stay well-formed rather than panicking on it.
			want: "fn ()",
		},
		{
			name: "param with an unset type",
			fn: model.Function{
				Name:   "f",
				Inputs: []model.Param{{Name: "arg"}},
			},
			// An unset Type renders as the empty string, leaving the type slot
			// of the signature blank instead of dropping the parameter entirely.
			want: "fn f(arg: )",
		},
		{
			name: "multiple outputs render only the first",
			fn: model.Function{
				Name:    "f",
				Outputs: []model.Type{model.Scalar(model.KindU32), model.Scalar(model.KindI128)},
			},
			// The spec constrains Outputs to at most one entry; anything past
			// the first is ignored rather than joined or rejected.
			want: "fn f() -> u32",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.fn.Signature())
		})
	}
}

func TestInterfaceFunction(t *testing.T) {
	t.Parallel()

	iface := &model.Interface{Functions: []model.Function{
		{Name: "mint"},
		{Name: "burn"},
	}}

	fn, ok := iface.Function("burn")
	require.True(t, ok)
	assert.Equal(t, "burn", fn.Name)

	_, ok = iface.Function("Burn")
	assert.False(t, ok, "lookup is case-sensitive, matching Soroban symbol semantics")

	_, ok = iface.Function("missing")
	assert.False(t, ok)
}

func TestInterfaceSymbolNames(t *testing.T) {
	t.Parallel()

	iface := &model.Interface{
		Functions: []model.Function{{Name: "vote"}, {Name: "get_proposal"}},
		Types: model.Types{
			Structs:    []model.Struct{{Name: "Proposal"}},
			Unions:     []model.Union{{Name: "DataKey"}},
			Enums:      []model.Enum{{Name: "Status"}},
			ErrorEnums: []model.ErrorEnum{{Name: "Error"}},
		},
		// An event sharing a name with a function is listed once.
		Events: []model.Event{{Name: "vote"}, {Name: "Voted"}},
	}

	assert.Equal(t,
		[]string{"DataKey", "Error", "Proposal", "Status", "Voted", "get_proposal", "vote"},
		iface.SymbolNames())
	assert.Empty(t, (&model.Interface{}).SymbolNames())
}

// TestInterfaceSymbolNamesEdgeCases covers the boundaries the happy-path test
// does not: no declarations at all, blank names, and one name declared in
// several collections.
func TestInterfaceSymbolNamesEdgeCases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		iface *model.Interface
		want  []string
	}{
		{
			name:  "no declarations returns an empty non-nil list",
			iface: &model.Interface{},
			want:  []string{},
		},
		{
			name: "blank names in every collection are skipped",
			iface: &model.Interface{
				Functions: []model.Function{{Name: ""}},
				Types: model.Types{
					Structs:    []model.Struct{{Name: ""}},
					Unions:     []model.Union{{Name: ""}},
					Enums:      []model.Enum{{Name: ""}},
					ErrorEnums: []model.ErrorEnum{{Name: ""}},
				},
				Events: []model.Event{{Name: ""}},
			},
			want: []string{},
		},
		{
			name: "a name declared in several collections is listed once, sorted",
			iface: &model.Interface{
				Functions: []model.Function{{Name: "b"}, {Name: "b"}},
				Types: model.Types{
					Structs: []model.Struct{{Name: "b"}},
					Enums:   []model.Enum{{Name: "B"}},
				},
				Events: []model.Event{{Name: "a"}},
			},
			// Sort is bytewise, so an uppercase name precedes lowercase ones.
			want: []string{"B", "a", "b"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.iface.SymbolNames()
			assert.NotNil(t, got, "callers iterate the result, so it is never nil")
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestJSONShape pins the wire format, since the ABI JSON is the project's
// public contract and other tools are expected to parse it.
func TestJSONShape(t *testing.T) {
	t.Parallel()

	iface := &model.Interface{
		ABIVersion: model.ABIVersion,
		Functions: []model.Function{{
			Name:    "hello",
			Inputs:  []model.Param{{Name: "to", Type: model.Scalar(model.KindSymbol)}},
			Outputs: []model.Type{{Kind: model.KindVec, Element: ptr(model.Scalar(model.KindSymbol)), Display: "Vec<Symbol>"}},
		}},
		Types:  model.Types{Structs: []model.Struct{}, Unions: []model.Union{}, Enums: []model.Enum{}, ErrorEnums: []model.ErrorEnum{}},
		Events: []model.Event{},
	}

	raw, err := json.Marshal(iface)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got))

	assert.Equal(t, "1", got["abi_version"])
	assert.NotContains(t, got, "meta", "absent metadata must be omitted, not rendered as null")
	assert.NotContains(t, got, "env_meta", "absent environment metadata must be omitted, not rendered as null")

	fn := got["functions"].([]any)[0].(map[string]any)
	assert.Equal(t, "hello", fn["name"])
	assert.NotContains(t, fn, "doc", "an empty doc must be omitted")

	out := fn["outputs"].([]any)[0].(map[string]any)
	assert.Equal(t, "vec", out["kind"])
	assert.Equal(t, "Vec<Symbol>", out["display"])
	assert.Equal(t, "symbol", out["element"].(map[string]any)["kind"])
	assert.NotContains(t, out, "n", "a zero BytesN length must not appear on a non-BytesN type")

	// Empty collections must marshal as [] rather than null, so consumers
	// can iterate without a nil check.
	assert.Equal(t, []any{}, got["events"])
	assert.Equal(t, []any{}, got["types"].(map[string]any)["structs"])
}

// TestEnvMeta checks the environment metadata's own shape: the interface
// version is written the way a version number is, and the section's two
// numbers are kept apart.
func TestEnvMeta(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                 string
		protocol, preRelease uint32
		wantVersion          string
	}{
		{"a released protocol", 25, 0, "25"},
		{"a pre-release", 25, 3, "25.3"},
		{"the first protocol", 20, 0, "20"},
		{"protocol zero is a valid boundary value", 0, 0, "0"},
		{"protocol zero with a pre-release", 0, 1, "0.1"},
		{"maximum uint32 protocol with no pre-release", ^uint32(0), 0, "4294967295"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			meta := model.NewEnvMeta(tt.protocol, tt.preRelease)
			assert.Equal(t, tt.wantVersion, meta.InterfaceVersion)
			assert.Equal(t, tt.protocol, meta.Protocol)
			assert.Equal(t, tt.preRelease, meta.PreRelease)
		})
	}
}

// TestEnvMetaJSONShape pins the JSON the environment metadata is written
// as, since the ABI is the project's public contract.
func TestEnvMetaJSONShape(t *testing.T) {
	t.Parallel()

	meta := model.NewEnvMeta(25, 0)
	raw, err := json.Marshal(meta)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, "25", got["interface_version"])
	assert.Equal(t, float64(25), got["protocol"])
	assert.NotContains(t, got, "pre_release", "a zero pre-release number must be omitted")
}

// TestEnvMetaJSONRoundTrip checks that the environment metadata survives a
// JSON round trip unchanged, so the ABI consumers decode is what was encoded.
func TestEnvMetaJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.NewEnvMeta(25, 4)

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.EnvMeta
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "EnvMeta must survive a JSON round trip unchanged")
}

// TestEnumCaseJSONRoundTrip checks that an enum case survives a JSON round
// trip unchanged.
func TestEnumCaseJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.EnumCase{
		Name:  "Active",
		Doc:   "The contract is active.",
		Value: 7,
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.EnumCase
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "EnumCase must survive a JSON round trip unchanged")
}

// TestEnumJSONRoundTrip checks that an enum, including its cases, survives a
// JSON round trip unchanged.
func TestEnumJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.Enum{
		Name: "Status",
		Doc:  "The status of a listing.",
		Lib:  "contracts/listing",
		Cases: []model.EnumCase{
			{Name: "Active", Doc: "The listing is active.", Value: 1},
			{Name: "Sold", Value: 2},
		},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.Enum
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Enum must survive a JSON round trip unchanged")
}

func TestStellarAssetContractInterface(t *testing.T) {
	t.Parallel()

	iface := model.StellarAssetContractInterface()
	require.True(t, iface.Builtin)
	assert.Equal(t, "https://developers.stellar.org/docs/tokens/stellar-asset-contract", iface.Source)
	assert.Len(t, iface.Functions, 17)

	transfer, ok := iface.Function("transfer")
	require.True(t, ok)
	require.Len(t, transfer.Inputs, 3)
	assert.Equal(t, model.KindMuxedAddress, transfer.Inputs[1].Type.Kind)
	assert.Equal(t, "to", transfer.Inputs[1].Name)

	trust, ok := iface.Function("trust")
	require.True(t, ok)
	require.Len(t, trust.Inputs, 1)
	assert.Equal(t, "addr", trust.Inputs[0].Name)
}

// TestInterfaceFunctionEdgeCases covers boundary inputs that the happy-path
// test does not exercise: an empty interface, a function with an empty-string
// name, and a name that differs only by trailing whitespace.
func TestInterfaceFunctionEdgeCases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		iface  *model.Interface
		lookup string
		wantOk bool
		wantFn string
	}{
		{
			name:   "empty interface returns not-found for any lookup",
			iface:  &model.Interface{},
			lookup: "transfer",
			wantOk: false,
		},
		{
			name:   "empty-string name matches a function registered as empty string",
			iface:  &model.Interface{Functions: []model.Function{{Name: ""}, {Name: "mint"}}},
			lookup: "",
			wantOk: true,
			wantFn: "",
		},
		{
			name:   "name with trailing space does not match the trimmed form",
			iface:  &model.Interface{Functions: []model.Function{{Name: "transfer"}}},
			lookup: "transfer ",
			wantOk: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fn, ok := tt.iface.Function(tt.lookup)
			assert.Equal(t, tt.wantOk, ok)
			if tt.wantOk {
				assert.Equal(t, tt.wantFn, fn.Name)
			}
		})
	}
}

// ExampleNewEnvMeta shows how the two version numbers the section carries become
// the single version string consumers read. A release carries the protocol on its
// own; a pre-release appends the pre-release number after a dot.
func ExampleNewEnvMeta() {
	release := model.NewEnvMeta(25, 0)
	preRelease := model.NewEnvMeta(25, 1)

	fmt.Println(release.InterfaceVersion)
	fmt.Println(preRelease.InterfaceVersion)

	// Output:
	// 25
	// 25.1
}

// TestEventJSONRoundTrip checks that a contract event, including its topic
// prefix and parameters, survives a JSON round trip unchanged.
func TestEventJSONRoundTrip(t *testing.T) {
	t.Parallel()

	original := model.Event{
		Name:   "Transfer",
		Doc:    "Emitted when tokens are transferred.",
		Lib:    "contracts/token",
		Prefix: []string{"transfer", "from"},
		Params: []model.EventParam{
			{Name: "from", Doc: "The sender.", Type: model.Scalar(model.KindAddress), Location: "topic-list"},
			{Name: "amount", Type: model.Scalar(model.KindI128), Location: "data"},
		},
		DataFormat: "single-value",
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var decoded model.Event
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, original, decoded, "Event must survive a JSON round trip unchanged")
}
