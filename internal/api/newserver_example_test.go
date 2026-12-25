package api_test

import (
	"fmt"
	"io"
	"log/slog"

	"github.com/soroworks/sorovault/internal/api"
	"github.com/soroworks/sorovault/internal/registry"
	"github.com/soroworks/sorovault/internal/spec"
	"github.com/soroworks/sorovault/internal/stellar/stellartest"
	"github.com/soroworks/sorovault/internal/store"
)

// ExampleNewServer builds an API server over an in-memory registry and a
// discarding logger, then confirms it exposes its HTTP routes. This is the
// minimal wiring a caller needs before mounting Routes on an http.Server.
func ExampleNewServer() {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	reg := registry.New(stellartest.New(), spec.XDRDecoder{}, store.NewMemory(), registry.Options{})

	srv := api.NewServer(reg, log)

	fmt.Println(srv != nil)
	fmt.Println(srv.Routes() != nil)
	// Output:
	// true
	// true
}
