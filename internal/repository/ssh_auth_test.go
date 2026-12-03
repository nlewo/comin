package repository

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"github.com/nlewo/comin/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	cryptossh "golang.org/x/crypto/ssh"
)

func TestSSHAuthNegotiatesKnownHostKeyAlgorithms(t *testing.T) {
	dir := t.TempDir()

	_, deployKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	deployKeyPem, err := cryptossh.MarshalPrivateKey(deployKey, "")
	require.NoError(t, err)
	deployKeyPath := filepath.Join(dir, "deploy_key")
	require.NoError(t, os.WriteFile(deployKeyPath, pem.EncodeToMemory(deployKeyPem), 0o600))

	hostPublicKey, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	hostKey, err := cryptossh.NewPublicKey(hostPublicKey)
	require.NoError(t, err)
	authorizedHostKey := string(cryptossh.MarshalAuthorizedKey(hostKey))
	knownHostsPath := filepath.Join(dir, "known_hosts")
	knownHosts := "github.com " + authorizedHostKey + "[git.example.com]:2222 " + authorizedHostKey
	require.NoError(t, os.WriteFile(knownHostsPath, []byte(knownHosts), 0o600))

	for _, url := range []string{
		"git@github.com:nlewo/comin.git",
		"ssh://git@git.example.com:2222/nlewo/comin.git",
	} {
		t.Run(url, func(t *testing.T) {
			auth, err := sshAuth(types.Remote{
				URL: url,
				Auth: types.Auth{
					Username:          "git",
					SshDeployKeyPath:  deployKeyPath,
					SshKnownHostsPath: knownHostsPath,
				},
			})
			require.NoError(t, err)

			config, err := auth.ClientConfig()
			require.NoError(t, err)
			assert.Equal(t, []string{cryptossh.KeyAlgoED25519}, config.HostKeyAlgorithms)
		})
	}
}
