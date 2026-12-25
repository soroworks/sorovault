package refresher_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stellar/go-stellar-sdk/strkey"
	"github.com/stellar/go-stellar-sdk/xdr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/refresher"
	"github.com/soroworks/sorovault/internal/registry"
	"github.com/soroworks/sorovault/internal/spec"
	"github.com/soroworks/sorovault/internal/stellar"
	"github.com/soroworks/sorovault/internal/stellar/stellartest"
	"github.com/soroworks/sorovault/internal/store"
	"github.com/soroworks/sorovault/internal/wasm"
	"github.com/soroworks/sorovault/internal/wasm/wasmtest"
)

const interval = time.Hour

// clock is a settable time source shared by the store and the refresher, so
// "stale" is decided by the test rather than the wall clock.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// contractID derives a distinct, valid contract strkey from n.
func contractID(t *testing.T, n int) string {
	t.Helper()
	var raw [32]byte
	raw[0], raw[1] = byte(n), byte(n>>8) //nolint:gosec // n is a small test counter
	id, err := strkey.Encode(strkey.VersionByteContract, raw[:])
	require.NoError(t, err)
	return id
}

func moduleWith(t *testing.T, fnName string) []byte {
	t.Helper()
	entry := xdr.ScSpecEntry{
		Kind: xdr.ScSpecEntryKindScSpecEntryFunctionV0,
		FunctionV0: &xdr.ScSpecFunctionV0{
			Name:    xdr.ScSymbol(fnName),
			Inputs:  []xdr.ScSpecFunctionInputV0{},
			Outputs: []xdr.ScSpecTypeDef{},
		},
	}
	body, err := entry.MarshalBinary()
	require.NoError(t, err)
	return wasmtest.Module(wasmtest.Section{Name: wasm.SectionContractSpec, Body: body})
}

type fixture struct {
	reg   *registry.Registry
	fake  *stellartest.Fake
	db    *store.Memory
	clock *clock
	log   *slog.Logger
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	c := &clock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	db := store.NewMemory()
	db.SetClock(c.Now)
	fake := stellartest.New()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	reg := registry.New(fake, spec.XDRDecoder{}, db, registry.Options{Logger: log})
	return &fixture{reg: reg, fake: fake, db: db, clock: c, log: log}
}

func (f *fixture) refresher(t *testing.T) *refresher.Refresher {
	t.Helper()
	r, err := refresher.New(f.reg, refresher.Options{
		Interval: interval,
		Logger:   f.log,
		Now:      f.clock.Now,
		Wait: func(ctx context.Context, d time.Duration) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			f.clock.Advance(d)
			return nil
		},
	})
	require.NoError(t, err)
	return r
}

// refresherWithSubscriptionClient builds a refresher whose subscription
// deliveries use client. Tests that use loopback httptest servers need it
// because the default delivery client blocks private destinations.
func (f *fixture) refresherWithSubscriptionClient(t *testing.T, client *http.Client) *refresher.Refresher {
	t.Helper()
	r, err := refresher.New(f.reg, refresher.Options{
		Interval:           interval,
		Logger:             f.log,
		Now:                f.clock.Now,
		SubscriptionClient: client,
		Wait: func(ctx context.Context, d time.Duration) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			f.clock.Advance(d)
			return nil
		},
	})
	require.NoError(t, err)
	return r
}

// refresherWith builds a refresher that reports upgrades to a webhook.
func (f *fixture) refresherWith(t *testing.T, opts refresher.WebhookOptions) *refresher.Refresher {
	t.Helper()

	opts.Logger = f.log
	webhook, err := refresher.NewWebhook(opts)
	require.NoError(t, err)

	r, err := refresher.New(f.reg, refresher.Options{
		Interval: interval,
		Logger:   f.log,
		Notifier: webhook,
		Now:      f.clock.Now,
		Wait: func(ctx context.Context, d time.Duration) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			f.clock.Advance(d)
			return nil
		},
	})
	require.NoError(t, err)
	return r
}

func TestSweepSpreadsRefreshesAcrossInterval(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for i := 0; i < 4; i++ {
		f.register(t, contractID(t, i), "hello")
	}
	f.clock.Advance(interval + time.Minute)

	var waits []time.Duration
	r, err := refresher.New(f.reg, refresher.Options{
		Interval: interval,
		Logger:   f.log,
		Now:      f.clock.Now,
		Wait: func(ctx context.Context, d time.Duration) error {
			waits = append(waits, d)
			f.clock.Advance(d)
			return ctx.Err()
		},
	})
	require.NoError(t, err)

	sum, err := r.Sweep(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 4, sum.Checked)
	assert.Equal(t, []time.Duration{interval / 4, interval / 4, interval / 4}, waits,
		"refreshes after the first must start at evenly spaced offsets")
}

func (f *fixture) register(t *testing.T, id, fn string) {
	t.Helper()
	f.fake.Deploy(id, moduleWith(t, fn))
	_, err := f.reg.Register(context.Background(), id)
	require.NoError(t, err)
}

// ExampleNew builds a Refresher over an offline registry, then shows that a
// missing interval is refused rather than left to spin.
func ExampleNew() {
	reg := registry.New(stellartest.New(), spec.XDRDecoder{}, store.NewMemory(), registry.Options{})

	r, err := refresher.New(reg, refresher.Options{Interval: time.Hour})
	fmt.Println(r.Broker() != nil, err)

	_, err = refresher.New(reg, refresher.Options{})
	fmt.Println(err)

	// Output:
	// true <nil>
	// refresher: interval must be positive, got 0s
}

func TestNewRejectsNonPositiveInterval(t *testing.T) {
	t.Parallel()
	for _, d := range []time.Duration{0, -time.Second} {
		_, err := refresher.New(newFixture(t).reg, refresher.Options{Interval: d})
		assert.Error(t, err, "interval %s", d)
	}
}

// TestNewIntervalBoundaries adds the boundary cases the loop above does not
// cover: the minimum positive value that must succeed, and -1ns (the first
// value below zero) that must fail.
func TestNewIntervalBoundaries(t *testing.T) {
	t.Parallel()

	for name, d := range map[string]time.Duration{
		"negative one nanosecond": -time.Nanosecond,
		"zero nanoseconds":        0,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := refresher.New(newFixture(t).reg, refresher.Options{Interval: d})
			assert.Error(t, err, "non-positive interval %s must be rejected", d)
		})
	}

	t.Run("minimum positive one nanosecond", func(t *testing.T) {
		t.Parallel()
		r, err := refresher.New(newFixture(t).reg, refresher.Options{Interval: time.Nanosecond})
		require.NoError(t, err)
		assert.NotNil(t, r)
	})
}

// TestLastSweepReportsTheMostRecentSweep proves the in-memory summary the
// statistics endpoint reads is recorded once Run completes a sweep, and not
// before.
func TestLastSweepReportsTheMostRecentSweep(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.register(t, contractID(t, 1), "hello")
	f.clock.Advance(interval + time.Minute)

	r := f.refresher(t)
	_, ok := r.LastSweep()
	assert.False(t, ok, "no sweep has finished yet")

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()

	require.Eventually(t, func() bool {
		_, ok := r.LastSweep()
		return ok
	}, 5*time.Second, 10*time.Millisecond)

	record, ok := r.LastSweep()
	require.True(t, ok)
	assert.Equal(t, refresher.Summary{Checked: 1}, record.Summary)
	assert.Equal(t, f.clock.Now().UTC(), record.CompletedAt)

	cancel()
	require.NoError(t, <-done)
}

func TestSweepSkipsRecentlyRefreshed(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.register(t, contractID(t, 1), "hello")

	f.clock.Advance(interval / 2)
	before := f.fake.Calls["WasmHash"]

	sum, err := f.refresher(t).Sweep(context.Background())
	require.NoError(t, err)

	assert.Equal(t, refresher.Summary{}, sum)
	assert.Equal(t, before, f.fake.Calls["WasmHash"], "a fresh contract must not cost an RPC call")
}

// TestSweepAllRefreshesRecentlyRefreshedContracts proves the manual sweep
// ignores staleness: it is one pass over everything, for cron and recovery.
func TestSweepAllRefreshesRecentlyRefreshedContracts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for i := 0; i < 3; i++ {
		f.register(t, contractID(t, i), "hello")
	}

	before := f.fake.Calls["WasmHash"]
	r := f.refresher(t)

	sum, err := r.Sweep(context.Background())
	require.NoError(t, err)
	assert.Equal(t, refresher.Summary{}, sum, "a scheduled sweep has nothing stale to do")

	sum, err = r.SweepAll(context.Background())
	require.NoError(t, err)
	assert.Equal(t, refresher.Summary{Checked: 3}, sum)
	assert.Equal(t, 3, f.fake.Calls["WasmHash"]-before,
		"every contract must be checked even though it was just refreshed")
}

func TestSweepDetectsUpgrade(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := contractID(t, 1)
	f.register(t, id, "hello")

	f.fake.Upgrade(id, moduleWith(t, "goodbye"))
	f.clock.Advance(interval + time.Minute)

	sum, err := f.refresher(t).Sweep(context.Background())
	require.NoError(t, err)
	assert.Equal(t, refresher.Summary{Checked: 1, Changed: 1}, sum)

	got, err := f.db.GetSpec(context.Background(), "testnet", id, "")
	require.NoError(t, err)
	require.Len(t, got.Interface.Functions, 1)
	assert.Equal(t, "goodbye", got.Interface.Functions[0].Name)

	versions, err := f.db.ListVersions(context.Background(), "testnet", id)
	require.NoError(t, err)
	assert.Len(t, versions, 2, "the superseded interface must be kept")
}

func TestSweepAdvancesLastRefreshedOnUnchanged(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := contractID(t, 1)
	f.register(t, id, "hello")

	f.clock.Advance(interval + time.Minute)
	r := f.refresher(t)
	fetches := f.fake.Calls["FetchContract"]

	sum, err := r.Sweep(context.Background())
	require.NoError(t, err)
	assert.Equal(t, refresher.Summary{Checked: 1}, sum)
	assert.Equal(t, fetches, f.fake.Calls["FetchContract"], "an unchanged contract must not be re-downloaded")

	// It was just confirmed, so an immediate second sweep has nothing to do.
	sum, err = r.Sweep(context.Background())
	require.NoError(t, err)
	assert.Equal(t, refresher.Summary{}, sum)
}

func TestSweepContinuesPastFailures(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	broken, kept := contractID(t, 1), contractID(t, 2)
	f.register(t, broken, "hello")
	f.register(t, kept, "hello")

	// One contract's RPC calls fail; the other must still be refreshed.
	f.fake.BeforeFetch = func(ctx context.Context, contractID string) error {
		if contractID == broken {
			return errors.New("rpc down")
		}
		return nil
	}
	f.fake.Upgrade(kept, moduleWith(t, "v2"))
	f.clock.Advance(interval + time.Minute)

	sum, err := f.refresher(t).Sweep(context.Background())
	require.NoError(t, err)
	assert.Equal(t, refresher.Summary{Checked: 2, Changed: 1, Failed: 1}, sum)
}

type rateLimitRegistry struct {
	refresher.Registry
	remaining int
}

func (r *rateLimitRegistry) Refresh(ctx context.Context, contractID string) (*registry.Result, error) {
	if r.remaining > 0 {
		r.remaining--
		return nil, stellar.ErrRateLimited
	}
	return r.Registry.Refresh(ctx, contractID)
}

func TestSweepBacksOffAndRetriesRateLimitedRefresh(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := contractID(t, 1)
	f.register(t, id, "hello")
	f.clock.Advance(interval + time.Minute)

	reg := &rateLimitRegistry{Registry: f.reg, remaining: 2}
	var waits []time.Duration
	r, err := refresher.New(reg, refresher.Options{
		Interval: interval,
		Logger:   f.log,
		Now:      f.clock.Now,
		Wait: func(ctx context.Context, delay time.Duration) error {
			waits = append(waits, delay)
			return ctx.Err()
		},
	})
	require.NoError(t, err)

	sum, err := r.Sweep(context.Background())
	require.NoError(t, err)
	assert.Equal(t, refresher.Summary{Checked: 1}, sum)
	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second}, waits)
}

func TestSweepStopsAfterRepeatedRateLimits(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	for i := 1; i <= 3; i++ {
		f.register(t, contractID(t, i), "hello")
	}

	f.clock.Advance(interval + time.Minute)

	reg := &rateLimitRegistry{Registry: f.reg, remaining: 10}
	var waits []time.Duration
	r, err := refresher.New(reg, refresher.Options{
		Interval: interval,
		Logger:   f.log,
		Now:      f.clock.Now,
		Wait: func(ctx context.Context, delay time.Duration) error {
			waits = append(waits, delay)
			return ctx.Err()
		},
	})
	require.NoError(t, err)

	sum, err := r.Sweep(context.Background())
	require.NoError(t, err)

	assert.Equal(t, refresher.Summary{
		Checked: 1,
		Failed:  1,
		Skipped: 2,
	}, sum)

	assert.Equal(t, []time.Duration{
		time.Second,
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
		16 * time.Second,
	}, waits)
}

// TestSweepCountsAMissingContractApart proves a contract that has gone from
// the network is not counted as a failure: the registry keeps what it knows
// about it, and says when it disappeared.
func TestSweepCountsAMissingContractApart(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := contractID(t, 1)
	f.register(t, id, "hello")

	f.fake.Remove(id)
	f.clock.Advance(interval + time.Minute)

	sum, err := f.refresher(t).Sweep(context.Background())
	require.NoError(t, err)
	assert.Equal(t, refresher.Summary{Checked: 1, Missing: 1}, sum,
		"a missing contract is not a failed refresh")

	got, err := f.db.GetContract(context.Background(), "testnet", id)
	require.NoError(t, err)
	require.NotNil(t, got.MissingSince, "the contract must be marked as missing")

	// The mark is not moved by the next sweep.
	first := *got.MissingSince
	f.clock.Advance(interval + time.Minute)
	sum, err = f.refresher(t).Sweep(context.Background())
	require.NoError(t, err)
	assert.Equal(t, refresher.Summary{Checked: 1, Missing: 1}, sum)

	got, err = f.db.GetContract(context.Background(), "testnet", id)
	require.NoError(t, err)
	require.NotNil(t, got.MissingSince)
	assert.Equal(t, first.UTC(), got.MissingSince.UTC(),
		"the mark says when the contract went away, not when it was last looked for")
}

// TestSweepClearsTheMissingMark proves a contract that comes back is
// marked live again.
func TestSweepClearsTheMissingMark(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := contractID(t, 1)
	f.register(t, id, "hello")

	f.fake.Remove(id)
	f.clock.Advance(interval + time.Minute)
	_, err := f.refresher(t).Sweep(context.Background())
	require.NoError(t, err)

	got, err := f.db.GetContract(context.Background(), "testnet", id)
	require.NoError(t, err)
	require.NotNil(t, got.MissingSince)

	f.fake.Deploy(id, moduleWith(t, "hello"))
	f.clock.Advance(interval + time.Minute)
	sum, err := f.refresher(t).Sweep(context.Background())
	require.NoError(t, err)
	assert.Equal(t, refresher.Summary{Checked: 1}, sum)

	got, err = f.db.GetContract(context.Background(), "testnet", id)
	require.NoError(t, err)
	assert.Nil(t, got.MissingSince)
}

// More contracts than fit on one listing page, every one of which moves to
// the front of the listing as it is refreshed. Each must be checked once.
// TestSweepAllEdgeCases covers what the happy path above does not: nothing
// to sweep, a listing one contract longer than a page, and a context that is
// already cancelled.
func TestSweepAllEdgeCases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		contracts    int
		cancelBefore bool
		want         refresher.Summary
		wantErr      error
	}{
		{
			name: "empty registry sweeps to a zero summary",
			want: refresher.Summary{},
		},
		{
			name:      "one contract past a full page is still refreshed",
			contracts: store.MaxLimit + 1,
			want:      refresher.Summary{Checked: store.MaxLimit + 1},
		},
		{
			name:         "pre-cancelled context refreshes nothing",
			contracts:    2,
			cancelBefore: true,
			want:         refresher.Summary{},
			wantErr:      context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			for i := 0; i < tt.contracts; i++ {
				f.register(t, contractID(t, i), "hello")
			}
			before := f.fake.Calls["WasmHash"]

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.cancelBefore {
				cancel()
			}

			sum, err := f.refresher(t).SweepAll(ctx)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, sum)
			assert.Equal(t, tt.want.Checked, f.fake.Calls["WasmHash"]-before,
				"each checked contract costs exactly one RPC call")
		})
	}
}

func TestSweepVisitsEveryContractAcrossPages(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	const n = store.MaxLimit + 25
	for i := 0; i < n; i++ {
		f.register(t, contractID(t, i), "hello")
		f.clock.Advance(time.Second)
	}
	f.clock.Advance(interval)
	before := f.fake.Calls["WasmHash"]

	sum, err := f.refresher(t).Sweep(context.Background())
	require.NoError(t, err)
	assert.Equal(t, n, sum.Checked)
	assert.Equal(t, n, f.fake.Calls["WasmHash"]-before)
}

func TestSweepFailsWhenNetworkUnresolvable(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.fake.NetworkErr = errors.New("rpc down")

	_, err := f.refresher(t).Sweep(context.Background())
	assert.ErrorContains(t, err, "rpc down")
}

// TestSweepEdgeCases covers the boundary conditions the Sweep tests above do
// not: an empty registry, and a context cancelled before and during a sweep.
func TestSweepEdgeCases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// contracts is how many stale contracts the registry holds.
		contracts int
		// cancelBefore cancels the context before Sweep is called.
		cancelBefore bool
		// cancelDuring cancels the context from inside the first refresh.
		cancelDuring bool
		want         refresher.Summary
		wantErr      error
	}{
		{
			name:      "empty registry sweeps to a zero summary",
			contracts: 0,
			want:      refresher.Summary{},
		},
		{
			name:         "pre-cancelled context fails before any contract is checked",
			contracts:    0,
			cancelBefore: true,
			// Resolving the network and the stale set goes through the same
			// context, so cancellation surfaces there even with no work to do.
			want:    refresher.Summary{},
			wantErr: context.Canceled,
		},
		{
			name:         "cancelled mid-sweep returns the context error and partial progress",
			contracts:    3,
			cancelDuring: true,
			// The in-flight refresh fails with the cancellation and is counted
			// as failed; the loop then stops before starting the second.
			want:    refresher.Summary{Checked: 1, Failed: 1},
			wantErr: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			for i := 0; i < tt.contracts; i++ {
				f.register(t, contractID(t, i+1), "hello")
				f.clock.Advance(time.Second)
			}
			if tt.contracts > 0 {
				f.clock.Advance(interval + time.Minute)
			}
			before := f.fake.Calls["WasmHash"]

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.cancelBefore {
				cancel()
			}
			if tt.cancelDuring {
				f.fake.BeforeFetch = func(context.Context, string) error {
					cancel()
					return nil
				}
			}

			sum, err := f.refresher(t).Sweep(ctx)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.want, sum)
			if tt.contracts == 0 {
				assert.Equal(t, before, f.fake.Calls["WasmHash"],
					"an empty registry must not cost any RPC calls")
			}
		})
	}
}

// TestSweepDefersWhenTheRegistryIsBusy proves a busy registry defers a
// refresh rather than failing it: the contract stays stale, so the next
// sweep picks it up.
func TestSweepDefersWhenTheRegistryIsBusy(t *testing.T) {
	t.Parallel()

	c := &clock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	db := store.NewMemory()
	db.SetClock(c.Now)
	fake := stellartest.New()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	reg := registry.New(fake, spec.XDRDecoder{}, db, registry.Options{
		Logger:         log,
		MaxConcurrent:  1,
		AcquireTimeout: 50 * time.Millisecond,
	})

	id := contractID(t, 1)
	fake.Deploy(id, moduleWith(t, "hello"))
	_, err := reg.Register(context.Background(), id)
	require.NoError(t, err)

	// Hold the only slot with a registration that does not finish.
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	fake.BeforeFetch = func(ctx context.Context, contractID string) error {
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	held := make(chan struct{})
	go func() {
		defer close(held)
		_, _ = reg.Register(context.Background(), id)
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the registration to start")
	}

	c.Advance(interval + time.Minute)
	r, err := refresher.New(reg, refresher.Options{Interval: interval, Logger: log, Now: c.Now})
	require.NoError(t, err)

	sum, err := r.Sweep(context.Background())
	require.NoError(t, err)
	assert.Equal(t, refresher.Summary{Checked: 1, Busy: 1}, sum,
		"a busy registry defers the refresh rather than failing it")

	close(release)
	<-held
}

func TestRunStopsOnCancel(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.register(t, contractID(t, 1), "hello")

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.refresher(t).Run(ctx) }()

	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancellation")
	}
}

// TestLastSweepEdgeCases covers the boundary conditions that
// TestLastSweepReportsTheMostRecentSweep does not: calling Sweep directly
// (which must not update LastSweep) and an empty registry (whose sweep
// produces an all-zero summary rather than leaving LastSweep unset).
func TestLastSweepEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("direct Sweep call does not update LastSweep", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.register(t, contractID(t, 1), "hello")
		f.clock.Advance(interval + time.Minute)
		r := f.refresher(t)

		sum, err := r.Sweep(context.Background())
		require.NoError(t, err)
		require.Equal(t, 1, sum.Checked)

		_, ok := r.LastSweep()
		assert.False(t, ok, "Sweep alone must not record a LastSweep entry; only the Run loop does")
	})

	t.Run("empty registry produces a zero-summary record on the first Run sweep", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		r := f.refresher(t)

		_, ok := r.LastSweep()
		require.False(t, ok, "no sweep has run yet")

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- r.Run(ctx) }()

		require.Eventually(t, func() bool {
			_, ok := r.LastSweep()
			return ok
		}, 5*time.Second, 10*time.Millisecond)

		record, ok := r.LastSweep()
		require.True(t, ok)
		assert.Equal(t, refresher.Summary{}, record.Summary,
			"a sweep over an empty registry produces an all-zero summary, not a missing entry")

		cancel()
		require.NoError(t, <-done)
	})
}

// TestRunEdgeCases covers the boundary conditions that TestRunStopsOnCancel
// does not: a pre-cancelled context (must not spin) and a network failure on
// the first sweep (must retry on the next tick rather than stopping Run).
func TestRunEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("pre-cancelled context returns nil without spinning", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		done := make(chan error, 1)
		go func() { done <- f.refresher(t).Run(ctx) }()

		select {
		case err := <-done:
			assert.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Fatal("Run did not return quickly on a pre-cancelled context")
		}
	})

	t.Run("a failing sweep is retried rather than stopping Run", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.fake.NetworkErr = errors.New("rpc down")
		r := f.refresher(t)

		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()

		err := r.Run(ctx)
		assert.NoError(t, err, "Run must return nil on context expiry, not the sweep error")

		_, ok := r.LastSweep()
		assert.False(t, ok, "a failed sweep must not be recorded in LastSweep")
	})
}
