package main

import (
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // register pgx driver for the seeding connection

	"github.com/stretchr/testify/require"
)

// repoRoot is where the scripts live, from this package's directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	return root
}
