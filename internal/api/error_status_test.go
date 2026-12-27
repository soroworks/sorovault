package api

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/soroworks/sorovault/internal/stellar"
)

// TestIsBadContractIDUsesTheSentinel proves the 400 mapping matches the
// exported error rather than the wording of its message, so rewording the
// message cannot silently turn the 400 into a 500.
func TestIsBadContractIDUsesTheSentinel(t *testing.T) {
	t.Parallel()

	assert.True(t, isBadContractID(stellar.ValidateContractID("nope")),
		"the error ValidateContractID returns is recognised")
	assert.True(t, isBadContractID(fmt.Errorf("contract %q rejected: %w", "nope", stellar.ErrInvalidContractID)),
		"a wrapped sentinel is recognised whatever the surrounding text says")
	assert.False(t, isBadContractID(errors.New(`"nope" is not a valid contract address`)),
		"message text alone no longer decides the status code")
}
