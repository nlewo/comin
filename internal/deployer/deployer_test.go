package deployer

import (
	"context"
	"io"
	"runtime"
	"testing"
	"time"

	"github.com/nlewo/comin/internal/broker"
	"github.com/nlewo/comin/internal/store"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/stretchr/testify/assert"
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

// TestDeployerTwoSubmitsWhileSuspended checks that a second submission made
// while the runner waits in a suspension does not leave a token behind that
// the runner later reads without a generation to deploy.
func TestDeployerTwoSubmitsWhileSuspended(t *testing.T) {
	var deployFunc = func(context.Context, string, string, []string, io.WriteCloser, io.WriteCloser) (bool, string, error) {
		return false, "profile-path", nil
	}

	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	d := New(s, deployFunc, nil, "", bk)
	d.Run(t.Context())

	d.Suspend("suspended for testing")
	d.Submit(&protobuf.Generation{Uuid: "gen-a", OutPath: "path-A"}, "test", false, "")
	// The runner has taken the token of gen-a and waits for the resume.
	for !d.RunnerIsSuspended() {
		runtime.Gosched()
	}
	// This submission finds the token channel empty and queues a second token.
	d.Submit(&protobuf.Generation{Uuid: "gen-b", OutPath: "path-B"}, "test", false, "")
	d.Resume()
	dpl := <-d.DeploymentDoneCh
	assert.Equal(t, "gen-b", dpl.Generation.Uuid)
	// The runner has taken the second token once the channel is empty.
	for len(d.generationAvailableCh) > 0 {
		runtime.Gosched()
	}

	// The runner reads the second token with no generation queued: it must
	// wait for the next one instead of dereferencing nil.
	d.Submit(&protobuf.Generation{Uuid: "gen-c", OutPath: "path-C"}, "test", false, "")
	dpl = <-d.DeploymentDoneCh
	assert.Equal(t, "gen-c", dpl.Generation.Uuid)
}
