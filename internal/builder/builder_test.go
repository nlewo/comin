package builder

import (
	"context"
	"errors"
	"io"
	"log"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nlewo/comin/internal/broker"
	"github.com/nlewo/comin/internal/store"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"

	"net/http"
	_ "net/http/pprof"
)

type ExecutorMock struct {
	evalDone     chan struct{}
	buildDone    chan struct{}
	alreadyBuilt bool
}

func (n ExecutorMock) ReadMachineId() (string, error) {
	return "", nil
}
func (n ExecutorMock) NeedToReboot(_, _ string) bool {
	return false
}
func (n ExecutorMock) IsStorePathExist(storePath string) bool {
	return n.alreadyBuilt
}
func (n ExecutorMock) Deploy(ctx context.Context, outPath, operation string, profilePaths []string, stdout, stderr io.WriteCloser) (needToRestartComin bool, profilePath string, err error) {
	return false, "", nil
}
func (n ExecutorMock) Eval(ctx context.Context, source *protobuf.Source, stdout, stderr io.WriteCloser) (drvPath string, outPath string, machineId string, err error) {
	select {
	case <-ctx.Done():
		return "", "", "", ctx.Err()
	case <-n.evalDone:
		return "drv-path", "out-path", "", nil
	}
}
func (n ExecutorMock) Build(ctx context.Context, drvPath string, stdout, stdin io.WriteCloser) (err error) {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-n.buildDone:
		return nil
	}
}
func NewExecutorMock(alreadyBuilt bool) ExecutorMock {
	return ExecutorMock{
		evalDone:     make(chan struct{}),
		buildDone:    make(chan struct{}),
		alreadyBuilt: alreadyBuilt,
	}
}

func TestBuilderBuild(t *testing.T) {
	go func() {
		log.Println(http.ListenAndServe("localhost:6060", nil))
	}()

	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	eMock := NewExecutorMock(false)
	b := New(s, eMock, bk, "", "", "", "my-machine", false, 2*time.Second, 2*time.Second, 0, 30*time.Second, "")
	ctx := t.Context()

	// Run the evaluator
	generation := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{}, 0)
	_ = b.Eval(ctx, &generation)
	gUUID := <-b.EvaluationDone // The evaluation timeouts
	assert.ErrorContains(t, b.build(ctx, gUUID), "the generation is not evaluated")

	generation2 := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{}, 0)
	_ = b.Eval(ctx, &generation2)
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.True(c, b.isEvaluating.Load())
	}, 2*time.Second, 100*time.Millisecond)
	eMock.evalDone <- struct{}{}
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.False(c, b.isEvaluating.Load())
	}, 2*time.Second, 100*time.Millisecond)
	gUUID = <-b.EvaluationDone

	err = b.build(ctx, gUUID)
	assert.Nil(t, err)
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.True(c, b.isBuilding.Load())
	}, 2*time.Second, 100*time.Millisecond)
	err = b.build(ctx, gUUID)
	assert.ErrorContains(t, err, "the builder is already building")

	// Stop the evaluator and builder
	b.Stop()
	gUUID = <-b.BuildDone
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.False(c, b.isBuilding.Load())
		g, _ := b.store.GenerationGet(gUUID)
		assert.Contains(c, g.BuildErr, "context canceled")
	}, 2*time.Second, 100*time.Millisecond)

	// The builder timeouts
	err = b.build(ctx, gUUID)
	assert.Nil(t, err)
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		g, _ := b.store.GenerationGet(gUUID)
		assert.Contains(c, g.BuildErr, "context deadline exceeded")
	}, 3*time.Second, 100*time.Millisecond)

	// The builder succeeds
	err = b.build(ctx, gUUID)
	assert.Nil(t, err)
	eMock.buildDone <- struct{}{}
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.False(c, b.isBuilding.Load())
	}, 3*time.Second, 100*time.Millisecond)

	// The generation is already built
	err = b.build(ctx, gUUID)
	assert.ErrorContains(t, err, "the generation is already built")
}

func TestEval(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	eMock := NewExecutorMock(false)
	b := New(s, eMock, bk, "", "", "", "", false, 5*time.Second, 5*time.Second, 0, 30*time.Second, "")
	generation := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{}, 0)
	_ = b.Eval(t.Context(), &generation)
	assert.True(t, b.isEvaluating.Load())
	eMock.evalDone <- struct{}{}
	gUUID := <-b.EvaluationDone
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.False(c, b.isEvaluating.Load())
		g, _ := b.store.GenerationGet(gUUID)
		assert.Equal(c, store.Evaluated.String(), g.EvalStatus)
		assert.Equal(c, "drv-path", g.DrvPath)
		assert.Equal(c, "out-path", g.OutPath)
	}, 2*time.Second, 100*time.Millisecond)
}

// TestEvalAlreadyBuilt tests the evaluation when the storepath has been already built.
func TestEvalAlreadyBuilt(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	eMock := NewExecutorMock(true)
	b := New(s, eMock, bk, "", "", "", "", false, 5*time.Second, 5*time.Second, 0, 30*time.Second, "")
	generation := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{}, 0)
	_ = b.Eval(t.Context(), &generation)
	assert.True(t, b.IsEvaluating())

	eMock.evalDone <- struct{}{}
	gUUID := <-b.BuildDone
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.False(c, b.IsEvaluating())
		g, _ := b.store.GenerationGet(gUUID)
		assert.Equal(c, store.Evaluated.String(), g.EvalStatus)
		assert.Equal(c, "drv-path", g.DrvPath)
		assert.Equal(c, "out-path", g.OutPath)
		assert.Equal(c, store.Built.String(), g.BuildStatus)
	}, 2*time.Second, 100*time.Millisecond)
}

func TestBuilderPreemption(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	eMock := NewExecutorMock(false)
	b := New(s, eMock, bk, "", "", "", "", false, 5*time.Second, 5*time.Second, 0, 30*time.Second, "")
	generation1 := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-1"}, 0)
	assert.Nil(t, b.Eval(t.Context(), &generation1))
	assert.True(t, b.isEvaluating.Load())
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		g, _ := b.store.GenerationGet(b.GenerationUuid)
		assert.Equal(c, "commit-1", g.Source.GetGit().SelectedCommitId)
	}, 2*time.Second, 100*time.Millisecond)

	// Preempt the running evaluation with a newer generation.
	generation2 := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-2"}, 0)
	assert.Nil(t, b.Eval(t.Context(), &generation2))
	assert.True(t, b.isEvaluating.Load())
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		g, err := b.store.GenerationGet(b.GenerationUuid)
		assert.Nil(c, err)
		assert.Equal(c, "commit-2", g.Source.GetGit().SelectedCommitId)
	}, 2*time.Second, 100*time.Millisecond)
	g1, err := b.store.GenerationGet(generation1.Uuid)
	assert.Nil(t, err)
	assert.Equal(t, store.EvalCanceled.String(), g1.EvalStatus)
}

func TestBuilderStop(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()
	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	eMock := NewExecutorMock(false)
	b := New(s, eMock, bk, "", "", "", "", false, 5*time.Second, 5*time.Second, 0, 30*time.Second, "")
	generation := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{}, 0)
	_ = b.Eval(t.Context(), &generation)
	assert.True(t, b.isEvaluating.Load())
	b.Stop()
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		g, _ := b.store.GenerationGet(b.GenerationUuid)
		assert.Contains(c, g.EvalErr, "context canceled")
	}, 2*time.Second, 100*time.Millisecond)
}

func TestBuilderTimeout(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	eMock := NewExecutorMock(false)
	b := New(s, eMock, bk, "", "", "", "", false, 1*time.Second, 5*time.Second, 0, 30*time.Second, "")
	generation := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{}, 0)
	_ = b.Eval(t.Context(), &generation)
	assert.True(t, b.isEvaluating.Load())
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		g, _ := b.store.GenerationGet(b.GenerationUuid)
		assert.Contains(c, g.EvalErr, "context deadline exceeded")
	}, 3*time.Second, 100*time.Millisecond, "builder timeout didn't work")
}

func TestBuilderSuspend(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	eMock := NewExecutorMock(false)
	b := New(s, eMock, bk, "", "", "", "", false, 1*time.Second, 5*time.Second, 0, 30*time.Second, "")
	_ = b.Suspend()
	assert.True(t, b.isSuspended)
	generation := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{}, 0)
	_ = b.Eval(t.Context(), &generation)
	assert.True(t, b.isEvaluating.Load())

	eMock.evalDone <- struct{}{}
	gUUID := <-b.EvaluationDone
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.False(c, b.isEvaluating.Load())
	}, 3*time.Second, 100*time.Millisecond)

	g, _ := b.store.GenerationGet(gUUID)
	assert.Equal(t, store.Evaluated.String(), g.EvalStatus)
	assert.Equal(t, store.BuildInit.String(), g.BuildStatus)
	err = b.Resume(t.Context())
	assert.Nil(t, err)
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.True(c, b.isBuilding.Load())
	}, 3*time.Second, 100*time.Millisecond)
}

// The scenario that produces the false alarm: a build is running when a newer
// commit arrives, Eval preempts it, and the preempted generation must not be
// left looking like a build failure. comin_last_build_failed is derived from
// this status, so recording it as failed makes two closely-spaced commits
// indistinguishable from a broken build until the retry finishes.
func TestBuilderPreemptedBuildIsCanceledNotFailed(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 2, 2)
	assert.Nil(t, err)
	eMock := NewExecutorMock(false)
	b := New(s, eMock, bk, "", "", "", "", false, 5*time.Second, 5*time.Second, 0, 30*time.Second, "")
	ctx := t.Context()

	generation1 := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-1"}, 0)
	_ = b.Eval(ctx, &generation1)
	eMock.evalDone <- struct{}{}
	gUUID := <-b.EvaluationDone

	assert.Nil(t, b.build(ctx, gUUID))
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.True(c, b.isBuilding.Load())
	}, 2*time.Second, 100*time.Millisecond)

	// A newer commit lands while commit-1 is still building.
	generation2 := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-2"}, 0)
	assert.Nil(t, b.Eval(ctx, &generation2))
	assert.True(t, b.isEvaluating.Load())
	assert.Equal(t, generation2.Uuid, b.GenerationUuid)

	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		g, err := b.store.GenerationGet(gUUID)
		assert.Nil(c, err)
		assert.Equal(c, store.BuildCanceled.String(), g.BuildStatus)
		assert.NotEqual(c, store.BuildFailed.String(), g.BuildStatus)
	}, 2*time.Second, 100*time.Millisecond)
}

// A build that hits its timeout is a real failure and must keep reporting one.
func TestBuilderTimedOutBuildIsStillFailed(t *testing.T) {
	go func() {
		log.Println(http.ListenAndServe("localhost:6060", nil))
	}()
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	eMock := NewExecutorMock(false)
	b := New(s, eMock, bk, "", "", "", "", false, 5*time.Second, 1*time.Second, 0, 30*time.Second, "")
	ctx := t.Context()

	generation := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{}, 0)
	_ = b.Eval(ctx, &generation)
	eMock.evalDone <- struct{}{}
	gUUID := <-b.EvaluationDone

	assert.Nil(t, b.build(ctx, gUUID))
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		g, err := b.store.GenerationGet(gUUID)
		assert.Nil(c, err)
		assert.Equal(c, store.BuildFailed.String(), g.BuildStatus)
	}, 3*time.Second, 100*time.Millisecond, "a build timeout must still be a failure")
}

func TestBuilderRetryOnFailure(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	// Create a mock that always fails builds
	eMock := NewExecutorMock(false)
	b := New(s, eMock, bk, "", "", "", "my-machine", false, 5*time.Second, 100*time.Millisecond, 0, 100*time.Millisecond, "")
	ctx := t.Context()

	// Create and evaluate a generation
	generation := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{}, 0)
	_ = b.Eval(ctx, &generation)
	eMock.evalDone <- struct{}{}
	gUUID := <-b.EvaluationDone

	// Verify initial attempt number is 0
	g, _ := b.store.GenerationGet(gUUID)
	assert.Equal(t, int32(0), g.AttemptNumber)

	// Start a build that will timeout and fail
	err = b.build(ctx, gUUID)
	assert.Nil(t, err)

	// Wait for the build to fail (this might take a bit due to goroutine scheduling)
	select {
	case <-b.BuildDone:
	case <-time.After(2 * time.Second):
		t.Fatal("BuildDone channel did not receive a value")
	}

	// Wait for the build status to be updated
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		g, _ := b.store.GenerationGet(gUUID)
		assert.Equal(c, store.BuildFailed.String(), g.BuildStatus)
		assert.Contains(c, g.BuildErr, "context deadline exceeded")
		// Verify that a retry is scheduled by checking the builder's internal state
		b.mu.Lock()
		assert.NotNil(c, b.buildRetryTimer, "buildRetryTimer should be set after build failure")
		assert.NotNil(c, b.buildRetryAt, "buildRetryAt should be set after build failure")
		b.mu.Unlock()
	}, 3*time.Second, 100*time.Millisecond)
}

func TestBuilderRetryCancelledOnNewEval(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	// Create a mock that always fails builds
	eMock := NewExecutorMock(false)
	b := New(s, eMock, bk, "", "", "", "my-machine", false, 5*time.Second, 100*time.Millisecond, 0, 100*time.Millisecond, "")
	ctx := t.Context()

	// Create and evaluate the first generation
	generation1 := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-1"}, 0)
	_ = b.Eval(ctx, &generation1)
	eMock.evalDone <- struct{}{}
	gUUID1 := <-b.EvaluationDone

	// Start a build that will fail
	err = b.build(ctx, gUUID1)
	assert.Nil(t, err)

	// Wait for the build to fail
	select {
	case <-b.BuildDone:
	case <-time.After(2 * time.Second):
		t.Fatal("BuildDone channel did not receive a value")
	}

	// Wait for the build status to be updated
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		g, _ := b.store.GenerationGet(gUUID1)
		assert.Equal(c, store.BuildFailed.String(), g.BuildStatus)
		// Verify that a retry is scheduled
		b.mu.Lock()
		assert.NotNil(c, b.buildRetryTimer, "buildRetryTimer should be set after build failure")
		assert.NotNil(c, b.buildRetryAt, "buildRetryAt should be set after build failure")
		b.mu.Unlock()
	}, 3*time.Second, 100*time.Millisecond)

	// Now submit a new evaluation - this should cancel the retry
	generation2 := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{SelectedCommitId: "commit-2"}, 0)
	_ = b.Eval(ctx, &generation2)
	eMock.evalDone <- struct{}{}
	gUUID2 := <-b.EvaluationDone

	// Give the Eval time to cancel the retry
	time.Sleep(200 * time.Millisecond)

	// Verify that the retry was cancelled
	b.mu.Lock()
	assert.Nil(t, b.buildRetryTimer, "buildRetryTimer should be nil after new eval")
	assert.Nil(t, b.buildRetryAt, "buildRetryAt should be nil after new eval")
	b.mu.Unlock()

	// Verify that the builder is now working on the new generation
	assert.Equal(t, gUUID2, b.GenerationUuid, "builder should be working on the new generation")
}

func TestBuilderRetryRespectsAttemptsLimit(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	// Create a mock that always fails builds
	eMock := NewExecutorMock(false)
	// Set buildAttemptsLimit to 1 (meaning only 1 build attempt is allowed, no retries)
	b := New(s, eMock, bk, "", "", "", "my-machine", false, 5*time.Second, 100*time.Millisecond, 1, 100*time.Millisecond, "")
	ctx := t.Context()

	// Create and evaluate a generation with buildAttemptsLimit = 1
	generation := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{}, 1)
	_ = b.Eval(ctx, &generation)
	eMock.evalDone <- struct{}{}
	gUUID := <-b.EvaluationDone

	// Verify initial attempt number is 0 and buildAttemptsLimit is 1
	g, _ := b.store.GenerationGet(gUUID)
	assert.Equal(t, int32(0), g.AttemptNumber)
	assert.Equal(t, int32(1), g.BuildAttemptsLimit)

	// Start a build that will timeout and fail (attempt 1)
	err = b.build(ctx, gUUID)
	assert.Nil(t, err)

	// Wait for the build to fail
	select {
	case <-b.BuildDone:
	case <-time.After(2 * time.Second):
		t.Fatal("BuildDone channel did not receive a value")
	}

	// Wait for the build status to be updated
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		g, _ := b.store.GenerationGet(gUUID)
		assert.Equal(c, store.BuildFailed.String(), g.BuildStatus)
		assert.Contains(c, g.BuildErr, "context deadline exceeded")
		// After first build, attempt_number should be 1 (== limit, so NO retry)
		assert.Equal(c, int32(1), g.AttemptNumber)
	}, 2*time.Second, 100*time.Millisecond)

	// Give the retry scheduler some time to run
	time.Sleep(200 * time.Millisecond)

	// Verify that NO retry is scheduled (limit of 1 reached)
	b.mu.Lock()
	assert.Nil(t, b.buildRetryTimer, "buildRetryTimer should be nil when limit is 1")
	assert.Nil(t, b.buildRetryAt, "buildRetryAt should be nil when limit is 1")
	b.mu.Unlock()
}

// TestBuilderDoesNotRetryWhenCancelled tests that the builder does not retry
// a build when it has been cancelled.
func TestBuilderDoesNotRetryWhenCancelled(t *testing.T) {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	eMock := NewExecutorMock(false)
	// Enable retry with a LONG timer so we can check before it fires
	b := New(s, eMock, bk, "", "", "", "my-machine", false, 5*time.Second, 5*time.Second, 3, 5*time.Second, "")
	ctx, cancel := context.WithCancel(t.Context())

	// Create and evaluate a generation
	generation := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{}, 0)
	_ = b.Eval(ctx, &generation)
	eMock.evalDone <- struct{}{}
	gUUID := <-b.EvaluationDone

	// Start a build
	err = b.build(ctx, gUUID)
	assert.Nil(t, err)

	// Wait for the build to start
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.True(c, b.isBuilding.Load())
	}, 2*time.Second, 100*time.Millisecond)

	// Cancel the build context
	cancel()

	// Wait for the build to be cancelled
	select {
	case <-b.BuildDone:
	case <-time.After(2 * time.Second):
		t.Fatal("BuildDone channel did not receive a value")
	}

	// Wait for the build status to be updated to cancelled
	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		g, _ := b.store.GenerationGet(gUUID)
		assert.Equal(c, store.BuildCanceled.String(), g.BuildStatus)
		assert.Contains(c, g.BuildErr, "context canceled")
	}, 2*time.Second, 100*time.Millisecond)

	b.mu.Lock()
	retryScheduled := b.buildRetryTimer != nil || b.buildRetryAt != nil
	b.mu.Unlock()

	assert.False(t, retryScheduled, "build retry should NOT be scheduled when build is cancelled, but it was")
}

type failOnceExecutorMock struct {
	ExecutorMock
	builds *atomic.Int32
}

func (n failOnceExecutorMock) Build(ctx context.Context, drvPath string, stdout, stderr io.WriteCloser) error {
	if n.builds.Add(1) == 1 {
		return errors.New("build failure")
	}
	<-ctx.Done()
	return ctx.Err()
}

type secondBuildStartHook struct {
	uuid   string
	starts atomic.Int32
	fn     func()
}

func (h *secondBuildStartHook) Levels() []logrus.Level {
	return []logrus.Level{logrus.InfoLevel}
}

func (h *secondBuildStartHook) Fire(e *logrus.Entry) error {
	if strings.HasPrefix(e.Message, "builder: build of generation "+h.uuid) && h.starts.Add(1) == 2 {
		h.fn()
	}
	return nil
}

func newBuilderWithFailedBuild(t *testing.T, retryTimer time.Duration, beforeFailure func(*Builder)) *Builder {
	tmp := t.TempDir()
	bk := broker.New()
	bk.Start()

	s, err := store.New(bk, tmp+"/state.json", tmp+"/gcroots", 1, 1, 1, 1)
	assert.Nil(t, err)
	eMock := failOnceExecutorMock{ExecutorMock: NewExecutorMock(false), builds: &atomic.Int32{}}
	b := New(s, eMock, bk, "", "", "", "my-machine", false, time.Hour, time.Hour, 0, retryTimer, "")

	generation := s.NewGeneration("", "", "", &protobuf.GitRepositoryStatus{}, 0)
	assert.Nil(t, b.Eval(t.Context(), &generation))
	eMock.evalDone <- struct{}{}
	gUUID := <-b.EvaluationDone

	beforeFailure(b)
	b.SubmitBuild(t.Context(), gUUID)
	<-b.BuildDone
	return b
}

func TestBuilderStopStopsARetryBeingStarted(t *testing.T) {
	hooks := logrus.StandardLogger().ReplaceHooks(logrus.LevelHooks{})
	defer logrus.StandardLogger().ReplaceHooks(hooks)

	stopped := make(chan struct{})
	b := newBuilderWithFailedBuild(t, time.Millisecond, func(b *Builder) {
		logrus.AddHook(&secondBuildStartHook{uuid: b.GenerationUuid, fn: func() {
			go func() {
				b.Stop()
				close(stopped)
			}()
		}})
	})
	<-stopped

	state := b.State()
	assert.False(t, state.IsBuilding.GetValue())
	assert.Equal(t, store.BuildCanceled.String(), state.Generation.BuildStatus)
}

func TestBuilderSuspendCancelsPendingRetry(t *testing.T) {
	b := newBuilderWithFailedBuild(t, time.Hour, func(*Builder) {})
	b.buildatorWg.Wait()
	assert.NotNil(t, b.State().BuildRetryAt)

	assert.Nil(t, b.Suspend())
	assert.Nil(t, b.State().BuildRetryAt)
}
