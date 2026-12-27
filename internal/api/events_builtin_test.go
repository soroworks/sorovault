package api_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestListEventsBuiltinInterface checks that the events route reports a
// built-in interface the way the function routes do: its identifier as
// interface_id with builtin set, and no wasm_hash, since no WASM is behind it.
func TestListEventsBuiltinInterface(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.fake.DeploySAC(idA)
	resp, raw := h.do(t, http.MethodPost, "/api/contracts", `{"contract_id":"`+idA+`"}`)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))

	resp, raw = h.do(t, http.MethodGet, "/api/contracts/"+idA+"/events", "")
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	got := h.decode(t, raw)
	assert.Equal(t, idA, got["contract_id"])
	assert.Equal(t, true, got["builtin"])
	assert.Equal(t, "builtin:stellar-asset-contract:v1", got["interface_id"])
	assert.NotContains(t, got, "wasm_hash")
	assert.IsType(t, []any{}, got["events"], "the events list is always present")

	// A contract with real WASM keeps its hash and carries neither field.
	h.fake.Deploy(idB, moduleWith(t, "score"))
	resp, raw = h.do(t, http.MethodPost, "/api/contracts", `{"contract_id":"`+idB+`"}`)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))

	resp, raw = h.do(t, http.MethodGet, "/api/contracts/"+idB+"/events", "")
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	got = h.decode(t, raw)
	assert.NotEmpty(t, got["wasm_hash"])
	assert.NotContains(t, got, "interface_id")
	assert.NotContains(t, got, "builtin")
}
