package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompressResponses(t *testing.T) {
	t.Parallel()

	large := bytes.Repeat([]byte("contract interface "), 200)
	small := []byte(`{"status":"ok"}`)

	tests := []struct {
		name         string
		accept       string
		contentType  string
		body         []byte
		wantEncoding string
	}{
		{
			name:         "large JSON is gzipped",
			accept:       "gzip",
			contentType:  "application/json; charset=utf-8",
			body:         large,
			wantEncoding: "gzip",
		},
		{
			name:         "large TypeScript is gzipped",
			accept:       "gzip, deflate",
			contentType:  "text/plain; charset=utf-8",
			body:         large,
			wantEncoding: "gzip",
		},
		{
			name:         "a large Atom feed is gzipped",
			accept:       "gzip",
			contentType:  "application/atom+xml; charset=utf-8",
			body:         large,
			wantEncoding: "gzip",
		},
		{
			name:         "a large JSON Schema is gzipped",
			accept:       "gzip",
			contentType:  "application/schema+json",
			body:         large,
			wantEncoding: "gzip",
		},
		{
			name:        "a client without Accept-Encoding gets the body as-is",
			contentType: "application/json; charset=utf-8",
			body:        large,
		},
		{
			name:        "a small response is not compressed",
			accept:      "gzip",
			contentType: "application/json; charset=utf-8",
			body:        small,
		},
		{
			name:        "an explicit refusal is honoured",
			accept:      "gzip;q=0",
			contentType: "application/json; charset=utf-8",
			body:        large,
		},
		{
			name:        "a refusal written as q=0.0 is honoured",
			accept:      "gzip;q=0.0",
			contentType: "application/json; charset=utf-8",
			body:        large,
		},
		{
			name:        "a refusal written as q=0.000 with spaces is honoured",
			accept:      "deflate, gzip ; q = 0.000",
			contentType: "application/json; charset=utf-8",
			body:        large,
		},
		{
			name:         "a low but non-zero q still accepts gzip",
			accept:       "gzip;q=0.001",
			contentType:  "application/json; charset=utf-8",
			body:         large,
			wantEncoding: "gzip",
		},
		{
			name:         "q=1.0 accepts gzip",
			accept:       "gzip;q=1.0",
			contentType:  "application/json; charset=utf-8",
			body:         large,
			wantEncoding: "gzip",
		},
		{
			name:        "a type that was not configured is not compressed",
			accept:      "gzip",
			contentType: "image/png",
			body:        large,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// The list Routes uses, so these cases check what the API
			// actually compresses.
			handler := compressResponses(compressibleTypes...)(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", tt.contentType)
					_, _ = w.Write(tt.body)
				}),
			)

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.accept != "" {
				req.Header.Set("Accept-Encoding", tt.accept)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			assert.Equal(t, tt.wantEncoding, rec.Header().Get("Content-Encoding"))

			body := rec.Body.Bytes()
			if tt.wantEncoding == "gzip" {
				reader, err := gzip.NewReader(bytes.NewReader(body))
				require.NoError(t, err)
				body, err = io.ReadAll(reader)
				require.NoError(t, err)
				require.NoError(t, reader.Close())
			}
			assert.Equal(t, tt.body, body, "the decoded response must match what the handler wrote")
		})
	}
}

// TestCompressResponsesVaryOnAcceptEncoding proves every response of a
// compressible type says it depends on Accept-Encoding, whether or not it was
// gzipped, so a shared cache never hands a plain copy to a client that asked
// for gzip or the other way round. Other types do not get the header.
func TestCompressResponsesVaryOnAcceptEncoding(t *testing.T) {
	t.Parallel()

	large := bytes.Repeat([]byte("contract interface "), 200)
	small := []byte(`{"status":"ok"}`)

	tests := []struct {
		name        string
		accept      string
		contentType string
		existing    string
		body        []byte
		wantVary    []string
	}{
		{
			name:        "gzipped",
			accept:      "gzip",
			contentType: "application/json",
			body:        large,
			wantVary:    []string{"Accept-Encoding"},
		},
		{
			name:        "compressible but too small to gzip",
			accept:      "gzip",
			contentType: "application/json",
			body:        small,
			wantVary:    []string{"Accept-Encoding"},
		},
		{
			name:        "client sent no Accept-Encoding",
			contentType: "text/plain; charset=utf-8",
			body:        large,
			wantVary:    []string{"Accept-Encoding"},
		},
		{
			name:        "client refused gzip",
			accept:      "gzip;q=0",
			contentType: "application/json",
			body:        large,
			wantVary:    []string{"Accept-Encoding"},
		},
		{
			name:        "a handler's own Vary is kept, not duplicated",
			accept:      "gzip",
			contentType: "application/json",
			existing:    "Origin, accept-encoding",
			body:        small,
			wantVary:    []string{"Origin, accept-encoding"},
		},
		{
			name:        "a handler's own Vary gains Accept-Encoding",
			contentType: "application/json",
			existing:    "Origin",
			body:        large,
			wantVary:    []string{"Origin", "Accept-Encoding"},
		},
		{
			name:        "a type that is never compressed",
			accept:      "gzip",
			contentType: "application/wasm",
			body:        large,
		},
		{
			name:        "a type that is never compressed, no Accept-Encoding",
			contentType: "application/wasm",
			body:        large,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handler := compressResponses("application/json", "text/plain")(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", tt.contentType)
					if tt.existing != "" {
						w.Header().Set("Vary", tt.existing)
					}
					_, _ = w.Write(tt.body)
				}),
			)

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.accept != "" {
				req.Header.Set("Accept-Encoding", tt.accept)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			assert.Equal(t, tt.wantVary, rec.Header().Values("Vary"))
		})
	}
}

// TestCompressResponsesKeepsAnOuterVary proves a Vary that middleware further
// out already set (CORS sets Vary: Origin) survives on every path, with
// Accept-Encoding added next to it.
func TestCompressResponsesKeepsAnOuterVary(t *testing.T) {
	t.Parallel()

	large := bytes.Repeat([]byte("contract interface "), 200)
	small := []byte(`{"status":"ok"}`)

	for _, tt := range []struct {
		name   string
		accept string
		body   []byte
	}{
		{"gzipped", "gzip", large},
		{"too small to gzip", "gzip", small},
		{"no Accept-Encoding", "", large},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			inner := compressResponses("application/json")(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write(tt.body)
				}),
			)
			outer := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Add("Vary", "Origin")
				inner.ServeHTTP(w, r)
			})

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.accept != "" {
				req.Header.Set("Accept-Encoding", tt.accept)
			}
			rec := httptest.NewRecorder()
			outer.ServeHTTP(rec, req)

			assert.Equal(t, []string{"Origin", "Accept-Encoding"}, rec.Header().Values("Vary"))
		})
	}
}

// TestUpgradeStreamIsNotWrapped proves the event stream still reaches the
// real writer, which it needs to flush each event.
func TestUpgradeStreamIsNotWrapped(t *testing.T) {
	t.Parallel()

	var flushable bool
	handler := compressResponses("application/json")(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, flushable = w.(http.Flusher)
			w.Header().Set("Content-Type", "text/event-stream")
		}),
	)
	req := httptest.NewRequest(http.MethodGet, "/api/upgrades/stream", nil)
	handler.ServeHTTP(httptest.NewRecorder(), req)
	assert.True(t, flushable)
}
