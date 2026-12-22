package api_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestRoutesEdgeCases covers requests the router must refuse cleanly: a path
// that matches no route, a method a route does not serve, and a read of
// something that is not registered.
func TestRoutesEdgeCases(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
	}{
		{
			name:       "unknown path is not found",
			method:     http.MethodGet,
			path:       "/api/no-such-route",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "method a route does not serve is refused",
			method:     http.MethodDelete,
			path:       "/api/contracts",
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "unregistered contract is not found",
			method:     http.MethodGet,
			path:       "/api/contracts/" + idA,
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "empty contract id segment does not match the contract route",
			method:     http.MethodGet,
			path:       "/api/contracts//functions",
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp, _ := h.do(t, tt.method, tt.path, "")
			assert.Equal(t, tt.wantStatus, resp.StatusCode)
		})
	}
}
