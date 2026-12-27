package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCodegenAcceptsTheExamplesLanguage checks `--lang examples` is a first
// class value alongside ts and md: accepted ones get as far as needing the
// database, and rejected ones fail with the message that names the choice.
func TestCodegenAcceptsTheExamplesLanguage(t *testing.T) {
	// No t.Parallel: runWithoutDatabase changes the process environment.

	t.Run("examples is a supported language", func(t *testing.T) {
		run := runWithoutDatabase(t, "codegen", testContractID, "--lang", "examples")
		// Accepted, so the command runs past validation and stops where
		// every other command stops with no database at all.
		require.Error(t, run.err)
		assert.Contains(t, run.err.Error(), "DATABASE_URL")
		assert.Zero(t, run.rpc.accepted.Load(),
			"validation passing sends the command to the database, not to RPC")
	})

	t.Run("an unknown language is refused", func(t *testing.T) {
		run := runWithoutDatabase(t, "codegen", testContractID, "--lang", "yaml")
		require.Error(t, run.err)
		assert.Contains(t, run.err.Error(), "unsupported --lang")
		assert.Contains(t, run.err.Error(), "examples", "the message names what is supported")
		assert.Zero(t, run.rpc.accepted.Load(),
			"an unsupported language is refused before anything is contacted")
	})

	t.Run("examples cannot be packaged", func(t *testing.T) {
		run := runWithoutDatabase(t, "codegen", testContractID,
			"--lang", "examples", "--package", "--name", "@acme/example")
		require.Error(t, run.err)
		assert.Contains(t, run.err.Error(), "--lang examples cannot be packaged")
		assert.Zero(t, run.rpc.accepted.Load())
	})

	t.Run("md is still refused as a package", func(t *testing.T) {
		run := runWithoutDatabase(t, "codegen", testContractID, "--lang", "md", "--package", "--name", "@acme/example")
		require.Error(t, run.err)
		assert.Contains(t, run.err.Error(), "--lang md cannot be packaged")
	})
}

// TestCodegenLangIsCaseInsensitive checks --lang accepts any letter case and
// surrounding space, because the value names a format rather than a path.
func TestCodegenLangIsCaseInsensitive(t *testing.T) {
	// No t.Parallel: runWithoutDatabase changes the process environment.

	for _, lang := range []string{"TS", "Ts", " ts ", "GO", "Py", "MD", "Examples"} {
		t.Run(lang, func(t *testing.T) {
			run := runWithoutDatabase(t, "codegen", testContractID, "--lang", lang)
			require.Error(t, run.err)
			assert.Contains(t, run.err.Error(), "DATABASE_URL",
				"--lang %q is accepted, so the command runs on to the database", lang)
			assert.NotContains(t, run.err.Error(), "unsupported --lang")
		})
	}
}

// TestCodegenNameOnlyWhereItIsUsed checks --name is refused in the modes that
// would otherwise accept the flag and ignore it.
func TestCodegenNameOnlyWhereItIsUsed(t *testing.T) {
	// No t.Parallel: runWithoutDatabase changes the process environment.

	for _, lang := range []string{"ts", "typescript", "py", "md", "examples"} {
		t.Run("refused for "+lang, func(t *testing.T) {
			run := runWithoutDatabase(t, "codegen", testContractID, "--lang", lang, "--name", "acme")
			require.Error(t, run.err)
			assert.Contains(t, run.err.Error(), "--name applies only to --package or --lang go")
			assert.Zero(t, run.rpc.accepted.Load(),
				"the flag is refused before anything is contacted")
		})
	}

	t.Run("kept for go", func(t *testing.T) {
		run := runWithoutDatabase(t, "codegen", testContractID, "--lang", "go", "--name", "acme")
		require.Error(t, run.err)
		assert.Contains(t, run.err.Error(), "DATABASE_URL")
	})

	t.Run("kept for a package", func(t *testing.T) {
		run := runWithoutDatabase(t, "codegen", testContractID,
			"--package", "--name", "@acme/example")
		require.Error(t, run.err)
		assert.Contains(t, run.err.Error(), "DATABASE_URL")
	})
}
