package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// bodyLimit mirrors maxRequestBody in json.go: 64 KiB.
const bodyLimit = 64 << 10

// TestOversizedJSONBodyIsRefusedWith413 proves a JSON body over the limit is
// answered 413 Content Too Large, naming the limit, instead of the 400 a
// truncated document used to earn. It covers a body that is one large value,
// and a small valid value followed by enough padding to cross the limit.
func TestOversizedJSONBodyIsRefusedWith413(t *testing.T) {
	t.Parallel()

	oneLargeValue := `{"contract_id":"` + strings.Repeat("C", bodyLimit) + `"}`
	paddedPastTheLimit := `{"contract_id":"` + idA + `"}` + strings.Repeat(" ", bodyLimit)

	for _, tt := range []struct {
		name, method, path, body string
	}{
		{"register, one large value", http.MethodPost, "/api/contracts", oneLargeValue},
		{"register, padded past the limit", http.MethodPost, "/api/contracts", paddedPastTheLimit},
		{"batch register", http.MethodPost, "/api/contracts:batch", `{"contract_ids":["` + strings.Repeat("C", bodyLimit) + `"]}`},
		{"tags", http.MethodPut, "/api/contracts/" + idA + "/tags", `{"tags":["` + strings.Repeat("t", bodyLimit) + `"]}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			resp, raw := h.do(t, tt.method, tt.path, tt.body)
			require.Equal(t, http.StatusRequestEntityTooLarge, resp.StatusCode, string(raw))
			assert.Contains(t, h.decode(t, raw)["error"], "65536-byte limit")
		})
	}
}

// TestJSONBodyAtTheLimitIsAccepted proves the limit is inclusive: a body of
// exactly 64 KiB is read and handled normally.
func TestJSONBodyAtTheLimitIsAccepted(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.fake.Deploy(idA, moduleWith(t, "hello"))

	body := `{"contract_id":"` + idA + `"}`
	body += strings.Repeat(" ", bodyLimit-len(body))
	require.Len(t, body, bodyLimit)

	resp, raw := h.do(t, http.MethodPost, "/api/contracts", body)
	assert.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
}

// TestMalformedSmallJSONBodyIsStill400 proves the 413 is only for size: a
// small body that is broken in any other way keeps its 400.
func TestMalformedSmallJSONBodyIsStill400(t *testing.T) {
	t.Parallel()

	for _, body := range []string{`{"contract_id":`, `{"contract_id":"x"}{}`, `{"unknown":1}`} {
		h := newHarness(t)
		resp, raw := h.do(t, http.MethodPost, "/api/contracts", body)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body+": "+string(raw))
	}
}
