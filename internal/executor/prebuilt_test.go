package executor

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nlewo/comin/pkg/protobuf"
)

func commitFile(t *testing.T, r *git.Repository, dir, filename, content string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, filename)), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, filename), []byte(content), 0o644))
	w, err := r.Worktree()
	require.NoError(t, err)
	_, err = w.Add(filename)
	require.NoError(t, err)
	hash, err := w.Commit(filename, &git.CommitOptions{Author: &object.Signature{Name: "t", Email: "t@example.com", When: time.Unix(0, 0)}})
	require.NoError(t, err)
	return hash.String()
}

func TestPrebuiltSystem(t *testing.T) {
	system := "/nix/store/ljmmgvwz9xzfzbjdr9n1xzzis7d8pyd1-nixos-system-host"
	dir := t.TempDir()
	r, err := git.PlainInit(dir, false)
	require.NoError(t, err)
	without := commitFile(t, r, dir, "flake.nix", "{}")
	with := commitFile(t, r, dir, ".comin/host", system+"\n")
	inSubdir := commitFile(t, r, dir, "sub/.comin/host", system)

	for _, tc := range []struct{ subdir, commit, hostname, expected string }{
		{".", without, "host", ""},
		{".", with, "host", system},
		{"", with, "host", system},
		{".", with, "other", ""},
		{"sub", with, "host", ""},
		{"sub", inSubdir, "host", system},
	} {
		got, err := prebuiltSystem(dir, tc.subdir, tc.commit, tc.hostname)
		assert.NoError(t, err)
		assert.Equal(t, tc.expected, got)
	}

	for _, invalid := range []string{"", "/etc/passwd", "/nix/store/", "/nix/store/a b", system + ".drv", system + "/bin", "--option"} {
		commit := commitFile(t, r, dir, ".comin/host", invalid+"\n")
		_, err := prebuiltSystem(dir, ".", commit, "host")
		assert.ErrorContains(t, err, "is not the store path of a system", invalid)
	}
	_, err = prebuiltSystem(dir, ".", "0123456789012345678901234567890123456789", "host")
	assert.Error(t, err)

	// The evaluation returns it without calling Nix
	e, err := NewGitNixFlake("nixosConfigurations", dir, false)
	require.NoError(t, err)
	source := &protobuf.Source{Source: &protobuf.Source_Git{Git: &protobuf.Git{SelectedCommitId: with, RepositorySubdir: ".", Hostname: "host"}}}
	drvPath, outPath, machineId, err := e.Eval(t.Context(), source, nil, nil)
	assert.NoError(t, err)
	assert.Equal(t, []string{system, system, ""}, []string{drvPath, outPath, machineId})
}
