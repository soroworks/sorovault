package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestServeShutdownEndsStreamingRequests proves a request that stays open
// until its context is cancelled (like /api/upgrades/stream) does not hold
// Shutdown open for the full grace period.
func TestServeShutdownEndsStreamingRequests(t *testing.T) {
	t.Parallel()

	addr := freeLocalAddr(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	streaming := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, ": connected\n\n")
		flusher.Flush()
		select {
		case <-streaming:
		default:
			close(streaming)
		}
		<-r.Context().Done()
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- serve(ctx, addr, handler, "", "", log)
	}()

	// Wait for the listener to accept connections.
	deadline := time.Now().Add(5 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("server did not start listening")
		}
		time.Sleep(10 * time.Millisecond)
	}

	resp, err := http.Get("http://" + addr + "/api/upgrades/stream")
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	require.Equal(t, http.StatusOK, resp.StatusCode)

	select {
	case <-streaming:
	case <-time.After(2 * time.Second):
		t.Fatal("stream handler was never entered")
	}

	start := time.Now()
	cancel()

	select {
	case err := <-errCh:
		require.NoError(t, err)
		require.Less(t, time.Since(start), 3*time.Second,
			"shutdown should end the stream instead of waiting out the grace period")
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not stop while a stream was connected")
	}
}
