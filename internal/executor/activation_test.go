package executor

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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
printf 'starting-out\n'
printf 'starting-err\n' >&2
pwd -P >> "$dir/started"
i=0
wait_for() {
  until [ -e "$dir/$1" ]; do
    [ "$i" -lt 500 ] && [ -d "$dir" ] || exit 90
    sleep 0.02
    i=$((i+1))
  done
}
wait_for proceed
printf 'continuing-err\n' >&2
wait_for release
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
	require.NoError(t, s.DeploymentStarted(newer.Uuid, "", ""))
	cmd := exec.Command(os.Args[0], "-test.run=^TestDarwinActivationSurvivesDaemonExit$", "--", "--activate-fixture", out, dpl.Uuid)
	cmd.Dir = cwd
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := os.Create(filepath.Join(out, "daemon-stdout"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = stdout.Close() })
	stderr, err := os.Create(filepath.Join(out, "daemon-stderr"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = stderr.Close() })
	cmd.Stdout, cmd.Stderr = stdout, stderr
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = os.WriteFile(filepath.Join(out, "proceed"), nil, 0600)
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
	require.Eventually(t, func() bool {
		outLog, _ := os.ReadFile(stdout.Name())
		errLog, _ := os.ReadFile(stderr.Name())
		return strings.Contains(string(outLog), "starting-out\n") && strings.Contains(string(errLog), "starting-err\n")
	}, 2*time.Second, 10*time.Millisecond, "foreground activation must forward both streams before release")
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
	nextEvent := func() *protobuf.Event {
		t.Helper()
		require.Eventually(t, func() bool { return len(events) != 0 }, 2*time.Second, 10*time.Millisecond)
		return <-events
	}
	require.NotNil(t, nextEvent().GetLog().GetOpen())
	live := map[string]string{}
	for range 2 {
		line := nextEvent().GetLog().GetLine()
		live[line.GetSource()] = line.GetMsg()
	}
	require.Equal(t, map[string]string{"stdout": "starting-out", "stderr": "starting-err"}, live)
	write("proceed", "")
	line := nextEvent().GetLog().GetLine()
	require.Equal(t, "stderr", line.GetSource())
	require.Equal(t, "continuing-err", line.GetMsg())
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
	line = nextEvent().GetLog().GetLine()
	require.Equal(t, "stderr", line.GetSource())
	require.Equal(t, "activation-completed", line.GetMsg())
	require.NotNil(t, nextEvent().GetLog().GetClose())
	require.Equal(t, dpl.Uuid, nextEvent().GetDeploymentFinishedType().GetDeployment().GetUuid())
	require.Equal(t, "next", nextEvent().GetDeploymentStartedType().GetDeployment().GetGeneration().GetUuid())
	for file, want := range map[string]string{"started": cwd + "\n", "hook-fixture": "done\n"} {
		b, err := os.ReadFile(filepath.Join(out, file))
		require.NoError(t, err)
		assert.Equal(t, want, string(b), file)
	}
}

func TestDarwinActivationReportsNonzeroExit(t *testing.T) {
	out := t.TempDir()
	script := filepath.Join(out, "activate")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nexit 23\n"), 0700))
	dir := filepath.Join(out, "darwin-activation")
	ctx := activation.OpenDarwin(dir).Context(t.Context(), "exit-fixture")
	require.ErrorContains(t, activation.Run(ctx, script, "profile", io.Discard, io.Discard), `exited with status "23"`)
	profile, err := activation.OpenDarwin(dir).Resume(io.Discard, io.Discard)
	require.ErrorContains(t, err, `exited with status "23"`)
	require.Equal(t, "profile", profile)
	record := filepath.Join(dir, "record")
	header := "exit-fixture\nprofile\n"
	contents, err := os.ReadFile(record)
	require.NoError(t, err)
	require.Equal(t, header+"23\n", string(contents))
	handoff := activation.OpenDarwin(dir)
	for _, tc := range []struct{ contents, message string }{
		{header, "did not record a complete exit status"},
		{header + "0", "did not record a complete exit status"},
		{"other-fixture\nprofile\n0\n", "does not match deployment"},
		{"exit-fixture\nother-profile\n0\n", "does not match deployment"},
	} {
		require.NoError(t, os.WriteFile(record, []byte(tc.contents), 0600))
		profile, err := handoff.Resume(io.Discard, io.Discard)
		require.ErrorContains(t, err, tc.message)
		require.Equal(t, "profile", profile)
	}
	require.NoError(t, os.WriteFile(record, []byte("exit-fixture\nprofile"), 0600))
	require.Empty(t, activation.OpenDarwin(dir).UUID)
}
