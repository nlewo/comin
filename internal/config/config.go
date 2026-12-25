package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/nlewo/comin/internal/types"
	"github.com/sirupsen/logrus"
	"gopkg.in/yaml.v2"
)

func Read(path string) (config types.Configuration, err error) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close() // nolint

	d := yaml.NewDecoder(file)
	if err := d.Decode(&config); err != nil {
		return config, err
	}
	for i, remote := range config.Fetcher.Git.Remotes {
		// On GitLab and GitHub, any non blank username is working
		if remote.Auth.Username == "" {
			config.Fetcher.Git.Remotes[i].Auth.Username = "comin"
		}
		if remote.Timeout == 0 {
			config.Fetcher.Git.Remotes[i].Timeout = 300
		}
		if remote.Branches.Main.Operation == "" {
			config.Fetcher.Git.Remotes[i].Branches.Main.Operation = "switch"
		}
		if remote.Branches.Testing.Operation == "" {
			config.Fetcher.Git.Remotes[i].Branches.Testing.Operation = "test"
		}

	}
	for name, remote := range config.Fetcher.Niks3.Remotes {
		if remote.Operation == "" {
			remote.Operation = "switch"
			config.Fetcher.Niks3.Remotes[name] = remote
		}
	}

	if config.ApiServer.ListenAddress == "" {
		config.ApiServer.ListenAddress = "127.0.0.1"
	}
	if config.ApiServer.Port == 0 {
		config.ApiServer.Port = 4242
	}
	if config.Exporter.ListenAddress == "" {
		config.Exporter.ListenAddress = "0.0.0.0"
	}
	if config.Exporter.Port == 0 {
		config.Exporter.Port = 4243
	}
	if config.StateFilepath == "" {
		config.StateFilepath = filepath.Join(config.StateDir, "state.json")
	}
	if config.Fetcher.Git.RepositorySubdir == "" {
		config.Fetcher.Git.RepositorySubdir = "."
	}
	switch config.Fetcher.Type {
	case "git":
		supportedRepositoryTypes := []string{"flake", "nix"}
		if !slices.Contains(supportedRepositoryTypes, config.Fetcher.Git.RepositoryType) {
			return config, fmt.Errorf("config: fetcher.git.repository_type is '%s' while it should be one of '%s'", config.Fetcher.Git.RepositoryType, supportedRepositoryTypes)
		}
	case "niks3":
		// Pins have no order: nothing tells which remote should be deployed
		if n := len(config.Fetcher.Niks3.Remotes); n != 1 {
			return config, fmt.Errorf("config: %d niks3 remotes are configured while exactly one is required", n)
		}
	case "":
		return config, errors.New("config: fetcher.type is not set. Note the Git options, such as remotes, have to be set in fetcher.git")
	default:
		return config, fmt.Errorf("config: fetcher.type is '%s' while it should be 'git' or 'niks3'", config.Fetcher.Type)
	}
	if config.Grpc.UnixSocketPath == "" {
		config.Grpc.UnixSocketPath = "/run/comin-grpc.sock"
	}
	if config.Grpc.UnixSocketMode == "" {
		config.Grpc.UnixSocketMode = "0770"
	}
	if config.EvalTimeout == 0 {
		config.EvalTimeout = 1800
	}
	if config.BuildTimeout == 0 {
		config.BuildTimeout = 1800
	}
	if config.BuildRetryTimer == 0 {
		config.BuildRetryTimer = 30
	}
	logrus.Debugf("Config is '%#v'", config)
	return
}

func MkGitConfig(config types.Configuration) types.GitConfig {
	return types.GitConfig{
		Path:                  filepath.Join(config.StateDir, "repository"),
		Dir:                   config.Fetcher.Git.RepositorySubdir,
		Remotes:               config.Fetcher.Git.Remotes,
		GpgPublicKeyPaths:     config.Fetcher.Git.GpgPublicKeyPaths,
		SshAllowedSignersPath: config.Fetcher.Git.SshAllowedSignersPath,
		Submodules:            config.Fetcher.Git.Submodules,
		SystemAttr:            config.Fetcher.Git.SystemAttr,
	}
}
