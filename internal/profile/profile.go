package profile

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"slices"

	"github.com/nlewo/comin/internal/utils"
	"github.com/sirupsen/logrus"
)

const (
	systemProfiles  = "/nix/var/nix/profiles/system-profiles"
	profileName     = "comin"
	cominProfileDir = systemProfiles + "/" + profileName

	darwinSystemProfile = "/nix/var/nix/profiles/system"
)

func RemoveProfiles(bootEntryOutPaths []string) {
	removeProfiles(systemProfiles, profileName, bootEntryOutPaths)
}

// removeProfiles removes profiles that are no longer tracked by
// deployments, excepting the current default entry and the booted profile path.
// bootEntryProfilePaths is the list of profile path stored in the comin deployment history.
func removeProfiles(systemProfileDir string, profileName string, bootEntryProfilePaths []string) {
	// This is to ensure the booted storepath is preserved in the
	// bootloader entries in order to be able to always boot a
	// working system. In its deployment history, comin always
	// preserves the current and booted systems. However, if the
	// comin state directory is lost (manual deletion, status.json
	// incompatibility, ...), the history is then empty. In this
	// case, comin would remove the currently booted system from
	// the bootloader menu. To avoid such situation, we preserve
	// the booted profile, even if it is not part of the comin
	// deployment history.
	booted, _ := utils.GetBootedAndCurrentStorepaths()

	profilePaths, err := os.ReadDir(systemProfileDir)
	if err != nil {
		logrus.Errorf("profile: can not read the profile directory %s: %s", systemProfileDir, err)
		return
	}
	defaultProfile := path.Join(systemProfileDir, profileName)
	defaultTarget, err := os.Readlink(defaultProfile)
	if err != nil {
		logrus.Errorf("profile: can not read the default profile %s: %s", defaultProfile, err)
		return
	}
	// nix-env points the profile at its current generation with a
	// relative link ("comin-12-link"), while entries are compared by
	// their full path below, so resolve it against the profile dir.
	if !path.IsAbs(defaultTarget) {
		defaultTarget = path.Join(systemProfileDir, defaultTarget)
	}
	bootEntryProfilePaths = append(bootEntryProfilePaths, defaultTarget)
	for _, entry := range profilePaths {
		// we don't want to remove the default profile entry
		if entry.Name() == profileName {
			continue
		}
		p := path.Join(systemProfileDir, entry.Name())
		storepath, err := os.Readlink(p)
		if err != nil {
			logrus.Errorf("profile: can not read the link %s: %s", p, err)
			continue
		}
		// we preserve the booted profile
		if storepath == booted {
			logrus.Infof("profile: preserving the booted profile %s", p)
			continue
		}
		if !slices.Contains(bootEntryProfilePaths, p) {
			if err := os.Remove(p); err != nil {
				logrus.Errorf("profile: can not remove profile path %s: %s", p, err)
			} else {
				logrus.Infof("profile: profile path %s removed", p)
			}
		}
	}
}

// setSystemProfile creates a link into the directory
// /nix/var/nix/profiles/system-profiles/comin to the built system
// store path. This is used by the switch-to-configuration script to
// install all entries into the bootloader.
// Note also comin uses these links as gcroots
// See https://github.com/nixos/nixpkgs/blob/df98ab81f908bed57c443a58ec5230f7f7de9bd3/pkgs/os-specific/linux/nixos-rebuild/nixos-rebuild.sh#L711
// and https://github.com/nixos/nixpkgs/blob/df98ab81f908bed57c443a58ec5230f7f7de9bd3/nixos/modules/system/boot/loader/systemd-boot/systemd-boot-builder.py#L247
func SetSystemProfile(operation string, outPath string, dryRun bool) (profilePath string, err error) {
	if operation == "switch" || operation == "boot" {
		err := os.MkdirAll(systemProfiles, 0755)
		if err != nil && !os.IsExist(err) {
			return profilePath, fmt.Errorf("nix: failed to create the profile directory: %s", systemProfiles)
		}
		cmdStr := fmt.Sprintf("nix-env --profile %s --set %s", cominProfileDir, outPath)
		logrus.Infof("nix: running '%s'", cmdStr)
		cmd := exec.Command("nix-env", "--profile", cominProfileDir, "--set", outPath)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if dryRun {
			logrus.Infof("nix: dry-run enabled: '%s' has not been executed", cmdStr)
		} else {
			err := cmd.Run()
			if err != nil {
				return profilePath, fmt.Errorf("nix: command '%s' fails with %s", cmdStr, err)
			}
			logrus.Infof("nix: command '%s' succeeded", cmdStr)
			dst, err := os.Readlink(cominProfileDir)
			if err != nil {
				return profilePath, fmt.Errorf("nix: failed to os.Readlink(%s)", cominProfileDir)
			}
			profilePath = path.Join(systemProfiles, dst)
			logrus.Infof("nix: the profile %s has been created", profilePath)
		}
	}
	return
}

// SetDarwinSystemProfile points the nix-darwin system profile, which is activated at boot, at outPath.
func SetDarwinSystemProfile(outPath string) error {
	cmdStr := fmt.Sprintf("nix-env --profile %s --set %s", darwinSystemProfile, outPath)
	logrus.Infof("nix: running '%s'", cmdStr)
	cmd := exec.Command("nix-env", "--profile", darwinSystemProfile, "--set", outPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("nix: command '%s' fails with %s", cmdStr, err)
	}
	return nil
}

// RemoveProfilePath removes a profile path.
func RemoveProfilePath(profilePath string) (err error) {
	logrus.Infof("Removing profile path %s", profilePath)
	err = os.Remove(profilePath)
	if err != nil {
		logrus.Errorf("Failed to remove profile path %s: %s", profilePath, err)
	}
	return
}
