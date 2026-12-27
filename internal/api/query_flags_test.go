package api_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDownloadAndZodFlagsReadAsBooleans checks that ?download= and ?zod= are
// read as flags: an explicit false value leaves them off rather than turning
// them on because it is not empty.
func TestDownloadAndZodFlagsReadAsBooleans(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.fake.Deploy(idA, moduleWith(t, "score"))
	resp, raw := h.do(t, http.MethodPost, "/api/contracts", `{"contract_id":"`+idA+`"}`)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))

	paths := []string{
		"/api/contracts/" + idA,
		"/api/contracts/" + idA + "/client.ts",
		"/api/contracts/" + idA + "/client.go",
		"/api/contracts/" + idA + "/client.py",
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			for _, value := range []string{"0", "false", "no"} {
				resp, raw := h.do(t, http.MethodGet, path+"?download="+value, "")
				require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
				assert.Empty(t, resp.Header.Get("Content-Disposition"),
					"download=%s must not ask the browser to save the response", value)
			}

			for _, value := range []string{"1", "true"} {
				resp, raw := h.do(t, http.MethodGet, path+"?download="+value, "")
				require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
				assert.Contains(t, resp.Header.Get("Content-Disposition"), "attachment",
					"download=%s asks the browser to save the response", value)
			}
		})
	}

	t.Run("zod", func(t *testing.T) {
		t.Parallel()

		for _, value := range []string{"0", "false", "no"} {
			resp, raw := h.do(t, http.MethodGet, "/api/contracts/"+idA+"/client.ts?zod="+value, "")
			require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
			assert.NotContains(t, string(raw), `import { z } from "zod";`,
				"zod=%s must leave the client zod-free", value)
		}

		for _, value := range []string{"1", "true"} {
			resp, raw := h.do(t, http.MethodGet, "/api/contracts/"+idA+"/client.ts?zod="+value, "")
			require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
			assert.Contains(t, string(raw), `import { z } from "zod";`,
				"zod=%s appends the schemas", value)
		}
	})
}
