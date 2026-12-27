package stellar_test

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stellar/go-stellar-sdk/strkey"
	"github.com/stellar/go-stellar-sdk/xdr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/stellar"
	"github.com/soroworks/sorovault/internal/wasm"
)

// A real testnet contract address, used so the strkey decoding under test
// operates on a genuine value rather than a hand-rolled one.
const testContractID = "CDZZXVGUCLBUTE3WDD6TF2NXPTBPOYTVPPBBIZMSPVIQLUG226XJ4PAN"

// rpcRequest is the subset of a JSON-RPC request the fake server inspects.
type rpcRequest struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	ID     json.RawMessage `json:"id"`
}

// fakeRPC is a JSON-RPC server standing in for Stellar RPC.
type fakeRPC struct {
	t *testing.T

	// entries maps a base64 ledger key to the base64 LedgerEntryData to
	// return for it. A key that is absent comes back as no entry, which is
	// how the network reports a missing or expired entry.
	entries map[string]string

	passphrase string

	// failMethod, when set, makes that method return a JSON-RPC error.
	failMethod  string
	failMessage string

	// calls records the methods invoked, so tests can assert how many round
	// trips an operation cost.
	calls []string
}

func newFakeRPC(t *testing.T) *fakeRPC {
	return &fakeRPC{
		t:          t,
		entries:    map[string]string{},
		passphrase: stellar.NetworkTestnet,
	}
}

func (f *fakeRPC) start() *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(f.handle))
	f.t.Cleanup(srv.Close)
	return srv
}

func (f *fakeRPC) handle(w http.ResponseWriter, r *http.Request) {
	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		f.t.Errorf("decoding rpc request: %v", err)
		return
	}
	f.calls = append(f.calls, req.Method)

	w.Header().Set("Content-Type", "application/json")

	if req.Method == f.failMethod {
		message := f.failMessage
		if message == "" {
			message = "simulated backend failure"
		}
		f.writeError(w, req.ID, message)
		return
	}

	switch req.Method {
	case "getNetwork":
		f.writeResult(w, req.ID, map[string]any{
			"passphrase":      f.passphrase,
			"protocolVersion": 23,
		})

	case "getLedgerEntries":
		var params struct {
			Keys []string `json:"keys"`
		}
		require.NoError(f.t, json.Unmarshal(req.Params, &params))

		results := []map[string]any{}
		for _, k := range params.Keys {
			if data, ok := f.entries[k]; ok {
				results = append(results, map[string]any{
					"key":                   k,
					"xdr":                   data,
					"lastModifiedLedgerSeq": 100,
				})
			}
		}
		f.writeResult(w, req.ID, map[string]any{"entries": results, "latestLedger": 101})

	default:
		f.writeError(w, req.ID, "unexpected method "+req.Method)
	}
}

func TestClose(t *testing.T) {
	t.Parallel()

	t.Run("table-driven edge cases for Close", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name    string
			fetcher *stellar.RPCFetcher
			wantErr bool
		}{
			{
				name:    "happy path with active client",
				fetcher: stellar.NewRPCFetcher("http://localhost:8000", nil),
				wantErr: false,
			},
			{
				name:    "repeated close calls",
				fetcher: stellar.NewRPCFetcher("http://localhost:8000", nil),
				wantErr: false,
			},
			{
				name:    "empty or zero url fetcher",
				fetcher: stellar.NewRPCFetcher("", nil),
				wantErr: false,
			},
		}

		for _, tt := range tests {
			tt := tt
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				err := tt.fetcher.Close()
				if tt.wantErr {
					assert.Error(t, err, "Close should return error for %s", tt.name)
				} else {
					assert.NoError(t, err, "Close should succeed for %s", tt.name)
				}
				if tt.name == "repeated close calls" {
					err2 := tt.fetcher.Close()
					assert.NoError(t, err2, "subsequent Close call should be idempotent or safe")
				}
			})
		}
	})
}

func TestRateLimitErrorsAreClassified(t *testing.T) {
	t.Parallel()

	t.Run("HTTP 429", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "slow down", http.StatusTooManyRequests)
		}))
		t.Cleanup(srv.Close)

		f := stellar.NewRPCFetcher(srv.URL, srv.Client())
		t.Cleanup(func() { _ = f.Close() })
		_, err := f.WasmHash(context.Background(), testContractID)
		require.ErrorIs(t, err, stellar.ErrRateLimited)
	})

	t.Run("JSON-RPC message", func(t *testing.T) {
		t.Parallel()
		fake := newFakeRPC(t)
		fake.failMethod = "getLedgerEntries"
		fake.failMessage = "rate limit exceeded"
		srv := fake.start()

		f := stellar.NewRPCFetcher(srv.URL, srv.Client())
		t.Cleanup(func() { _ = f.Close() })
		_, err := f.WasmHash(context.Background(), testContractID)
		require.ErrorIs(t, err, stellar.ErrRateLimited)
	})
}

func (f *fakeRPC) writeResult(w http.ResponseWriter, id json.RawMessage, result any) {
	require.NoError(f.t, json.NewEncoder(w).Encode(map[string]any{
		"jsonrpc": "2.0", "id": id, "result": result,
	}))
}

func (f *fakeRPC) writeError(w http.ResponseWriter, id json.RawMessage, msg string) {
	require.NoError(f.t, json.NewEncoder(w).Encode(map[string]any{
		"jsonrpc": "2.0", "id": id,
		"error": map[string]any{"code": -32000, "message": msg},
	}))
}

// putInstance registers the contract's instance entry, pointing at wasmHash.
func (f *fakeRPC) putInstance(contractID string, wasmHash xdr.Hash) {
	f.t.Helper()

	key := instanceKey(f.t, contractID)
	instance := xdr.ScContractInstance{
		Executable: xdr.ContractExecutable{
			Type:     xdr.ContractExecutableTypeContractExecutableWasm,
			WasmHash: &wasmHash,
		},
	}

	data := xdr.LedgerEntryData{
		Type: xdr.LedgerEntryTypeContractData,
		ContractData: &xdr.ContractDataEntry{
			Contract:   contractAddress(f.t, contractID),
			Key:        xdr.ScVal{Type: xdr.ScValTypeScvLedgerKeyContractInstance},
			Durability: xdr.ContractDataDurabilityPersistent,
			Val:        xdr.ScVal{Type: xdr.ScValTypeScvContractInstance, Instance: &instance},
		},
	}
	f.entries[key] = marshalBase64(f.t, data)
}

// putAssetContract registers an instance entry for a Stellar asset contract,
// which has no uploaded WASM.
func (f *fakeRPC) putAssetContract(contractID string) {
	f.t.Helper()

	instance := xdr.ScContractInstance{
		Executable: xdr.ContractExecutable{
			Type: xdr.ContractExecutableTypeContractExecutableStellarAsset,
		},
	}
	data := xdr.LedgerEntryData{
		Type: xdr.LedgerEntryTypeContractData,
		ContractData: &xdr.ContractDataEntry{
			Contract:   contractAddress(f.t, contractID),
			Key:        xdr.ScVal{Type: xdr.ScValTypeScvLedgerKeyContractInstance},
			Durability: xdr.ContractDataDurabilityPersistent,
			Val:        xdr.ScVal{Type: xdr.ScValTypeScvContractInstance, Instance: &instance},
		},
	}
	f.entries[instanceKey(f.t, contractID)] = marshalBase64(f.t, data)
}

// putCode registers the contract code entry holding the module bytes.
func (f *fakeRPC) putCode(wasmHash xdr.Hash, code []byte) {
	f.t.Helper()

	var key xdr.LedgerKey
	require.NoError(f.t, key.SetContractCode(wasmHash))
	encoded, err := key.MarshalBinaryBase64()
	require.NoError(f.t, err)

	data := xdr.LedgerEntryData{
		Type:         xdr.LedgerEntryTypeContractCode,
		ContractCode: &xdr.ContractCodeEntry{Hash: wasmHash, Code: code},
	}
	f.entries[encoded] = marshalBase64(f.t, data)
}

func contractAddress(t *testing.T, contractID string) xdr.ScAddress {
	t.Helper()

	raw, err := strkey.Decode(strkey.VersionByteContract, contractID)
	require.NoError(t, err)
	require.Len(t, raw, 32)

	id := xdr.ContractId(*(*[32]byte)(raw))
	return xdr.ScAddress{
		Type:       xdr.ScAddressTypeScAddressTypeContract,
		ContractId: &id,
	}
}

func instanceKey(t *testing.T, contractID string) string {
	t.Helper()

	var key xdr.LedgerKey
	require.NoError(t, key.SetContractData(
		contractAddress(t, contractID),
		xdr.ScVal{Type: xdr.ScValTypeScvLedgerKeyContractInstance},
		xdr.ContractDataDurabilityPersistent,
	))
	encoded, err := key.MarshalBinaryBase64()
	require.NoError(t, err)
	return encoded
}

func marshalBase64(t *testing.T, v interface{ MarshalBinary() ([]byte, error) }) string {
	t.Helper()

	raw, err := v.MarshalBinary()
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(raw)
}

func hashOf(b byte) xdr.Hash {
	var h xdr.Hash
	for i := range h {
		h[i] = b
	}
	return h
}

func TestFetchContract(t *testing.T) {
	t.Parallel()

	fake := newFakeRPC(t)
	srv := fake.start()

	wasmHash := hashOf(0xAB)
	code := []byte("\x00asm\x01\x00\x00\x00 pretend module")
	fake.putInstance(testContractID, wasmHash)
	fake.putCode(wasmHash, code)

	f := stellar.NewRPCFetcher(srv.URL, srv.Client())
	t.Cleanup(func() { _ = f.Close() })

	got, err := f.FetchContract(context.Background(), testContractID)
	require.NoError(t, err)

	assert.Equal(t, testContractID, got.ID)
	assert.Equal(t, hex.EncodeToString(wasmHash[:]), got.WasmHash)
	assert.Equal(t, code, got.Wasm)

	assert.Equal(t, []string{"getLedgerEntries", "getLedgerEntries"}, fake.calls,
		"fetching a module takes exactly two round trips: instance, then code")
}

// TestFetchRejectsOversizedCode proves the module bound is applied where the
// bytes arrive, before a hostile RPC response reaches the decoder.
func TestFetchRejectsOversizedCode(t *testing.T) {
	t.Parallel()

	fake := newFakeRPC(t)
	srv := fake.start()

	wasmHash := hashOf(0x44)
	fake.putInstance(testContractID, wasmHash)
	fake.putCode(wasmHash, make([]byte, wasm.MaxModuleSize+1))

	f := stellar.NewRPCFetcher(srv.URL, srv.Client())
	t.Cleanup(func() { _ = f.Close() })

	_, err := f.FetchContract(context.Background(), testContractID)
	require.ErrorIs(t, err, wasm.ErrModuleTooLarge)

	_, err = f.FetchWasm(context.Background(), hex.EncodeToString(wasmHash[:]))
	require.ErrorIs(t, err, wasm.ErrModuleTooLarge)
}

// TestFetchWasmRejectsMalformedHash covers the inputs rejected before any
// round trip: an empty hash, invalid hex and lengths either side of the 32
// bytes a SHA-256 digest occupies.
func TestFetchWasmRejectsMalformedHash(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		wasmHash string
	}{
		{"empty input", ""},
		{"non-hex characters", strings.Repeat("zz", 32)},
		{"one byte short of a digest", strings.Repeat("ab", 31)},
		{"one byte over a digest", strings.Repeat("ab", 33)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := newFakeRPC(t)
			srv := fake.start()

			f := stellar.NewRPCFetcher(srv.URL, srv.Client())
			t.Cleanup(func() { _ = f.Close() })

			code, err := f.FetchWasm(context.Background(), tt.wasmHash)
			require.Error(t, err)
			assert.Nil(t, code)
			assert.Contains(t, err.Error(), "invalid wasm hash",
				"a malformed hash is a caller error, not a missing entry")
			assert.Empty(t, fake.calls,
				"a malformed hash must be rejected before it costs a round trip")
		})
	}
}

// TestWasmHashIsOneRoundTrip is the property that makes refresh cheap: an
// unchanged contract must not download its module.
func TestWasmHashIsOneRoundTrip(t *testing.T) {
	t.Parallel()

	fake := newFakeRPC(t)
	srv := fake.start()

	wasmHash := hashOf(0x11)
	fake.putInstance(testContractID, wasmHash)
	// Deliberately no code entry: reaching for one would be a bug.

	f := stellar.NewRPCFetcher(srv.URL, srv.Client())
	t.Cleanup(func() { _ = f.Close() })

	got, err := f.WasmHash(context.Background(), testContractID)
	require.NoError(t, err)

	assert.Equal(t, hex.EncodeToString(wasmHash[:]), got)
	assert.Len(t, fake.calls, 1, "reading the hash must not fetch the module")
}

func TestFetchContractNotFound(t *testing.T) {
	t.Parallel()

	fake := newFakeRPC(t)
	srv := fake.start()

	f := stellar.NewRPCFetcher(srv.URL, srv.Client())
	t.Cleanup(func() { _ = f.Close() })

	_, err := f.FetchContract(context.Background(), testContractID)
	require.ErrorIs(t, err, stellar.ErrContractNotFound)
	assert.Contains(t, err.Error(), testContractID)
}

func TestFetchContractStellarAssetIsBuiltin(t *testing.T) {
	t.Parallel()

	fake := newFakeRPC(t)
	srv := fake.start()
	fake.putAssetContract(testContractID)

	f := stellar.NewRPCFetcher(srv.URL, srv.Client())
	t.Cleanup(func() { _ = f.Close() })

	contract, err := f.FetchContract(context.Background(), testContractID)
	require.NoError(t, err, "a Stellar asset contract is served from the built-in interface")
	assert.True(t, contract.Builtin)
	assert.Equal(t, stellar.BuiltinSACIdentifier, contract.WasmHash)
	assert.Empty(t, contract.Wasm, "an asset contract has no module")

	hash, err := f.WasmHash(context.Background(), testContractID)
	require.NoError(t, err)
	assert.Equal(t, stellar.BuiltinSACIdentifier, hash)
}

// TestFetchContractMissingCodeEntry covers an instance that points at a WASM
// whose code entry has expired without being restored.
func TestFetchContractMissingCodeEntry(t *testing.T) {
	t.Parallel()

	fake := newFakeRPC(t)
	srv := fake.start()
	fake.putInstance(testContractID, hashOf(0x22))

	f := stellar.NewRPCFetcher(srv.URL, srv.Client())
	t.Cleanup(func() { _ = f.Close() })

	_, err := f.FetchContract(context.Background(), testContractID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no code entry")
	assert.NotErrorIs(t, err, stellar.ErrContractNotFound,
		"the contract exists; it is its code entry that is gone")
}

func TestFetchContractRPCError(t *testing.T) {
	t.Parallel()

	fake := newFakeRPC(t)
	fake.failMethod = "getLedgerEntries"
	srv := fake.start()

	f := stellar.NewRPCFetcher(srv.URL, srv.Client())
	t.Cleanup(func() { _ = f.Close() })

	_, err := f.FetchContract(context.Background(), testContractID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "getLedgerEntries")
}

func TestFetchContractInvalidID(t *testing.T) {
	t.Parallel()

	fake := newFakeRPC(t)
	srv := fake.start()

	f := stellar.NewRPCFetcher(srv.URL, srv.Client())
	t.Cleanup(func() { _ = f.Close() })

	for _, id := range []string{
		"",
		"not-an-address",
		// A well-formed account address, which is the wrong strkey kind.
		"GCHPJMNH7WWIHX7CY5CKWR3I35A5DK4X6IU7CJSFUDHTBEWWMI6VEHFJ",
	} {
		_, err := f.FetchContract(context.Background(), id)
		require.Error(t, err, "id %q must be rejected", id)
		assert.Empty(t, fake.calls, "a malformed address must not cost a round trip")
	}
}

func TestNetwork(t *testing.T) {
	t.Parallel()

	fake := newFakeRPC(t)
	srv := fake.start()

	f := stellar.NewRPCFetcher(srv.URL, srv.Client())
	t.Cleanup(func() { _ = f.Close() })

	got, err := f.Network(context.Background())
	require.NoError(t, err)
	assert.Equal(t, stellar.NetworkTestnet, got)
}

func TestNetworkName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in, want string
	}{
		{stellar.NetworkPublic, "public"},
		{stellar.NetworkTestnet, "testnet"},
		{stellar.NetworkFuturenet, "futurenet"},
		{"", "unknown"},
		// An unrecognised passphrase is passed through so that a private
		// network still gets its own stable namespace.
		{"Standalone Network ; February 2017", "Standalone Network ; February 2017"},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, stellar.NetworkName(tt.in))
	}
}

func TestNetworkLogLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "happy path - public",
			in:   "public",
			want: "public",
		},
		{
			name: "happy path - testnet",
			in:   "testnet",
			want: "testnet",
		},
		{
			name: "happy path - futurenet",
			in:   "futurenet",
			want: "futurenet",
		},
		{
			name: "empty input",
			in:   "",
			want: "unknown",
		},
		{
			name: "invalid input",
			in:   "not-a-valid-network",
			want: "unknown",
		},
		{
			name: "boundary - random string",
			in:   "Standalone Network ; February 2017",
			want: "unknown",
		},
	}

	for _, tt := range tests {
		tt := tt
		assert.Equal(t, tt.want, stellar.NetworkLogLabel(tt.in))
	}
}

func TestValidateContractID(t *testing.T) {
	t.Parallel()

	require.NoError(t, stellar.ValidateContractID(testContractID))

	for _, bad := range []string{"", "C", "nope", "GCHPJMNH7WWIHX7CY5CKWR3I35A5DK4X6IU7CJSFUDHTBEWWMI6VEHFJ"} {
		err := stellar.ValidateContractID(bad)
		assert.Error(t, err, "expected %q to be rejected", bad)
		assert.ErrorIs(t, err, stellar.ErrInvalidContractID,
			"callers match the reason without reading the message text")
	}
}

func TestContextCancellation(t *testing.T) {
	t.Parallel()

	fake := newFakeRPC(t)
	srv := fake.start()
	fake.putInstance(testContractID, hashOf(0x33))

	f := stellar.NewRPCFetcher(srv.URL, srv.Client())
	t.Cleanup(func() { _ = f.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := f.FetchContract(ctx, testContractID)
	require.Error(t, err)
}

// ExampleNewRPCFetcher shows the documented lifetime of an RPCFetcher: build
// one for an RPC endpoint, read from that endpoint, then close it. The
// httpClient argument is optional; passing nil uses the SDK's default client.
//
// The example talks to a local stand-in for Stellar RPC, so it runs offline and
// its output stays stable in `go test`.
func ExampleNewRPCFetcher() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"passphrase":"Test SDF Network ; September 2015","protocolVersion":23}}`))
	}))
	defer srv.Close()

	// srv.Client() keeps the example on the local server; pass nil to use the
	// SDK's default HTTP client.
	f := stellar.NewRPCFetcher(srv.URL, srv.Client())
	defer func() { _ = f.Close() }()

	passphrase, err := f.Network(context.Background())
	fmt.Println(passphrase, err)

	// Output:
	// Test SDF Network ; September 2015 <nil>
}

// ExampleNetworkName shows the short labels records are stored under, and
// that a private network keeps its passphrase as its namespace.
func ExampleNetworkName() {
	fmt.Println(stellar.NetworkName(stellar.NetworkPublic))
	fmt.Println(stellar.NetworkName(stellar.NetworkTestnet))
	fmt.Println(stellar.NetworkName(stellar.NetworkFuturenet))
	fmt.Println(stellar.NetworkName("My Private Network ; 2026"))
	fmt.Println(stellar.NetworkName(""))

	// Output:
	// public
	// testnet
	// futurenet
	// My Private Network ; 2026
	// unknown
}

// ExampleValidateContractID shows the cheap pre-flight check the CLI and API
// run before spending a network round trip: a well-formed contract address is
// accepted, and a malformed one is rejected rather than dialled.
func ExampleValidateContractID() {
	// A well-formed contract (C...) address.
	fmt.Println(stellar.ValidateContractID("CDZZXVGUCLBUTE3WDD6TF2NXPTBPOYTVPPBBIZMSPVIQLUG226XJ4PAN"))

	// A malformed address is rejected. The reason text comes from the strkey
	// decoder, so the example only reports whether an error was returned.
	fmt.Println(stellar.ValidateContractID("not-a-contract") != nil)

	// Output:
	// <nil>
	// true
}
