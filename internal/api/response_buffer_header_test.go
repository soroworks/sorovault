package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestResponseBufferHeaderEdgeCases covers the header map a responseBuffer
// hands out: it starts empty, keeps repeated values, canonicalises keys, and
// is what writeTo copies onto the real response.
func TestResponseBufferHeaderEdgeCases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(h http.Header)
		want  http.Header
	}{
		{
			name:  "fresh buffer has an empty, non-nil header",
			setup: func(http.Header) {},
			want:  http.Header{},
		},
		{
			name: "repeated values are all kept in order",
			setup: func(h http.Header) {
				h.Add("Vary", "Accept-Encoding")
				h.Add("Vary", "Origin")
			},
			want: http.Header{"Vary": {"Accept-Encoding", "Origin"}},
		},
		{
			name: "set replaces and keys are canonicalised",
			setup: func(h http.Header) {
				h.Set("content-type", "text/plain")
				h.Set("CONTENT-TYPE", "application/json")
			},
			want: http.Header{"Content-Type": {"application/json"}},
		},
		{
			name: "an empty value is preserved",
			setup: func(h http.Header) {
				h.Set("X-Empty", "")
			},
			want: http.Header{"X-Empty": {""}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			buf := newResponseBuffer()
			require.NotNil(t, buf.Header())
			tt.setup(buf.Header())
			assert.Equal(t, tt.want, buf.Header())

			rec := httptest.NewRecorder()
			buf.writeTo(rec)
			assert.Equal(t, tt.want, rec.Header(), "writeTo must copy the buffered header")

			// The copy must not alias the buffer: editing it afterwards
			// leaves the buffered header alone.
			for key := range rec.Header() {
				rec.Header()[key][0] = "changed"
			}
			assert.Equal(t, tt.want, buf.Header())
		})
	}
}
