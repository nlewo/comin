package manager

import (
	"testing"
	"time"

	"github.com/nlewo/comin/internal/broker"
	"github.com/nlewo/comin/internal/builder"
	"github.com/nlewo/comin/internal/fetcher"
	"github.com/nlewo/comin/internal/prometheus"
	"github.com/nlewo/comin/internal/scheduler"
	"github.com/nlewo/comin/internal/store"
	"github.com/nlewo/comin/internal/types"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestGetOperation(t *testing.T) {
	m := &Manager{configurationOperations: ConfigurationOperations{
		"origin": {"main": "switch", "testing": "test"},
		"prod":   {"": "boot"},
	}}
	niks3 := &protobuf.Generation{Source: &protobuf.Source{Source: &protobuf.Source_Niks3{Niks3: &protobuf.Niks3{RemoteName: "prod"}}}}
	git := &protobuf.Generation{Source: &protobuf.Source{Source: &protobuf.Source_Git{Git: &protobuf.Git{SelectedRemoteName: "origin", SelectedBranchName: "main"}}}}

	assert.Equal(t, "boot", m.getOperation(niks3))
	assert.Equal(t, "switch", m.getOperation(git))
	// Unknown sources fall back to the non-persistent operation.
	assert.Equal(t, "test", m.getOperation(&protobuf.Generation{}))
}

// The broker drops events when a subscriber is too slow. The manager
// must then evaluate the pin on the next event.
func TestNiks3LostFetchedEvent(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	require.NoError(t, err)
	eMock := NewExecutorMock("")
	b := builder.New(s, eMock, bk, "repoPath", "", "", "my-machine", false, 2*time.Second, 2*time.Second, 0, 30*time.Second, "")
	bc := NewConfirmer(bk, Without, 0, "")
	bc.Start()
	dc := NewConfirmer(bk, Without, 0, "")
	dc.Start()
	f := fetcher.NewNiks3Fetcher(types.Niks3Fetcher{}, bk)
	m := New(s, prometheus.New(), scheduler.New(), f, b, mkDeployerMock(t), "", "", eMock, bc, dc, bk, emptyConfigurationOperations)
	m.FetchAndBuild(t.Context())

	publish := func(storePath string) {
		bk.Publish(&protobuf.Event{Type: &protobuf.Event_Fetched_{Fetched: &protobuf.Event_Fetched{
			Type: &protobuf.Event_Fetched_Niks3Status{Niks3Status: &protobuf.Niks3Status{
				Remotes: []*protobuf.Niks3Remote{{
					Name:    "main",
					Pininfo: &protobuf.PinInfo{Name: "main", StorePath: storePath, UpdatedAt: timestamppb.Now()},
				}},
			}},
		}}})
	}
	evaluated := func() string {
		return b.State().GetGeneration().GetSource().GetNiks3().GetStorePath()
	}

	publish("/nix/store/a")
	require.Eventually(t, func() bool { return evaluated() == "/nix/store/a" }, 5*time.Second, 10*time.Millisecond)
	uuid := b.State().GenerationUuid

	// The same pin doesn't create a new generation
	publish("/nix/store/a")
	require.Never(t, func() bool { return b.State().GenerationUuid != uuid }, 300*time.Millisecond, 10*time.Millisecond)

	// Ends the evaluation of the first pin
	eMock.evalOk <- false
	require.Eventually(t, func() bool { return !b.State().IsEvaluating.GetValue() }, 5*time.Second, 10*time.Millisecond)
	publish("/nix/store/b")
	require.Eventually(t, func() bool { return evaluated() == "/nix/store/b" }, 5*time.Second, 10*time.Millisecond)
}
