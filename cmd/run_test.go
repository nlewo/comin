package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnsureStateDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	require.NoError(t, ensureStateDir(dir))
	require.DirExists(t, dir)

	for _, tc := range []struct{ before, want os.FileMode }{
		{0700, 0700},
		{0750, 0750},
		{0755, 0755},
		{0770, 0750},
		{0775, 0755},
		{0777, 0755},
	} {
		require.NoError(t, os.Chmod(dir, tc.before))
		require.NoError(t, ensureStateDir(dir))
		info, err := os.Stat(dir)
		require.NoError(t, err)
		require.Equal(t, tc.want, info.Mode().Perm(), "initial mode: %04o", tc.before)
	}
}
