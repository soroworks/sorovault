package refresher_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/soroworks/sorovault/internal/refresher"
	"github.com/soroworks/sorovault/internal/store"
)

func TestValidateWebhookURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{"public hostname", "https://hooks.example.test/sorovault", false},
		{"public literal", "http://93.184.216.34/hook", false},
		{"loopback literal", "http://127.0.0.1/hook", true},
		{"loopback hostname", "http://localhost:8080/hook", true},
		{"localhost subdomain", "http://api.localhost/hook", true},
		{"private 10/8", "http://10.0.0.5/hook", true},
		{"private 172.16/12", "http://172.16.0.1/hook", true},
		{"private 192.168/16", "http://192.168.1.10/hook", true},
		{"link-local metadata", "http://169.254.169.254/latest/meta-data", true},
		{"ipv6 loopback", "http://[::1]/hook", true},
		{"ipv6 link-local", "http://[fe80::1]/hook", true},
		{"mapped ipv4 loopback", "http://[::ffff:127.0.0.1]/hook", true},
		{"relative url", "/hook", true},
		{"non-http scheme", "file:///etc/passwd", true},
		{"shared address space", "http://100.64.0.1/hook", true},
		{"unspecified ipv4", "http://0.0.0.0/hook", true},
		{"missing host", "https:///hook", true},
		{"empty url", "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := refresher.ValidateWebhookURL(tc.url)
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestSweepBlocksPrivateSubscriptionDelivery(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	rec, url := newRecorder(t)
	f := newFixture(t)
	id := contractID(t, 1)
	f.register(t, id, "v1")

	_, err := f.db.Subscribe(ctx, "testnet", []string{id}, url)
	require.NoError(t, err)

	f.fake.Upgrade(id, moduleWith(t, "v2"))
	f.clock.Advance(interval + time.Minute)

	_, err = f.refresher(t).Sweep(ctx)
	require.NoError(t, err)
	assert.Empty(t, rec.all(), "a subscription to a loopback address must not receive deliveries")
}

func TestUpgradeEventIDIncludesObservedTime(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	first := store.Upgrade{
		Network:     "testnet",
		ContractID:  contractID(t, 1),
		NewWasmHash: "abc",
		ObservedAt:  base,
	}
	second := first
	second.ObservedAt = base.Add(time.Minute)

	firstID := refresher.UpgradeEventID(first)
	secondID := refresher.UpgradeEventID(second)
	assert.NotEqual(t, firstID, secondID, "returning to the same hash later must have a new event ID")
	assert.True(t, refresher.MatchesUpgradeEventID(first, firstID))
	assert.False(t, refresher.MatchesUpgradeEventID(first, secondID))
	assert.True(t, refresher.MatchesUpgradeEventID(first, first.Network+":"+first.ContractID+":"+first.NewWasmHash),
		"legacy compact IDs still match")
}
