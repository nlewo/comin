package executor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// prebuiltDir is the directory of the repository where a CI can leave
// the store path of the system it built for a commit, in a file named
// after the host.
const prebuiltDir = ".comin"

// prebuiltSystem returns the store path found in the file
// .comin/<hostname> of a commit, or an empty string without this file.
// Such a system is not evaluated: it is downloaded from the
// substituters of the Nix configuration, which also check its signature.
func prebuiltSystem(repositoryPath, subdir, commitId, hostname string) (storePath string, err error) {
	r, err := git.PlainOpen(repositoryPath)
	if err != nil {
		return "", fmt.Errorf("prebuilt: failed to open the repository %s: %w", repositoryPath, err)
	}
	commit, err := r.CommitObject(plumbing.NewHash(commitId))
	if err != nil {
		return "", fmt.Errorf("prebuilt: failed to read the commit %s: %w", commitId, err)
	}
	filename := path.Join(subdir, prebuiltDir, hostname)
	file, err := commit.File(filename)
	if errors.Is(err, object.ErrFileNotFound) {
		return "", nil
	} else if err != nil {
		return "", fmt.Errorf("prebuilt: failed to read %s: %w", filename, err)
	}
	content, err := file.Contents()
	if err != nil {
		return "", fmt.Errorf("prebuilt: failed to read %s: %w", filename, err)
	}
	storePath = strings.TrimSpace(content)
	name, found := strings.CutPrefix(storePath, "/nix/store/")
	if !found || name == "" || strings.ContainsAny(name, "/ \t\r\n") || isDerivation(name) {
		return "", fmt.Errorf("prebuilt: the content '%.100s' of %s is not the store path of a system", storePath, filename)
	}
	return storePath, nil
}

func isDerivation(storePath string) bool {
	return strings.HasSuffix(storePath, ".drv")
}

// realisePrebuilt downloads a store path. This never builds anything
// because the derivation is not known.
func realisePrebuilt(ctx context.Context, storePath string, stdout, stderr io.WriteCloser) error {
	return runNixCommand(ctx, "nix-store", []string{"--realise", storePath}, stdout, stderr)
}
