package executor

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/nlewo/comin/internal/activation"
	"github.com/nlewo/comin/internal/broker"
	"github.com/nlewo/comin/internal/deployer"
	"github.com/nlewo/comin/internal/store"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDarwinActivationSurvivesDaemonExit(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("tests Darwin activation")
	}
	if len(os.Args) == 6 && os.Args[3] == "--activate-fixture" {
		out := os.Args[4]
		handoff := activation.OpenDarwin(filepath.Join(out, "darwin-activation"))
		ctx := handoff.Context(t.Context(), os.Args[5])
		require.NoError(t, switchToConfigurationDarwin(ctx, out, "profile-7-link", false, os.Stdout, os.Stderr))
		return
	}
	out := filepath.Join(t.TempDir(), "activation fixture")
	require.NoError(t, os.Mkdir(out, 0700))
	cwd, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	write := func(name, content string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(out, name), []byte(content), 0700))
	}
	write("activate", `#!/bin/sh
set -e
dir=${0%/*}
if ( : <&3 ) 2>/dev/null; then exit 89; fi
pwd -P >> "$dir/started"
i=0
until [ -e "$dir/release" ]; do
  [ "$i" -lt 500 ] && [ -d "$dir" ] || exit 90
  /bin/sleep 0.02
  i=$((i+1))
done
printf activation-completed >&2
`)
	bk := broker.New()
	bk.Start()
	t.Cleanup(bk.Stop)
	newStore := func() *store.Store {
		s, err := store.New(bk, filepath.Join(out, "store.json"), filepath.Join(out, "gcroots"), 2, 2, 5, 7)
		require.NoError(t, err)
		return s
	}
	s := newStore()
	dpl := s.NewDeployment(&protobuf.Generation{Uuid: "fixture", OutPath: out}, "test", "", "", "")
	require.NoError(t, s.DeploymentStarted(dpl.Uuid, "", ""))
	// The handoff UUID need not be the most recent by wall clock time.
	newer := s.NewDeployment(&protobuf.Generation{Uuid: "newer", OutPath: "/newer"}, "test", "", "", "")
	cmd := exec.Command(os.Args[0], "-test.run=^TestDarwinActivationSurvivesDaemonExit$", "--", "--activate-fixture", out, dpl.Uuid)
	cmd.Dir = cwd
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = os.WriteFile(filepath.Join(out, "release"), nil, 0600)
		if cmd.ProcessState == nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			_ = cmd.Wait()
		}
	})
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(out, "started"))
		return err == nil
	}, 5*time.Second, 10*time.Millisecond)
	require.NoError(t, syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL))
	_ = cmd.Wait()

	handoff := activation.OpenDarwin(filepath.Join(out, "darwin-activation"))
	s = newStore()
	require.NoError(t, s.LoadResuming(handoff.UUID))
	_, last := s.LastDeployment()
	require.Equal(t, newer.Uuid, last.Uuid)
	require.Equal(t, "failed", last.Status)
	events := bk.SubscribeWithFilter("activation fixture", func(e *protobuf.Event) bool {
		return e.GetLog().GetObjectUuid() == "fixture" ||
			e.GetDeploymentFinishedType().GetDeployment().GetUuid() == dpl.Uuid ||
			e.GetDeploymentStartedType().GetDeployment().GetGeneration().GetUuid() == "next"
	})
	write("hook", `#!/bin/sh
printf '%s\n' "$COMIN_STATUS" > "${0%/*}/hook-$COMIN_GENERATION"
`)
	d := deployer.New(s, func(context.Context, string, string, []string, io.WriteCloser, io.WriteCloser) (bool, string, error) {
		return false, "", nil
	}, last, filepath.Join(out, "hook"), bk)
	d.DarwinActivation = handoff
	maxProcs := runtime.GOMAXPROCS(1)
	d.Run(t.Context())
	isDeploying, resumed := d.IsDeploying(), d.Deployment()
	runtime.GOMAXPROCS(maxProcs)
	require.True(t, isDeploying, "recovery must be visible when Run returns")
	require.Equal(t, dpl.Uuid, resumed.Uuid)
	d.Submit(&protobuf.Generation{Uuid: "next", OutPath: "/next"}, "test", true, "")
	require.Never(t, func() bool { return len(d.DeploymentDoneCh) != 0 }, 150*time.Millisecond, 10*time.Millisecond)
	write("release", "")
	done := func() *protobuf.Deployment {
		t.Helper()
		require.Eventually(t, func() bool { return len(d.DeploymentDoneCh) != 0 }, 5*time.Second, 10*time.Millisecond)
		return <-d.DeploymentDoneCh
	}
	finished := done()
	require.Equal(t, dpl.Uuid, finished.Uuid)
	require.Equal(t, "done", finished.Status, finished.ErrorMsg)
	require.Equal(t, "profile-7-link", finished.ProfilePath)
	require.False(t, finished.RestartComin.GetValue())
	require.Equal(t, "next", done().Generation.Uuid)
	require.Eventually(t, func() bool { return len(events) == 5 }, 5*time.Second, 10*time.Millisecond)
	require.NotNil(t, (<-events).GetLog().GetOpen())
	require.Equal(t, "activation-completed", (<-events).GetLog().GetLine().GetMsg())
	require.NotNil(t, (<-events).GetLog().GetClose())
	require.Equal(t, dpl.Uuid, (<-events).GetDeploymentFinishedType().GetDeployment().GetUuid())
	require.Equal(t, "next", (<-events).GetDeploymentStartedType().GetDeployment().GetGeneration().GetUuid())
	for file, want := range map[string]string{"started": cwd + "\n", "hook-fixture": "done\n"} {
		b, err := os.ReadFile(filepath.Join(out, file))
		require.NoError(t, err)
		assert.Equal(t, want, string(b), file)
	}
}

func TestDarwinActivationReportsNonzeroExit(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("tests Darwin activation")
	}
	out := t.TempDir()
	script := filepath.Join(out, "activate")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nexit 23\n"), 0700))
	dir := filepath.Join(out, "darwin-activation")
	ctx := activation.OpenDarwin(dir).Context(t.Context(), "exit-fixture")
	require.ErrorContains(t, activation.Run(ctx, script, "profile", io.Discard, io.Discard), `exited with status "23"`)
	profile, err := activation.OpenDarwin(dir).Resume(io.Discard)
	require.ErrorContains(t, err, `exited with status "23"`)
	require.Equal(t, "profile", profile)
}
