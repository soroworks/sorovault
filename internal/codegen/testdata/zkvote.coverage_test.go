package zkvote

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInitialize covers the happy path (a client built with valid addresses
// encodes the initialize call into an operation) and two error paths: an
// invalid contract ID fails when the operation is built, and an invalid admin
// address fails while the arguments are encoded.
func TestInitialize(t *testing.T) {
	t.Parallel()

	params := VoteParams{
		BirthDateLowerbound: 1,
		VoteScope:           42,
		VotingQuestion:      "Adopt the proposal?",
	}

	tests := []struct {
		name       string
		contractID string
		admin      string
		wantErr    bool
	}{
		{
			name:       "valid contract and addresses returns an operation",
			contractID: ContractID,
			admin:      ContractID,
			wantErr:    false,
		},
		{
			name:       "invalid contract ID returns an error",
			contractID: "not-a-valid-contract-id",
			admin:      ContractID,
			wantErr:    true,
		},
		{
			name:       "invalid admin address returns an error",
			contractID: ContractID,
			admin:      "not-an-address",
			wantErr:    true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := NewClient(tt.contractID, Network)
			op, err := client.Initialize(tt.admin, ContractID, params, []string{"Yes", "No"})
			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, op, "no operation is returned on error")
			} else {
				require.NoError(t, err)
				assert.NotNil(t, op, "a valid initialize call returns an operation")
			}
		})
	}
}

// TestVote covers the happy path (a valid voter and contract ID encode the
// vote call into an operation) and two error paths: an invalid contract ID
// fails when the operation is built, and an invalid voter address fails while
// the arguments are encoded.
func TestVote(t *testing.T) {
	t.Parallel()

	pubSignals := make([][32]byte, 5)
	var a [64]byte
	var b [128]byte
	var c [64]byte

	tests := []struct {
		name       string
		contractID string
		voter      string
		wantErr    bool
	}{
		{
			name:       "valid contract and voter returns an operation",
			contractID: ContractID,
			voter:      ContractID,
			wantErr:    false,
		},
		{
			name:       "invalid contract ID returns an error",
			contractID: "not-a-valid-contract-id",
			voter:      ContractID,
			wantErr:    true,
		},
		{
			name:       "invalid voter address returns an error",
			contractID: ContractID,
			voter:      "not-an-address",
			wantErr:    true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := NewClient(tt.contractID, Network)
			op, err := client.Vote(tt.voter, 0, pubSignals, a, b, c)
			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, op, "no operation is returned on error")
			} else {
				require.NoError(t, err)
				assert.NotNil(t, op, "a valid vote call returns an operation")
			}
		})
	}
}

// ExampleNewClient shows constructing a client for the generated contract and
// reading back the identity it was built for.
func ExampleNewClient() {
	client := NewClient(ContractID, Network)

	fmt.Println(client.ContractID)
	fmt.Println(client.Network)
	fmt.Println(client.WasmHash)
	// Output:
	// CDZZXVGUCLBUTE3WDD6TF2NXPTBPOYTVPPBBIZMSPVIQLUG226XJ4PAN
	// testnet
	// abc123
}
