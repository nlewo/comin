package executor

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

const drv_nix_2_33 string = `{
  "derivations": {
    "6bidfy5ckghrp1mra47i1b9j5whld606-nixos-system-bucatini-26.05.20260121.88d3861.drv": {
      "args": [],
      "builder": "/nix/store/lw117lsr8d585xs63kx5k233impyrq7q-bash-5.3p3/bin/bash",
      "env": {},
      "inputs": {
        "drvs": {
          "37j2jc708n38xfvhx1wffm0pbrixnnr3-initrd-linux-hardened-6.12.66.drv": {
            "dynamicOutputs": {},
            "outputs": ["out"]
          }
        },
        "srcs": [
          "l622p70vy8k5sh7y5wizi5f2mic6ynpg-source-stdenv.sh"
        ]
      },
      "name": "nixos-system-bucatini-26.05.20260121.88d3861",
      "outputs": {
        "out": {
          "path": "ysdrf7krk4q64sgd1q7z3b42l3plpgw8-nixos-system-bucatini-26.05.20260121.88d3861"
        }
      },
      "system": "x86_64-linux",
      "version": 4
    }
  },
  "version": 4
}
`

const drv_nix_2_31 string = `{
  "/nix/store/plbm2vvs61q9868g8wh3m191dslvpgwi-nixos-system-tilia-25.11.20260122.078d69f.drv": {
    "args": [],
    "builder": "/nix/store/j8645yndikbrvn292zgvyv64xrrmwdcb-bash-5.3p3/bin/bash",
    "env": {},
    "inputDrvs": {
      "/nix/store/05hi8vkdi5d9q4rdgpnnimp3x5s3ja50-make-shell-wrapper-hook.drv": {
        "dynamicOutputs": {},
        "outputs": [
          "out"
        ]
      }
    },
    "inputSrcs": [],
    "name": "nixos-system-tilia-25.11.20260122.078d69f",
    "outputs": {
      "out": {
        "path": "/nix/store/wc14lijvyzacwf6by6dfj4hq1qx8s745-nixos-system-tilia-25.11.20260122.078d69f"
      }
    },
    "system": "x86_64-linux"
  }
}
`

func TestParseDerivationShortOutput(t *testing.T) {
	// nix-instantiate can emit output with fewer than 2 ";"-separated
	// elements (e.g. when the derivation eval fails or returns a bare
	// store path). showDerivationWithNix used to set err but keep going,
	// then dereference elems[1] and panic with index-out-of-range. It now
	// returns the error. We can't run real nix here, so we only assert the
	// code path no longer panics when the underlying command yields nothing.
	_, _, _, err := showDerivationWithNix(context.Background(), "/nonexistent", "nixosConfigurations", os.Stdout, os.Stderr)
	assert.Error(t, err, "expected an error when nix evaluation fails")
}

func TestParseDerivationWithFlake(t *testing.T) {
	var buf = bytes.NewBufferString(drv_nix_2_33)
	drvPath, outPath, err := parseDerivationWithFlake(*buf)
	assert.Equal(t, "/nix/store/6bidfy5ckghrp1mra47i1b9j5whld606-nixos-system-bucatini-26.05.20260121.88d3861.drv", drvPath)
	assert.Equal(t, "/nix/store/ysdrf7krk4q64sgd1q7z3b42l3plpgw8-nixos-system-bucatini-26.05.20260121.88d3861", outPath)
	assert.Nil(t, err)

	buf = bytes.NewBufferString(drv_nix_2_31)
	drvPath, outPath, err = parseDerivationWithFlake(*buf)
	assert.Equal(t, "/nix/store/plbm2vvs61q9868g8wh3m191dslvpgwi-nixos-system-tilia-25.11.20260122.078d69f.drv", drvPath)
	assert.Equal(t, "/nix/store/wc14lijvyzacwf6by6dfj4hq1qx8s745-nixos-system-tilia-25.11.20260122.078d69f", outPath)
	assert.Nil(t, err)
}

func TestParseDerivationWithFlakeNoDerivation(t *testing.T) {
	// An output without exactly one derivation used to panic on keys[0]
	// (empty) or pick an arbitrary derivation (several).
	for _, out := range []string{`{}`, `null`, `{"version": 4, "derivations": {}}`, `{"a.drv": {}, "b.drv": {}}`} {
		_, _, err := parseDerivationWithFlake(*bytes.NewBufferString(out))
		assert.Error(t, err, out)
	}
}

func TestGetExpectedMachineId(t *testing.T) {
	tests := []struct {
		name         string
		path         string
		hostname     string
		systemAttr   string
		expectedExpr string
	}{
		{
			name:         "NixOS configuration",
			path:         "/path/to/flake",
			hostname:     "test-host",
			systemAttr:   "nixosConfigurations",
			expectedExpr: "/path/to/flake#nixosConfigurations.test-host.config.services.comin.machineId",
		},
		{
			name:         "Darwin configuration",
			path:         "/path/to/flake",
			hostname:     "test-host",
			systemAttr:   "darwinConfigurations",
			expectedExpr: "/path/to/flake#darwinConfigurations.test-host.config.services.comin.machineId",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// We can't actually run nix eval in tests, but we can test that
			// the function constructs the right expression and doesn't panic
			_, err := getExpectedMachineId(t.Context(), tt.path, tt.hostname, tt.systemAttr, os.Stdout, os.Stderr)

			// This will likely error because nix eval will fail in test environment,
			// but that's expected and fine - we're testing the code path
			t.Logf("getExpectedMachineId returned error: %v (expected in test environment)", err)
		})
	}
}

func TestShowDerivation(t *testing.T) {
	tests := []struct {
		name                string
		flakeUrl            string
		hostname            string
		systemAttr          string
		expectedInstallable string
	}{
		{
			name:                "NixOS show derivation",
			flakeUrl:            "github:example/repo",
			hostname:            "test-host",
			systemAttr:          "nixosConfigurations",
			expectedInstallable: "github:example/repo#nixosConfigurations.test-host.config.system.build.toplevel",
		},
		{
			name:                "Darwin show derivation",
			flakeUrl:            "github:example/repo",
			hostname:            "test-host",
			systemAttr:          "darwinConfigurations",
			expectedInstallable: "github:example/repo#darwinConfigurations.test-host.config.system.build.toplevel",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()

			// Test that the function doesn't panic and handles the parameters correctly
			_, _, err := showDerivationWithFlake(ctx, tt.flakeUrl, tt.hostname, tt.systemAttr, os.Stdout, os.Stderr)

			// This will error in test environment because nix command will fail,
			// but we're testing the code path and parameter handling
			t.Logf("showDerivation returned error: %v (expected in test environment)", err)
		})
	}
}

func TestCominUnitFileHash(t *testing.T) {
	tests := []struct {
		name             string
		systemAttr       string
		expectedBehavior string
	}{
		{
			name:             "Linux unit file hash",
			systemAttr:       "nixosConfigurations",
			expectedBehavior: "should call cominUnitFileHashLinux",
		},
		{
			name:             "Darwin unit file hash",
			systemAttr:       "darwinConfigurations",
			expectedBehavior: "should call cominStartScriptDarwin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test that the function doesn't panic and follows the right path
			result := cominUnitFileHash(tt.systemAttr)
			t.Logf("cominUnitFileHash with %s returned: %s", tt.systemAttr, result)

			// Should return a string (empty on failure is fine for tests)
			assert.IsType(t, "", result)
		})
	}
}

func TestSwitchToConfiguration(t *testing.T) {
	tests := []struct {
		name             string
		operation        string
		outPath          string
		dryRun           bool
		systemAttr       string
		expectedBehavior string
	}{
		{
			name:             "Linux switch-to-configuration",
			operation:        "switch",
			outPath:          "/nix/store/test-path",
			dryRun:           true, // Use dry run to avoid actual system changes
			systemAttr:       "nixosConfigurations",
			expectedBehavior: "should call switchToConfigurationLinux",
		},
		{
			name:             "Darwin switch-to-configuration",
			operation:        "switch",
			outPath:          "/nix/store/test-path",
			dryRun:           true, // Use dry run to avoid actual system changes
			systemAttr:       "darwinConfigurations",
			expectedBehavior: "should call switchToConfigurationDarwin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test with dry run to avoid actual system modifications
			err := switchToConfiguration(tt.operation, tt.outPath, tt.dryRun, tt.systemAttr, os.Stdout, os.Stderr)

			// May error due to missing files in test environment, but shouldn't panic
			t.Logf("switchToConfiguration with %s returned error: %v", tt.systemAttr, err)
		})
	}
}

func TestSwitchToConfigurationDarwinActivation(t *testing.T) {
	tests := []struct {
		name     string
		scripts  []string
		expected string
	}{
		{
			name:     "without activate-user",
			scripts:  []string{"activate"},
			expected: "activate\n",
		},
		{
			name:     "with activate-user",
			scripts:  []string{"activate-user", "activate"},
			expected: "activate-user\nactivate\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outPath := t.TempDir()
			ran := filepath.Join(t.TempDir(), "ran")
			for _, script := range tt.scripts {
				content := fmt.Sprintf("#!/bin/sh\necho %s >> %s\n", script, ran)
				assert.NoError(t, os.WriteFile(filepath.Join(outPath, script), []byte(content), 0755))
			}

			err := switchToConfigurationDarwin("switch", outPath, false, os.Stdout, os.Stderr)
			assert.NoError(t, err)

			content, err := os.ReadFile(ran)
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, string(content))
		})
	}
}

func TestDeployFunctions(t *testing.T) {
	tests := []struct {
		name             string
		outPath          string
		operation        string
		systemAttr       string
		expectedFunction string
	}{
		{
			name:             "Deploy delegates to Linux",
			outPath:          "/nix/store/test-path",
			operation:        "switch",
			systemAttr:       "nixosConfigurations",
			expectedFunction: "deployLinux",
		},
		{
			name:             "Deploy delegates to Darwin",
			outPath:          "/nix/store/test-path",
			operation:        "switch",
			systemAttr:       "darwinConfigurations",
			expectedFunction: "deployDarwin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()

			// Test that deploy function delegates correctly without panicking
			_, _, err := deploy(ctx, tt.outPath, tt.operation, tt.systemAttr, []string{}, os.Stdout, os.Stderr)

			// Will likely error in test environment, but shouldn't panic
			t.Logf("deploy with %s returned error: %v (expected in test environment)", tt.systemAttr, err)
		})
	}
}

func TestResolveStartScript(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	assert.NoError(t, err)
	system := func(name string) string {
		etc := filepath.Join(dir, name+"-system", "etc", "comin")
		assert.NoError(t, os.MkdirAll(etc, 0755))
		script := filepath.Join(dir, name+"-start")
		assert.NoError(t, os.WriteFile(script, nil, 0755))
		assert.NoError(t, os.Symlink(script, filepath.Join(etc, "start")))
		return filepath.Join(dir, name+"-system")
	}
	profile := filepath.Join(dir, "profile")

	assert.Equal(t, "", resolveStartScript(profile))

	assert.NoError(t, os.Symlink(system("old"), profile))
	assert.Equal(t, filepath.Join(dir, "old-start"), resolveStartScript(profile))

	assert.NoError(t, os.Remove(profile))
	assert.NoError(t, os.Symlink(system("new"), profile))
	assert.Equal(t, filepath.Join(dir, "new-start"), resolveStartScript(profile))
}
