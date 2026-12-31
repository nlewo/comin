package store

import (
	"context"
	"errors"
	"testing"

	"github.com/nlewo/comin/internal/broker"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/stretchr/testify/assert"
)


func TestDeploymentCommitAndLoad(t *testing.T) {
	tmp := t.TempDir()
	filename := tmp + "/state.json"
	bk := broker.New()
	bk.Start()
	s, _ := New(bk, filename, tmp+"/gcroots", 2, 2, 5, 5)
	s.Commit()

	s1, _ := New(bk, filename, tmp+"/gcroots", 2, 2, 5, 5)
	err := s1.Load()
	assert.Nil(t, err)
	assert.Equal(t, 0, len(s.persisted.Deployments))

	s.NewDeployment(&protobuf.Generation{}, "", "", "", "")
	s1, _ = New(bk, filename, tmp+"/gcroots", 2, 2, 5, 5)
	err = s1.Load()
	assert.Nil(t, err)
	assert.Equal(t, 2, len(s.persisted.Deployments))
}

func TestLastDeployment(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, _ := New(bk, "state.json", tmp+"/gcroots", 2, 2, 5, 5)
	ok, _ := s.LastDeployment()
	assert.False(t, ok)
	s.NewDeployment(&protobuf.Generation{Uuid: "1"}, "", "", "", "")
	s.NewDeployment(&protobuf.Generation{Uuid: "2"}, "", "", "", "")
	ok, last := s.LastDeployment()
	assert.True(t, ok)
	assert.Equal(t, "2", last.Generation.Uuid)
}

func TestLastDeploymentSingle(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, _ := New(bk, tmp+"/state.json", tmp+"/gcroots", 2, 2, 5, 5)
	// A store holding a single deployment, e.g. one loaded from a
	// state file where the booted and current deployment are the same.
	s.persisted.Deployments = []*protobuf.Deployment{
		{Uuid: "d1", Generation: &protobuf.Generation{Uuid: "1"}},
	}
	ok, last := s.LastDeployment()
	assert.True(t, ok)
	assert.Equal(t, "1", last.Generation.Uuid)
}

func TestNewGeneration(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, _ := New(bk, tmp+"/filename", tmp+"/gcroots", 2, 2, 5, 5)
	s.NewGeneration("hostname", "repositoryDir", "systemAttr", &protobuf.GitRepositoryStatus{}, 0)
}

func TestCompareSwitchInhibitors(t *testing.T) {
	oldInhibitors := map[string]string{
		"inhibitor1": "old-value-1",
		"inhibitor2": "old-value-2",
		"common":     "common",
	}
	newInhibitors := map[string]string{
		"inhibitor2": "new-value-2",
		"inhibitor3": "new-value-3",
		"common":     "common",
	}

	diff := compareSwitchInhibitors(oldInhibitors, newInhibitors)
	assert.Len(t, diff, 1)
	assert.Equal(t, inhibitorChange{old: "old-value-2", new: "new-value-2"}, diff["inhibitor2"])

	diff = compareSwitchInhibitors(map[string]string{}, newInhibitors)
	assert.Len(t, diff, 0)

	// Test with empty new map
	diff = compareSwitchInhibitors(oldInhibitors, map[string]string{})
	assert.Len(t, diff, 0)

	// Test with both maps empty
	diff = compareSwitchInhibitors(map[string]string{}, map[string]string{})
	assert.Len(t, diff, 0)
}

// A build preempted by a newer commit finishes with context.Canceled. It must
// not be recorded as a failure: comin_last_build_failed is derived from this
// status, so folding cancellation into BuildFailed makes every pair of
// closely-spaced commits look like a broken build until the retry completes.
func TestGenerationBuildCanceledIsNotAFailure(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, err := New(bk, tmp+"/filename", tmp+"/gcroots", 2, 2, 5, 5)
	assert.Nil(t, err)

	g := s.NewGeneration("hostname", "repositoryDir", "systemAttr", &protobuf.GitRepositoryStatus{}, 0)
	assert.Nil(t, s.GenerationEvalStarted(g.Uuid))
	assert.Nil(t, s.GenerationEvalFinished(g.Uuid, "drvPath", "outPath", "machineId", context.Canceled))

	got, err := s.GenerationGet(g.Uuid)
	assert.Nil(t, err)
	assert.Equal(t, EvalCanceled.String(), got.EvalStatus)
	assert.NotEqual(t, EvalFailed.String(), got.EvalStatus)

	g2 := s.NewGeneration("hostname", "repositoryDir", "systemAttr", &protobuf.GitRepositoryStatus{}, 0)
	assert.Nil(t, s.GenerationEvalStarted(g2.Uuid))
	assert.Nil(t, s.GenerationEvalFinished(g2.Uuid, "drvPath", "outPath", "machineId", nil))
	assert.Nil(t, s.GenerationBuildStart(g2.Uuid, "reason"))
	assert.Nil(t, s.GenerationBuildFinished(g2.Uuid, context.Canceled))

	got2, err := s.GenerationGet(g2.Uuid)
	assert.Nil(t, err)
	assert.Equal(t, BuildCanceled.String(), got2.BuildStatus)
	assert.NotEqual(t, BuildFailed.String(), got2.BuildStatus)
	// The output path was never realised, so the generation still has to be
	// built and must not be mistaken for a successful one.
	assert.True(t, GenerationHasToBeBuilt(&got2))
}

// A genuine build error must still be recorded as a failure.
func TestGenerationBuildErrorIsAFailure(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, err := New(bk, tmp+"/filename", tmp+"/gcroots", 2, 2, 5, 5)
	assert.Nil(t, err)

	g := s.NewGeneration("hostname", "repositoryDir", "systemAttr", &protobuf.GitRepositoryStatus{}, 0)
	assert.Nil(t, s.GenerationEvalStarted(g.Uuid))
	assert.Nil(t, s.GenerationEvalFinished(g.Uuid, "drvPath", "outPath", "machineId", nil))
	assert.Nil(t, s.GenerationBuildStart(g.Uuid, "reason"))
	assert.Nil(t, s.GenerationBuildFinished(g.Uuid, errors.New("boom")))

	got, err := s.GenerationGet(g.Uuid)
	assert.Nil(t, err)
	assert.Equal(t, BuildFailed.String(), got.BuildStatus)
}

func TestLoadFailsInterruptedDeployment(t *testing.T) {
	tmp := t.TempDir()
	filename := tmp + "/state.json"
	bk := broker.New()
	bk.Start()

	// comin stops while one deployment is running, one has not started
	// yet and one is done
	s, _ := New(bk, filename, tmp+"/gcroots", 5, 5, 5, 5)
	done := s.NewDeployment(&protobuf.Generation{Uuid: "1", OutPath: "path-1"}, "switch", "", "", "")
	assert.Nil(t, s.DeploymentStarted(done.Uuid, "", ""))
	assert.Nil(t, s.DeploymentFinished(done.Uuid, nil, false, "", "", ""))
	running := s.NewDeployment(&protobuf.Generation{Uuid: "2", OutPath: "path-2"}, "switch", "", "", "")
	assert.Nil(t, s.DeploymentStarted(running.Uuid, "", ""))
	assert.Equal(t, StatusToString(Running), running.Status)
	notStarted := s.NewDeployment(&protobuf.Generation{Uuid: "3", OutPath: "path-3"}, "switch", "", "", "")
	assert.Equal(t, StatusToString(Init), notStarted.Status)

	s1, _ := New(bk, filename, tmp+"/gcroots", 5, 5, 5, 5)
	assert.Nil(t, s1.Load())
	for _, uuid := range []string{running.Uuid, notStarted.Uuid} {
		loaded, err := s1.GetDeployment(uuid)
		assert.Nil(t, err)
		assert.Equal(t, StatusToString(Failed), loaded.Status)
		assert.NotEmpty(t, loaded.ErrorMsg)
		assert.NotNil(t, loaded.EndedAt)
	}
	loaded, err := s1.GetDeployment(done.Uuid)
	assert.Nil(t, err)
	assert.Equal(t, StatusToString(Done), loaded.Status)
	assert.Empty(t, loaded.ErrorMsg)
}

func TestLoadResumingKeepsOnlyTheResumedDeployment(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, _ := New(bk, tmp+"/state.json", tmp+"/gcroots", 5, 5, 5, 5)
	resumed := s.NewDeployment(&protobuf.Generation{Uuid: "1", OutPath: "path-1"}, "switch", "", "", "")
	assert.Nil(t, s.DeploymentStarted(resumed.Uuid, "", ""))
	other := s.NewDeployment(&protobuf.Generation{Uuid: "2", OutPath: "path-2"}, "switch", "", "", "")
	assert.Nil(t, s.DeploymentStarted(other.Uuid, "", ""))

	s1, _ := New(bk, tmp+"/state.json", tmp+"/gcroots", 5, 5, 5, 5)
	assert.Nil(t, s1.LoadResuming("path-1"))
	loaded, err := s1.GetDeployment(resumed.Uuid)
	assert.Nil(t, err)
	assert.Equal(t, StatusToString(Running), loaded.Status)
	assert.Nil(t, loaded.EndedAt)
	loaded, err = s1.GetDeployment(other.Uuid)
	assert.Nil(t, err)
	assert.Equal(t, StatusToString(Failed), loaded.Status)
}

func TestNewGenerationSurvivesPreemptedEvalGC(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, err := New(bk, tmp+"/state.json", tmp+"/gcroots", 2, 2, 5, 7)
	assert.Nil(t, err)

	running := s.NewGeneration("host", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-1"}, 0)
	assert.Nil(t, s.GenerationEvalStarted(running.Uuid))

	next := s.NewGeneration("host", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-2"}, 0)
	// The preempted evaluation finishes and triggers generationsGC before
	// GenerationEvalStarted is called for next.
	assert.Nil(t, s.GenerationEvalFinished(running.Uuid, "", "", "", context.Canceled))

	assert.Nil(t, s.GenerationEvalStarted(next.Uuid))
}

func TestNewGenerationSurvivesPreemptedBuildGC(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, err := New(bk, tmp+"/state.json", tmp+"/gcroots", 2, 2, 5, 7)
	assert.Nil(t, err)

	running := s.NewGeneration("host", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-1"}, 0)
	assert.Nil(t, s.GenerationEvalStarted(running.Uuid))
	assert.Nil(t, s.GenerationEvalFinished(running.Uuid, "drv", "out", "", nil))
	assert.Nil(t, s.GenerationBuildStart(running.Uuid, "need to be built"))

	next := s.NewGeneration("host", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-2"}, 0)
	// The preempted build finishes and triggers generationsGC before
	// GenerationEvalStarted is called for next.
	assert.Nil(t, s.GenerationBuildFinished(running.Uuid, context.Canceled))

	assert.Nil(t, s.GenerationEvalStarted(next.Uuid))
}

func TestSupersededNewGenerationIsGarbageCollected(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, err := New(bk, tmp+"/state.json", tmp+"/gcroots", 2, 2, 5, 7)
	assert.Nil(t, err)

	running := s.NewGeneration("host", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-1"}, 0)
	assert.Nil(t, s.GenerationEvalStarted(running.Uuid))

	superseded := s.NewGeneration("host", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-2"}, 0)
	latest := s.NewGeneration("host", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-3"}, 0)

	assert.Nil(t, s.GenerationEvalFinished(running.Uuid, "", "", "", context.Canceled))

	_, err = s.GenerationGet(superseded.Uuid)
	assert.Error(t, err)

	assert.Nil(t, s.GenerationEvalStarted(latest.Uuid))
}
