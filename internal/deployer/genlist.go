package deployer

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/sirupsen/logrus"
)

// GenlistEntry represents a generation entry in the genlist
type GenlistEntry struct {
	// Version is the generation index
	Version int `json:"version"`
	// BuildTime is the generation build time as a Unix timestamp
	BuildTime int `json:"build_time"`
	// OutPath is the generation Nix outpath
	OutPath string `json:"outpath"`
	// Label is an arbitrary label added to the boot entry
	Label string `json:"label"`
}

// GenlistFromDeploymentHistory converts a list of deployments to a list of GenlistEntry
func GenlistFromDeploymentHistory(deployments []*protobuf.Deployment, path string) error {
	entries := make([]GenlistEntry, 0, len(deployments))
	// The history is reversed because a genlist.json file is ordered from oldest to newest generations
	version := 1
	for i := len(deployments) - 1; i >= 0; i-- {
		d := deployments[i]
		if d.Operation != "switch" && d.Operation != "boot" || d.Gc {
			continue
		}
		commitLabel := ""
		if d.Generation.Source.GetGit() != nil {
			commitLabel = fmt.Sprintf(" ,commit:%s", d.Generation.Source.GetGit().SelectedCommitId[:8])
		}
		genlistEntry := GenlistEntry{
			Version:   version,
			OutPath:   d.Generation.OutPath,
			BuildTime: int(d.CreatedAt.AsTime().Unix()),
			Label:     fmt.Sprintf("dpl:%s%s", d.Uuid[:8], commitLabel),
		}
		entries = append(entries, genlistEntry)
		version = version + 1
	}
	return writeGenlistJSON(path, entries)
}

// writeGenlistJSON writes a genlist.json file where each line contains a GenlistEntry as JSON
func writeGenlistJSON(path string, entries []GenlistEntry) error {
	logrus.Infof("Writing genlist to %s", path)
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	for _, entry := range entries {
		if err := encoder.Encode(entry); err != nil {
			return err
		}
	}

	return nil
}
