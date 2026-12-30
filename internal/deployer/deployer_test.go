package deployer

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nlewo/comin/internal/broker"
	"github.com/nlewo/comin/internal/store"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeployerBasic(t *testing.T) {
	deployDone := make(chan struct{})
	var deployFunc = func(context.Context, string, string, []string, io.WriteCloser, io.WriteCloser) (bool, string, error) {
		<-deployDone
		return false, "profile-path", nil
	}

	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	d := New(s, deployFunc, nil, "", bk)
	d.Run(t.Context())
	assert.False(t, d.IsDeploying())

	g := &protobuf.Generation{
		Source: &protobuf.Source{
			Source: &protobuf.Source_Git{
				Git: &protobuf.Git{
					SelectedCommitId: "commit-1",
				},
			},
		},
	}
	d.Submit(g, "test", false, "")
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.True(c, d.IsDeploying())
	}, 5*time.Second, 100*time.Millisecond)

	deployDone <- struct{}{}
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.False(c, d.IsDeploying())
		assert.Equal(c, "profile-path", d.Deployment().ProfilePath)
	}, 5*time.Second, 100*time.Millisecond)

	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		dpl := <-d.DeploymentDoneCh
		assert.Equal(c, "profile-path", dpl.ProfilePath)
		assert.Equal(c, "commit-1", dpl.Generation.Source.GetGit().SelectedCommitId)
	}, 5*time.Second, 100*time.Millisecond)
}

func TestDeployerSubmit(t *testing.T) {
	deployDone := make(chan struct{})
	var deployFunc = func(context.Context, string, string, []string, io.WriteCloser, io.WriteCloser) (bool, string, error) {
		<-deployDone
		return false, "profile-path", nil
	}

	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	d := New(s, deployFunc, nil, "", bk)
	d.Run(t.Context())
	assert.False(t, d.IsDeploying())

	d.Submit(&protobuf.Generation{
		Source: &protobuf.Source{
			Source: &protobuf.Source_Git{
				Git: &protobuf.Git{
					SelectedCommitId: "commit-1",
				},
			},
		},
		OutPath: "/storepath/commit-1",
	}, "test", false, "")
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.True(c, d.IsDeploying())
		assert.Nil(c, d.GenerationToDeploy)
	}, 5*time.Second, 100*time.Millisecond)

	d.Submit(&protobuf.Generation{
		Source: &protobuf.Source{
			Source: &protobuf.Source_Git{
				Git: &protobuf.Git{
					SelectedCommitId: "commit-2",
				},
			},
		},
		OutPath: "/storepath/commit-2",
	}, "test", false, "")
	d.Submit(&protobuf.Generation{
		Source: &protobuf.Source{
			Source: &protobuf.Source_Git{
				Git: &protobuf.Git{
					SelectedCommitId: "commit-3",
				},
			},
		},
		OutPath: "/storepath/commit-3",
	}, "test", false, "")
	assert.NotNil(t, d.GenerationToDeploy)

	// To simulate the end of 2 deployments (commit-1 and commit-3)
	deployDone <- struct{}{}
	deployDone <- struct{}{}
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.False(c, d.IsDeploying())
		assert.Equal(c, "profile-path", d.Deployment().ProfilePath)
		assert.Nil(t, d.GenerationToDeploy)
	}, 5*time.Second, 100*time.Millisecond)

	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		dpl := <-d.DeploymentDoneCh
		assert.Equal(c, "profile-path", dpl.ProfilePath)
		assert.Equal(c, "commit-1", dpl.Generation.Source.GetGit().SelectedCommitId)
		assert.Equal(c, "/storepath/commit-1", dpl.Generation.OutPath)
	}, 5*time.Second, 100*time.Millisecond)
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		dpl := <-d.DeploymentDoneCh
		assert.Equal(c, "profile-path", dpl.ProfilePath)
		assert.Equal(c, "commit-3", dpl.Generation.Source.GetGit().SelectedCommitId)
		assert.Equal(c, "/storepath/commit-3", dpl.Generation.OutPath)
	}, 5*time.Second, 100*time.Millisecond)
}

func TestDeployerSuspend(t *testing.T) {
	deployDone := make(chan struct{})
	var deployFunc = func(context.Context, string, string, []string, io.WriteCloser, io.WriteCloser) (bool, string, error) {
		<-deployDone
		return false, "profile-path", nil
	}

	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	d := New(s, deployFunc, nil, "", bk)
	d.Run(t.Context())
	assert.False(t, d.IsSuspended())
	d.Suspend("suspended for testing")
	assert.True(t, d.IsSuspended())
	assert.False(t, d.IsDeploying())
	assert.False(t, d.RunnerIsSuspended())

	d.Submit(&protobuf.Generation{
		Source: &protobuf.Source{
			Source: &protobuf.Source_Git{
				Git: &protobuf.Git{
					SelectedCommitId: "commit-1",
				},
			},
		},
	}, "test", false, "")
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.True(c, d.RunnerIsSuspended())
	}, 3*time.Second, 100*time.Millisecond)

	d.Resume()
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.False(c, d.RunnerIsSuspended())
		assert.True(c, d.IsDeploying())
	}, 3*time.Second, 100*time.Millisecond)
}

// TestIsAlreadyDeployedUnchangedSystem tests the issue where an unchanged system
// can be activated again because IsAlreadyDeployed compares against previousDeployment
// instead of the latest completed deployment.
// This reproduces the issue described in https://github.com/nlewo/comin/issues/192#issuecomment-6106796805
func TestIsAlreadyDeployedUnchangedSystem(t *testing.T) {
	deployDone := make(chan struct{})
	var deployFunc = func(context.Context, string, string, []string, io.WriteCloser, io.WriteCloser) (bool, string, error) {
		<-deployDone
		return false, "profile-path", nil
	}

	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)

	// Start with deployment A (path-A)
	genA := &protobuf.Generation{
		Uuid:    "gen-a",
		OutPath: "path-A",
		Source: &protobuf.Source{
			Source: &protobuf.Source_Git{
				Git: &protobuf.Git{
					SelectedCommitId: "commit-a",
				},
			},
		},
	}

	d := New(s, deployFunc, nil, "", bk)
	d.Run(t.Context())

	// Submit and complete deployment A
	d.Submit(genA, "switch", false, "")
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.True(c, d.IsDeploying())
	}, 5*time.Second, 100*time.Millisecond)

	deployDone <- struct{}{}
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.False(c, d.IsDeploying())
		assert.NotNil(c, d.Deployment())
		assert.Equal(c, "gen-a", d.Deployment().Generation.Uuid)
		assert.Equal(c, "path-A", d.Deployment().Generation.OutPath)
	}, 5*time.Second, 100*time.Millisecond)

	// Drain DeploymentDoneCh
	select {
	case <-d.DeploymentDoneCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for deployment done")
	}

	// Now submit deployment B with a different path (path-B)
	genB := &protobuf.Generation{
		Uuid:    "gen-b",
		OutPath: "path-B",
		Source: &protobuf.Source{
			Source: &protobuf.Source_Git{
				Git: &protobuf.Git{
					SelectedCommitId: "commit-b",
				},
			},
		},
	}

	d.Submit(genB, "switch", false, "")
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.True(c, d.IsDeploying())
	}, 5*time.Second, 100*time.Millisecond)

	deployDone <- struct{}{}
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.False(c, d.IsDeploying())
		assert.NotNil(c, d.Deployment())
		assert.Equal(c, "gen-b", d.Deployment().Generation.Uuid)
		assert.Equal(c, "path-B", d.Deployment().Generation.OutPath)
	}, 5*time.Second, 100*time.Millisecond)

	// Drain DeploymentDoneCh
	select {
	case <-d.DeploymentDoneCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for deployment done")
	}

	// Now submit deployment C with the same path as A (path-A)
	// This should be deploy path-A
	genC := &protobuf.Generation{
		Uuid:    "gen-c",
		OutPath: "path-A",
		Source: &protobuf.Source{
			Source: &protobuf.Source_Git{
				Git: &protobuf.Git{
					SelectedCommitId: "commit-c",
				},
			},
		},
	}
	d.Submit(genC, "switch", false, "")
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.True(c, d.IsDeploying())
	}, 5*time.Second, 100*time.Millisecond)

	deployDone <- struct{}{}
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.False(c, d.IsDeploying())
		assert.NotNil(c, d.Deployment())
		assert.Equal(c, "gen-c", d.Deployment().Generation.Uuid)
		assert.Equal(c, "path-A", d.Deployment().Generation.OutPath)
	}, 5*time.Second, 100*time.Millisecond)
}

// TestDeployAfterRestartWithRunningDeployment checks that a deployment
// that was running when comin stopped doesn't prevent new deployments.
func TestDeployAfterRestartWithRunningDeployment(t *testing.T) {
	deployDone := make(chan struct{})
	var deployFunc = func(context.Context, string, string, []string, io.WriteCloser, io.WriteCloser) (bool, string, error) {
		<-deployDone
		return false, "profile-path", nil
	}
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 2, 2, 5, 5)
	assert.Nil(t, err)
	running := s.NewDeployment(&protobuf.Generation{Uuid: "gen-a", OutPath: "path-A"}, "switch", "", "", "")
	assert.Nil(t, s.DeploymentStarted(running.Uuid, "", ""))

	// comin restarts
	s, err = store.New(bk, tmp+"/state.json", tmp+"/gcroots", 2, 2, 5, 5)
	assert.Nil(t, err)
	assert.Nil(t, s.Load())
	ok, last := s.LastDeployment()
	assert.True(t, ok)
	assert.Equal(t, "failed", last.Status)

	d := New(s, deployFunc, last, "", bk)
	d.Run(t.Context())
	d.Submit(&protobuf.Generation{Uuid: "gen-b", OutPath: "path-B"}, "switch", false, "")
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.True(c, d.IsDeploying())
		assert.Equal(c, "gen-b", d.Deployment().Generation.Uuid)
	}, 5*time.Second, 100*time.Millisecond)
	deployDone <- struct{}{}
	select {
	case done := <-d.DeploymentDoneCh:
		assert.Equal(t, "done", done.Status)
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for deployment done")
	}
}

// TestDeployAfterRestartWithQueuedDeployment checks that when a deployment
// requires comin to restart itself, a second generation queued meanwhile is not
// started before exit (which would leave it interrupted, marked failed on load,
// and skipped as already deployed after the restart).
func TestDeployAfterRestartWithQueuedDeployment(t *testing.T) {
	tmp := t.TempDir()
	ctx1, cancel1 := context.WithCancel(t.Context())

	startedCh := make(chan string, 2)
	releaseA := make(chan struct{})
	deployFunc1 := func(ctx context.Context, outPath string, _ string, _ []string, _ io.WriteCloser, _ io.WriteCloser) (bool, string, error) {
		startedCh <- outPath
		if outPath == "path-A" {
			<-releaseA
			return true, "profile-a", nil
		}
		<-ctx.Done()
		return false, "", ctx.Err()
	}

	bk1 := broker.New()
	bk1.Start()
	s1, err := store.New(bk1, tmp+"/state.json", tmp+"/gcroots", 2, 2, 5, 5)
	require.NoError(t, err)

	d1 := New(s1, deployFunc1, nil, "", bk1)
	d1.Run(ctx1)

	startedB := false
	t.Cleanup(func() {
		cancel1()
		if startedB {
			<-d1.DeploymentDoneCh
		}
	})

	genA := &protobuf.Generation{
		Uuid:    "gen-a",
		OutPath: "path-A",
		Source: &protobuf.Source{
			Source: &protobuf.Source_Git{
				Git: &protobuf.Git{SelectedCommitId: "commit-a"},
			},
		},
	}
	genB := &protobuf.Generation{
		Uuid:    "gen-b",
		OutPath: "path-B",
		Source: &protobuf.Source{
			Source: &protobuf.Source_Git{
				Git: &protobuf.Git{SelectedCommitId: "commit-b"},
			},
		},
	}

	d1.Submit(genA, "switch", false, "")
	require.Equal(t, "path-A", <-startedCh)

	// Queue commit-b while path-A is switching.
	d1.Submit(genB, "switch", false, "")
	require.Equal(t, "gen-b", d1.State().GenerationToDeploy.GetUuid())

	// path-A finishes and signals cominNeedRestart = true.
	close(releaseA)
	doneA := <-d1.DeploymentDoneCh
	require.Equal(t, "done", doneA.Status)
	require.True(t, doneA.RestartComin.GetValue())

	// Deployer.Run must exit so Manager.Run can exit comin without starting path-B.
	select {
	case started := <-startedCh:
		startedB = true
		t.Errorf("queued deployment %s started while comin was restarting", started)
	case <-d1.doneCh:
	}

	// Simulate comin restarting from the persisted state.json.
	bk2 := broker.New()
	bk2.Start()
	s2, err := store.New(bk2, tmp+"/state.json", tmp+"/gcroots", 2, 2, 5, 5)
	require.NoError(t, err)
	require.NoError(t, s2.Load())
	ok, last := s2.LastDeployment()
	require.True(t, ok)
	assert.Equal(t, "done", last.Status)
	assert.Equal(t, "path-A", last.Generation.OutPath)

	deployFunc2 := func(_ context.Context, _ string, _ string, _ []string, _ io.WriteCloser, _ io.WriteCloser) (bool, string, error) {
		return false, "profile-b", nil
	}
	d2 := New(s2, deployFunc2, last, "", bk2)
	d2.Run(t.Context())

	genB2 := &protobuf.Generation{
		Uuid:    "gen-b-after-restart",
		OutPath: "path-B",
		Source: &protobuf.Source{
			Source: &protobuf.Source_Git{
				Git: &protobuf.Git{SelectedCommitId: "commit-b"},
			},
		},
	}
	require.False(t, d2.IsAlreadyDeployed(genB2, "switch"))
	d2.Submit(genB2, "switch", false, "")
	doneB := <-d2.DeploymentDoneCh
	assert.Equal(t, "done", doneB.Status)
	assert.Equal(t, "path-B", doneB.Generation.OutPath)
	assert.Equal(t, "profile-b", doneB.ProfilePath)
}

// TestFailedDeploymentIsNotRetried checks that a genuinely failed deployment
// stays latched for the same (OutPath, Operation) unless forced (as by
// `comin deployment submit-latest`).
func TestFailedDeploymentIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	deployFunc := func(_ context.Context, _ string, _ string, _ []string, _ io.WriteCloser, _ io.WriteCloser) (bool, string, error) {
		if calls.Add(1) == 1 {
			return false, "", errors.New("switch failed")
		}
		return false, "profile-a", nil
	}

	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 2, 2, 5, 5)
	require.NoError(t, err)

	d := New(s, deployFunc, nil, "", bk)
	d.Run(t.Context())

	gen1 := &protobuf.Generation{Uuid: "gen-1", OutPath: "path-A"}
	d.Submit(gen1, "switch", false, "")
	done1 := <-d.DeploymentDoneCh
	require.Equal(t, "failed", done1.Status)
	require.Equal(t, "switch failed", done1.ErrorMsg)
	require.Equal(t, int32(1), calls.Load())

	// Automatic resubmit (force: false) for the same out path and operation is skipped,
	// both in-process and after a restart loading state.json.
	gen2 := &protobuf.Generation{Uuid: "gen-2", OutPath: "path-A"}
	assert.True(t, d.IsAlreadyDeployed(gen2, "switch"))
	d.Submit(gen2, "switch", false, "")
	assert.Nil(t, d.State().GenerationToDeploy)
	assert.Equal(t, int32(1), calls.Load())

	sReloaded, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 2, 2, 5, 5)
	require.NoError(t, err)
	require.NoError(t, sReloaded.Load())
	ok, last := sReloaded.LastDeployment()
	require.True(t, ok)
	dReloaded := New(sReloaded, deployFunc, last, "", bk)
	assert.True(t, dReloaded.IsAlreadyDeployed(gen2, "switch"))

	// Manual force resubmit (`comin deployment submit-latest`) bypasses IsAlreadyDeployed.
	d.Submit(gen2, "switch", true, "manual retry")
	done2 := <-d.DeploymentDoneCh
	assert.Equal(t, "done", done2.Status)
	assert.Equal(t, "profile-a", done2.ProfilePath)
	assert.Equal(t, int32(2), calls.Load())
}
