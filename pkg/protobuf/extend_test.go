package protobuf

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestShortSource(t *testing.T) {
	short := func(source *Source) string {
		g := &Generation{Uuid: "uuid", Source: source}
		event := &Event{Type: &Event_EvalStartedType{EvalStartedType: &Event_EvalStarted{Generation: g}}}
		return event.Short()
	}
	assert.Contains(t, short(&Source{Source: &Source_Git{Git: &Git{
		SelectedRemoteName: "origin", SelectedBranchName: "main", SelectedCommitId: "abc",
	}}}), "ref-id=origin/main/abc")
	assert.Contains(t, short(&Source{Source: &Source_Niks3{Niks3: &Niks3{
		RemoteName: "prod", StorePath: "/nix/store/abc-system",
	}}}), "ref-id=prod/nix/store/abc-system")
}
