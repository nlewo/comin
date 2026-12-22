package repository

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/asn1"
	"io"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/nlewo/comin/internal/prometheus"
	"github.com/nlewo/comin/internal/types"
	"github.com/stretchr/testify/assert"
	"golang.org/x/crypto/ssh"
)

// gitIn runs git in dir, with input on stdin, and returns its trimmed output.
func gitIn(t *testing.T, dir string, input []byte, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null")
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.CombinedOutput()
	assert.Nil(t, err, string(out))
	return strings.TrimSpace(string(out))
}

// webauthnRepository is a repository whose main is the fixture commit: signed by a WebAuthn
// assertion (webauthn-sk-ecdsa-sha2-nistp256@openssh.com) from a throwaway software key, as
// a passkey signs in a browser. It returns the directory, the commit and the fixture's
// signers file.
func webauthnRepository(t *testing.T) (dir, commitId, allowedSignersPath string) {
	t.Helper()
	dir = t.TempDir()
	gitIn(t, dir, nil, "init", "-q", "-b", "main")
	gitIn(t, dir, nil, "hash-object", "-t", "tree", "-w", "--stdin") // the empty tree
	commit, err := os.ReadFile("testdata/webauthn-commit")
	assert.Nil(t, err)
	commitId = gitIn(t, dir, commit, "hash-object", "-t", "commit", "-w", "--stdin")
	gitIn(t, dir, nil, "update-ref", "refs/heads/main", commitId)
	allowedSignersPath, err = filepath.Abs("testdata/webauthn-allowed-signers")
	assert.Nil(t, err)
	return dir, commitId, allowedSignersPath
}

func TestGitVerifiesAnOrdinarySSHSignature(t *testing.T) {
	dir, allowedSignersPath, commitId := initSSHSignedRemoteRepository(t)

	signedBy, err := commitSignedBySSHWithGit(dir, commitId, allowedSignersPath)
	assert.Nil(t, err)
	assert.Equal(t, "ssh@example.com", signedBy)
}

func TestGitVerifiesAWebAuthnSignature(t *testing.T) {
	dir, commitId, allowedSignersPath := webauthnRepository(t)

	// The check in Go does not know the format, which is why git is asked.
	signers, err := os.ReadFile(allowedSignersPath)
	assert.Nil(t, err)
	parsed, err := parseSSHAllowedSigners(string(signers))
	assert.Nil(t, err)
	repository, err := git.PlainOpen(dir)
	assert.Nil(t, err)
	_, err = commitSignedBySSH(repository, commitId, parsed)
	assert.NotNil(t, err)

	signedBy, err := commitSignedBySSHWithGit(dir, commitId, allowedSignersPath)
	assert.Nil(t, err)
	assert.Equal(t, "approver@example.com", signedBy)
}

func TestGitRefusesWhatIsNotSignedByAnAllowedSigner(t *testing.T) {
	dir, commitId, allowedSignersPath := webauthnRepository(t)
	otherDir, otherSigners, otherCommit := initSSHSignedRemoteRepository(t)

	// A good signature by a key that is not in the file.
	_, err := commitSignedBySSHWithGit(dir, commitId, otherSigners)
	assert.ErrorContains(t, err, "not signed by an allowed SSH signer")
	_, err = commitSignedBySSHWithGit(otherDir, otherCommit, allowedSignersPath)
	assert.ErrorContains(t, err, "not signed by an allowed SSH signer")

	// The same signature over another message.
	commit, err := os.ReadFile("testdata/webauthn-commit")
	assert.Nil(t, err)
	changed := bytes.Replace(commit, []byte("signed on a phone"), []byte("signed on a phony"), 1)
	assert.NotEqual(t, commit, changed)
	changedId := gitIn(t, dir, changed, "hash-object", "-t", "commit", "-w", "--stdin")
	_, err = commitSignedBySSHWithGit(dir, changedId, allowedSignersPath)
	assert.ErrorContains(t, err, "not signed by an allowed SSH signer")

	// No signature at all.
	unsigned := bytes.Join([][]byte{commit[:bytes.Index(commit, []byte("gpgsig "))], commit[bytes.Index(commit, []byte("\n\n")):][1:]}, nil)
	unsignedId := gitIn(t, dir, unsigned, "hash-object", "-t", "commit", "-w", "--stdin")
	_, err = commitSignedBySSHWithGit(dir, unsignedId, allowedSignersPath)
	assert.ErrorContains(t, err, "not signed by an allowed SSH signer")

	// A signers file that is not there, and a commit that is not there.
	_, err = commitSignedBySSHWithGit(dir, commitId, filepath.Join(dir, "none"))
	assert.NotNil(t, err)
	_, err = commitSignedBySSHWithGit(dir, strings.Repeat("0", 40), allowedSignersPath)
	assert.NotNil(t, err)

	// The signer allowed for another namespace only.
	signers, err := os.ReadFile(allowedSignersPath)
	assert.Nil(t, err)
	fileOnly := filepath.Join(t.TempDir(), "signers")
	assert.Nil(t, os.WriteFile(fileOnly, bytes.Replace(signers, []byte(`namespaces="git"`), []byte(`namespaces="file"`), 1), 0644))
	_, err = commitSignedBySSHWithGit(dir, commitId, fileOnly)
	assert.ErrorContains(t, err, "not signed by an allowed SSH signer")
}

// The whole path: a repository that follows a remote whose main is signed by a WebAuthn
// assertion selects that commit as signed, and names the signer.
func TestUpdateWebAuthnSigning(t *testing.T) {
	remoteDir, commitId, allowedSignersPath := webauthnRepository(t)
	gitConfig := types.GitConfig{
		Path: t.TempDir(),
		Remotes: []types.Remote{
			{
				Name: "origin",
				URL:  remoteDir,
				Branches: types.Branches{
					Main: types.Branch{Name: "main"},
				},
				Timeout: 30,
			},
		},
		SshAllowedSignersPath: allowedSignersPath,
	}
	r, err := New(gitConfig, "", prometheus.New())
	assert.Nil(t, err)
	r.Fetch([]string{"origin"})
	assert.Nil(t, r.Update())
	assert.Equal(t, commitId, r.RepositoryStatus.SelectedCommitId)
	assert.True(t, r.RepositoryStatus.SelectedCommitSigned.GetValue())
	assert.Equal(t, "approver@example.com", r.RepositoryStatus.SelectedCommitSignedBy)
	assert.Equal(t, "", r.RepositoryStatus.ErrorMsg)

	// With a signers file that does not hold the key, the commit is selected as unsigned.
	_, otherSigners, _ := initSSHSignedRemoteRepository(t)
	gitConfig.Path = t.TempDir()
	gitConfig.SshAllowedSignersPath = otherSigners
	r, err = New(gitConfig, "", prometheus.New())
	assert.Nil(t, err)
	r.Fetch([]string{"origin"})
	assert.Nil(t, r.Update())
	assert.False(t, r.RepositoryStatus.SelectedCommitSigned.GetValue())
	assert.Equal(t, "", r.RepositoryStatus.SelectedCommitSignedBy)
	assert.NotEqual(t, "", r.RepositoryStatus.ErrorMsg)
}

// fixedSigner is an Ed25519 key from a fixed seed: the same key, and so the same
// signatures, on every run.
func fixedSigner(t *testing.T, seed byte) ssh.Signer {
	t.Helper()
	signer, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize)))
	assert.Nil(t, err)
	return signer
}

// skSigner signs as a security key does (PROTOCOL.u2f): over the application, the
// authenticator's flags, a counter and the message, with a fixed P-256 key.
type skSigner struct {
	key   *ecdsa.PrivateKey
	flags byte
}

func newSKSigner(t *testing.T, flags byte) *skSigner {
	t.Helper()
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), bytes.Repeat([]byte{7}, 32))
	assert.Nil(t, err)
	return &skSigner{key: key, flags: flags}
}

func (s *skSigner) PublicKey() ssh.PublicKey {
	point, err := s.key.PublicKey.Bytes()
	if err != nil {
		panic(err)
	}
	key, err := ssh.ParsePublicKey(ssh.Marshal(struct {
		Name, Curve string
		Point       []byte
		Application string
	}{"sk-ecdsa-sha2-nistp256@openssh.com", "nistp256", point, "ssh:"}))
	if err != nil {
		panic(err)
	}
	return key
}

func (s *skSigner) Sign(_ io.Reader, data []byte) (*ssh.Signature, error) {
	application := sha256.Sum256([]byte("ssh:"))
	message := sha256.Sum256(data)
	rest := []byte{s.flags, 0, 0, 0, 1} // flags, counter
	digest := sha256.Sum256(slices.Concat(application[:], rest, message[:]))
	der, err := s.key.Sign(nil, digest[:], crypto.SHA256) // nil: RFC 6979, deterministic
	if err != nil {
		return nil, err
	}
	var rs struct{ R, S *big.Int }
	if _, err := asn1.Unmarshal(der, &rs); err != nil {
		return nil, err
	}
	return &ssh.Signature{Format: "sk-ecdsa-sha2-nistp256@openssh.com", Blob: ssh.Marshal(rs), Rest: rest}, nil
}

// signedRepository is a repository whose main is one commit, of the given time, signed by
// signer.
func signedRepository(t *testing.T, signer ssh.Signer, when time.Time) (dir, commitId string) {
	t.Helper()
	dir = t.TempDir()
	repository, err := git.PlainInit(dir, false)
	assert.Nil(t, err)
	worktree, err := repository.Worktree()
	assert.Nil(t, err)
	assert.Nil(t, os.WriteFile(filepath.Join(dir, "file"), []byte("file"), 0644))
	_, err = worktree.Add("file")
	assert.Nil(t, err)
	hash, err := worktree.Commit("file", &git.CommitOptions{
		Author: &object.Signature{Name: "Signer", Email: "signer@example.com", When: when},
	})
	assert.Nil(t, err)
	commit, err := repository.CommitObject(hash)
	assert.Nil(t, err)
	signed := signCommitWithSSH(t, repository, commit, signer)
	assert.Nil(t, repository.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName("main"), signed)))
	assert.Nil(t, repository.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, plumbing.NewBranchReferenceName("main"))))
	return dir, signed.String()
}

// following is a comin repository that follows remoteDir's main, verified against the
// signers file at allowedSignersPath, and fetched once.
func following(t *testing.T, remoteDir, allowedSignersPath string) *repository {
	t.Helper()
	r, err := New(types.GitConfig{
		Path: t.TempDir(),
		Remotes: []types.Remote{{
			Name:     "origin",
			URL:      remoteDir,
			Branches: types.Branches{Main: types.Branch{Name: "main"}},
			Timeout:  30,
		}},
		SshAllowedSignersPath: allowedSignersPath,
	}, "", prometheus.New())
	assert.Nil(t, err)
	r.Fetch([]string{"origin"})
	return r
}

// signedBy updates r and returns who it found signed the selected commit, "" for nobody.
func signedBy(t *testing.T, r *repository) string {
	t.Helper()
	assert.Nil(t, r.Update())
	assert.True(t, r.RepositoryStatus.SelectedCommitShouldBeSigned.GetValue())
	if !r.RepositoryStatus.SelectedCommitSigned.GetValue() {
		assert.NotEqual(t, "", r.RepositoryStatus.ErrorMsg)
		return ""
	}
	return r.RepositoryStatus.SelectedCommitSignedBy
}

func signersLine(principal, options string, signer ssh.Signer) string {
	return principal + " " + options + " " + string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
}

// A key removed from the signers file stops verifying in the running comin, at its next
// check, while the keys that stay go on verifying. An empty file or none verifies nothing,
// and signing stays required.
func TestTheSignersFileIsReadOnEveryCheck(t *testing.T) {
	a, b := fixedSigner(t, 1), fixedSigner(t, 2)
	aDir, _ := signedRepository(t, a, time.Unix(0, 0))
	bDir, _ := signedRepository(t, b, time.Unix(0, 0))
	signers := filepath.Join(t.TempDir(), "allowed_signers")
	write := func(lines ...string) {
		assert.Nil(t, os.WriteFile(signers, []byte(strings.Join(lines, "")), 0644))
	}
	write(signersLine("a@example.com", `namespaces="git"`, a), signersLine("b@example.com", `namespaces="git"`, b))
	ra, rb := following(t, aDir, signers), following(t, bDir, signers)

	assert.Equal(t, "a@example.com", signedBy(t, ra))
	assert.Equal(t, "b@example.com", signedBy(t, rb))

	write(signersLine("b@example.com", `namespaces="git"`, b)) // what a deploy without A writes
	assert.Equal(t, "", signedBy(t, ra))
	assert.Equal(t, "b@example.com", signedBy(t, rb))

	write()
	assert.Equal(t, "", signedBy(t, rb))
	assert.Nil(t, os.Remove(signers))
	assert.Equal(t, "", signedBy(t, rb))
}

// The signers file is OpenSSH's to judge: comin starts on any content, OpenSSH skips a
// line it cannot read and enforces every option it knows. git hands OpenSSH the commit's
// time, here 1990, to judge valid-after and valid-before by (not 1970: a zero time it
// leaves out, and OpenSSH takes the clock).
func TestTheSignersFileIsOpenSSHs(t *testing.T) {
	a := fixedSigner(t, 1)
	dir, _ := signedRepository(t, a, time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC))
	signers := filepath.Join(t.TempDir(), "allowed_signers")
	for _, tt := range []struct {
		name, content, signedBy string
	}{
		{"a line it cannot read, then a good one", "not a signers line\n" + signersLine("a@example.com", `namespaces="git"`, a), "a@example.com"},
		{"valid before 2000", signersLine("a@example.com", `namespaces="git",valid-before="20000101"`, a), "a@example.com"},
		{"valid from 2000 only", signersLine("a@example.com", `namespaces="git",valid-after="20000101"`, a), ""},
		{"an option OpenSSH does not know", signersLine("a@example.com", `no-touch-required`, a), ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Nil(t, os.WriteFile(signers, []byte(tt.content), 0644))
			assert.Equal(t, tt.signedBy, signedBy(t, following(t, dir, signers)))
		})
	}
}

// A security key's signature deploys only with the touch flag set. OpenSSH accepts one
// without it, which is why comin looks.
func TestASecurityKeySignatureNeedsATouch(t *testing.T) {
	signers := filepath.Join(t.TempDir(), "allowed_signers")
	touched, untouched := newSKSigner(t, skUserPresent), newSKSigner(t, 0)
	assert.Nil(t, os.WriteFile(signers, []byte(signersLine("stick@example.com", `namespaces="git"`, touched)), 0644))

	dir, _ := signedRepository(t, touched, time.Unix(0, 0))
	assert.Equal(t, "stick@example.com", signedBy(t, following(t, dir, signers)))

	dir, commitId := signedRepository(t, untouched, time.Unix(0, 0))
	signer, err := commitSignedBySSHWithGit(dir, commitId, signers)
	assert.Nil(t, err)
	assert.Equal(t, "stick@example.com", signer)
	r := following(t, dir, signers)
	assert.Equal(t, "", signedBy(t, r))
	assert.Contains(t, r.RepositoryStatus.ErrorMsg, "without a touch")
}
