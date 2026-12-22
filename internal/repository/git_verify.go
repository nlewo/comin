package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
)

// selectedCommitSignedBy returns who signed the commit, or why nobody did. GPG keys are
// checked here, as before. An SSH signature is checked by OpenSSH only, which reads the
// allowed signers file on every call: a key removed from the file stops verifying at once,
// without a restart, every line OpenSSH accepts is accepted, and an empty or unreadable
// file verifies nothing.
func (r *repository) selectedCommitSignedBy(commitId string) (string, error) {
	var verifyErr error
	if len(r.gpgPubliKeys) > 0 {
		signedBy, err := commitSignedBy(r.Repository, commitId, r.gpgPubliKeys, nil)
		if err == nil {
			return signedBy, nil
		}
		verifyErr = err
	}
	if r.GitConfig.SshAllowedSignersPath != "" {
		signedBy, err := commitSignedBySSHWithGit(r.GitConfig.Path, commitId, r.GitConfig.SshAllowedSignersPath)
		if err == nil {
			err = touchedIfSecurityKey(r.Repository, commitId)
		}
		if err == nil {
			return signedBy, nil
		}
		verifyErr = errors.Join(verifyErr, err)
	}
	return "", verifyErr
}

// What ssh-keygen prints, through `git verify-commit --raw`, for a signature that is
// good and made by a key of the allowed signers file.
var gitGoodSignature = regexp.MustCompile(`(?m)^Good "git" signature for (\S+) with `)

// commitSignedBySSHWithGit asks git, and so OpenSSH, whether the commit carries a good
// SSH signature by a signer of the allowed signers file, and returns that signer's
// principal. OpenSSH knows signature formats the Go SSH library does not, such as the
// one a WebAuthn authenticator makes (webauthn-sk-ecdsa-sha2-nistp256@openssh.com).
//
// git runs with this repository's own configuration only: no user configuration, and
// the format, the signers file and the verifying program are given on the command line.
func commitSignedBySSHWithGit(repositoryPath, commitId, allowedSignersPath string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git",
		"-C", repositoryPath,
		"-c", "gpg.format=ssh",
		"-c", "gpg.ssh.allowedSignersFile="+allowedSignersPath,
		"-c", "gpg.ssh.program=ssh-keygen",
		"verify-commit", "--raw", commitId,
	)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("commit %s is not signed by an allowed SSH signer: git verify-commit: %w: %s", commitId, err, firstLine(stderr.String()))
	}
	// git's exit status says the signature is good and its signer allowed; the principal
	// is only read from the output, and a commit without one is refused.
	match := gitGoodSignature.FindSubmatch(stderr.Bytes())
	if match == nil {
		return "", fmt.Errorf("commit %s: git verify-commit named no signer", commitId)
	}
	return string(match[1]), nil
}

// The authenticator's "user present" flag, the first byte after a security key's
// signature (PROTOCOL.u2f).
const skUserPresent = 0x01

// touchedIfSecurityKey refuses a security-key signature made without a touch. OpenSSH's
// signature check does not look at the authenticator's flags (sshd does, for logins), and
// whoever holds the key handle can ask a plugged-in stick for a signature without one.
func touchedIfSecurityKey(r *git.Repository, commitId string) error {
	commit, err := r.CommitObject(plumbing.NewHash(commitId))
	if err != nil {
		return err
	}
	signature, err := parseSSHSignature(commit.PGPSignature)
	if err != nil {
		return fmt.Errorf("commit %s: %w", commitId, err)
	}
	format := signature.signature.Format
	if !strings.HasPrefix(format, "sk-") && !strings.HasPrefix(format, "webauthn-sk-") {
		return nil
	}
	if rest := signature.signature.Rest; len(rest) == 0 || rest[0]&skUserPresent == 0 {
		return fmt.Errorf("commit %s is signed by a security key without a touch", commitId)
	}
	return nil
}

// firstLine is the first line of text, cut to a length fit for a status message.
func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if len(line) > 200 {
		line = line[:200]
	}
	return line
}
