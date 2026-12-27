package api_test

import (
	"context"
	"encoding/xml"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/stellar/stellartest"
	"github.com/soroworks/sorovault/internal/store"
)

// fixedUpgradesStore answers ListUpgrades with a set history, so a test can
// put the feed in front of one the registry would take many refreshes to
// build.
type fixedUpgradesStore struct {
	store.Store
	upgrades []store.Upgrade
}

func (s fixedUpgradesStore) ListUpgrades(context.Context, store.UpgradeFilter) (*store.UpgradePage, error) {
	return &store.UpgradePage{Upgrades: s.upgrades, Total: len(s.upgrades)}, nil
}

// TestUpgradesAtomEntryIDsAreUnique checks that a contract which returns to
// an old WASM and upgrades to the same hash again gets a new entry ID for the
// second upgrade, so a feed reader does not drop it as already seen.
func TestUpgradesAtomEntryIDsAreUnique(t *testing.T) {
	t.Parallel()

	hashA := strings.Repeat("a", 64)
	hashB := strings.Repeat("b", 64)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	// Newest first, as the store returns them: A to B, back to A, to B again.
	upgrades := []store.Upgrade{
		{ContractID: idA, Network: "testnet", OldWasmHash: hashA, NewWasmHash: hashB, ObservedAt: start.Add(3 * time.Hour)},
		{ContractID: idA, Network: "testnet", OldWasmHash: hashB, NewWasmHash: hashA, ObservedAt: start.Add(2 * time.Hour)},
		{ContractID: idA, Network: "testnet", OldWasmHash: hashA, NewWasmHash: hashB, ObservedAt: start.Add(time.Hour)},
	}
	h := newHarnessWithStore(t, stellartest.New(), fixedUpgradesStore{Store: store.NewMemory(), upgrades: upgrades})

	type atomDocument struct {
		Entries []struct {
			ID string `xml:"id"`
		} `xml:"entry"`
	}
	entryIDs := func() []string {
		t.Helper()
		resp, raw := h.do(t, http.MethodGet, "/api/upgrades.atom", "")
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

		var feed atomDocument
		require.NoError(t, xml.Unmarshal(raw, &feed))
		ids := make([]string, 0, len(feed.Entries))
		for _, entry := range feed.Entries {
			ids = append(ids, entry.ID)
		}
		return ids
	}

	ids := entryIDs()
	require.Len(t, ids, 3)
	assert.NotEqual(t, ids[0], ids[2], "two upgrades to the same hash must not share an entry ID")

	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		assert.False(t, seen[id], "entry ID %s appears twice", id)
		seen[id] = true
	}

	assert.Equal(t,
		"urn:sorovault:upgrade:testnet:"+idA+":"+hashB+":2026-01-01T03:00:00Z", ids[0],
		"the ID names the upgrade and when it was observed")
	assert.Equal(t, ids, entryIDs(), "entry IDs must not change between fetches")
}
