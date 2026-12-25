package store_test

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/soroworks/sorovault/internal/model"
	"github.com/soroworks/sorovault/internal/store"
)

// ExampleNewMemory shows the in-memory store standing in for Postgres: it needs
// no database, so a test or a local run can register a contract and read it
// straight back. Close releases nothing, but calling it keeps the two stores
// interchangeable.
func ExampleNewMemory() {
	s := store.NewMemory()
	defer func() { _ = s.Close() }()

	ctx := context.Background()
	const contractID = "CDZZXVGUCLBUTE3WDD6TF2NXPTBPOYTVPPBBIZMSPVIQLUG226XJ4PAN"

	iface := &model.Interface{Functions: []model.Function{{Name: "transfer"}}}
	if err := s.Save(ctx, store.Contract{
		ContractID:      contractID,
		Network:         "testnet",
		CurrentWasmHash: "hash-1",
	}, iface); err != nil {
		panic(err)
	}

	got, err := s.GetContract(ctx, "testnet", contractID)
	if err != nil {
		panic(err)
	}
	fmt.Println(got.Network, got.CurrentWasmHash)

	// Output:
	// testnet hash-1
}

// ExampleNewPostgres shows that the constructor validates the pool size before
// it dials the database: a minimum larger than the maximum is rejected up
// front, so this example documents the check without a running Postgres.
func ExampleNewPostgres() {
	// poolURL (from pool_test.go) names a database that need not exist: the
	// size check fails before the connection string is ever dialled.
	_, err := store.NewPostgres(
		context.Background(),
		poolURL,
		store.PoolOptions{MaxConns: 2, MinConns: 5},
	)
	fmt.Println(err)

	// Output:
	// store: pool minimum of 5 connections exceeds its maximum of 2
}

// ExampleNewPostgresFromPool shows a caller sharing its own pgx pool with the
// store. The store borrows the pool rather than owning it, so the store's Close
// is a no-op and the caller stays responsible for closing the pool. The
// connection string is only parsed here, never dialled, so the example runs
// offline.
func ExampleNewPostgresFromPool() {
	// poolURL (from pool_test.go) is only parsed, never dialled.
	pool, err := pgxpool.New(context.Background(), poolURL+"&pool_max_conns=4")
	if err != nil {
		panic(err)
	}
	defer pool.Close() // the caller owns the pool, not the store

	s := store.NewPostgresFromPool(pool)
	fmt.Println(s.Close()) // closing the store leaves the borrowed pool open
	fmt.Println(s.PoolConfig().MaxConns)

	// Output:
	// <nil>
	// 4
}
