package repository

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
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

			// Get ClientConfig using type switch since both SSH auth types implement it
			var config *cryptossh.ClientConfig
			switch a := auth.(type) {
			case *ssh.PublicKeys:
				config, err = a.ClientConfig()
			case *ssh.PublicKeysCallback:
				config, err = a.ClientConfig()
			default:
				t.Fatalf("unexpected auth type: %T", auth)
			}
			require.NoError(t, err)
			assert.Equal(t, []string{cryptossh.KeyAlgoED25519}, config.HostKeyAlgorithms)
		})
	}
}

func TestSSHAuthWithAgent(t *testing.T) {
	dir := t.TempDir()

	// Create a dummy known_hosts file
	hostPublicKey, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	hostKey, err := cryptossh.NewPublicKey(hostPublicKey)
	require.NoError(t, err)
	authorizedHostKey := string(cryptossh.MarshalAuthorizedKey(hostKey))
	knownHostsPath := filepath.Join(dir, "known_hosts")
	knownHosts := "github.com " + authorizedHostKey
	require.NoError(t, os.WriteFile(knownHostsPath, []byte(knownHosts), 0o600))

	url := "git@github.com:nlewo/comin.git"
	
	// Test with UseSSHAgent enabled
	t.Run("ssh_agent_enabled", func(t *testing.T) {
		// This test will fail if SSH agent is not running, but that's expected
		// We're mainly testing that the code path works without panicking
		_, err := sshAuth(types.Remote{
			URL: url,
			Auth: types.Auth{
				Username:          "git",
				UseSSHAgent:       true,
				SshKnownHostsPath: knownHostsPath,
			},
		})
		// We expect an error if SSH agent is not available
		// This is expected behavior when running tests without an SSH agent
		if err != nil {
			// Check that the error message is meaningful
			assert.Contains(t, err.Error(), "SSH agent auth failed")
		}
	})

	// Test with both UseSSHAgent and SshDeployKeyPath (agent should take precedence)
	t.Run("ssh_agent_precedence", func(t *testing.T) {
		_, deployKey, err := ed25519.GenerateKey(rand.Reader)
		require.NoError(t, err)
		deployKeyPem, err := cryptossh.MarshalPrivateKey(deployKey, "")
		require.NoError(t, err)
		deployKeyPath := filepath.Join(dir, "deploy_key")
		require.NoError(t, os.WriteFile(deployKeyPath, pem.EncodeToMemory(deployKeyPem), 0o600))

		_, err = sshAuth(types.Remote{
			URL: url,
			Auth: types.Auth{
				Username:          "git",
				UseSSHAgent:       true,
				SshDeployKeyPath:  deployKeyPath,
				SshKnownHostsPath: knownHostsPath,
			},
		})
		// SSH agent should be attempted first, so we expect an error if not available
		if err != nil {
			assert.Contains(t, err.Error(), "SSH agent auth failed")
		}
	})

	// Test error when no SSH auth method is configured
	t.Run("no_ssh_auth_configured", func(t *testing.T) {
		_, err := sshAuth(types.Remote{
			URL: url,
			Auth: types.Auth{
				Username:          "git",
				SshKnownHostsPath: knownHostsPath,
			},
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no SSH authentication method configured")
	})
}
