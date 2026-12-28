package executor

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/nlewo/comin/internal/activation"
	"github.com/nlewo/comin/internal/broker"
	"github.com/nlewo/comin/internal/deployer"
	"github.com/nlewo/comin/internal/store"
	"github.com/nlewo/comin/pkg/protobuf"
	"github.com/stretchr/testify/require"
)

func TestDarwinActivationSurvivesDaemonExit(t *testing.T) {
	const profile = "profile-7-link"
	if len(os.Args) == 6 && os.Args[2] == "--" && os.Args[3] == "--activate-fixture" {
		out := os.Args[4]
		ctx := activation.OpenDarwin(filepath.Join(out, "darwin-activation")).Context(t.Context(), os.Args[5])
		require.NoError(t, switchToConfigurationDarwin(ctx, out, profile, false, os.Stdout, os.Stderr))
		return
	}
	out := t.TempDir()
	path := func(name string) string { return filepath.Join(out, name) }
	require.NoError(t, os.WriteFile(path("activate"), []byte(`#!/bin/sh
set -e
dir=${0%/*}
if ( : >&3 ) 2>/dev/null; then exit 89; fi
printf 'starting-out\n'
printf 'starting-err\n' >&2
i=0
reported=
until [ -e "$dir/release" ]; do
  [ "$i" -lt 1000 ] && [ -d "$dir" ] || exit 90
  if [ -z "$reported" ] && [ -e "$dir/proceed" ]; then
    printf 'activation-resumed\n' >&2
    reported=yes
  fi
  sleep 0.02
  i=$((i+1))
done
printf activation-completed >&2
`), 0700))
	bk := broker.New()
	bk.Start()
	t.Cleanup(bk.Stop)
	s, err := store.New(bk, path("store.json"), path("gcroots"), 2, 2, 5, 7)
	require.NoError(t, err)
	pending := s.NewDeployment(&protobuf.Generation{Uuid: "fixture", OutPath: out}, "test", "", "", "")
	require.NoError(t, s.DeploymentStarted(pending.Uuid, "", ""))
	other := s.NewDeployment(&protobuf.Generation{Uuid: "other", OutPath: path("other")}, "test", "", "", "")
	require.NoError(t, s.DeploymentStarted(other.Uuid, "", ""))

	stdout, err := os.Create(path("daemon-stdout"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = stdout.Close() })
	stderr, err := os.Create(path("daemon-stderr"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = stderr.Close() })
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "--", "--activate-fixture", out, pending.Uuid)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = os.WriteFile(path("release"), nil, 0600)
		if cmd.ProcessState == nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			_ = cmd.Wait()
		}
	})
	require.Eventually(t, func() bool {
		outLog, _ := os.ReadFile(stdout.Name())
		errLog, _ := os.ReadFile(stderr.Name())
		return strings.Contains(string(outLog), "starting-out\n") && strings.Contains(string(errLog), "starting-err\n")
	}, 5*time.Second, 10*time.Millisecond, "waiting for live output on the correct daemon streams")
	require.NoError(t, syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL))
	require.Error(t, cmd.Wait())
	require.False(t, cmd.ProcessState.Exited(), "the daemon should have been killed")

	handoff := activation.OpenDarwin(path("darwin-activation"))
	s, err = store.New(bk, path("store.json"), path("gcroots"), 2, 2, 5, 7)
	require.NoError(t, err)
	require.NoError(t, s.LoadResuming(handoff.UUID))
	interrupted, err := s.GetDeployment(other.Uuid)
	require.NoError(t, err)
	require.Equal(t, "failed", interrupted.Status)
	events := bk.SubscribeWithFilter("activation fixture", func(e *protobuf.Event) bool {
		return e.GetLog().GetObjectUuid() == "fixture" ||
			e.GetDeploymentFinishedType().GetDeployment().GetUuid() == pending.Uuid ||
			e.GetDeploymentStartedType().GetDeployment().GetGeneration().GetUuid() == "next"
	})
	require.NoError(t, os.WriteFile(path("hook"), []byte(`#!/bin/sh
printf '%s: %s\n' "$COMIN_GENERATION" "$COMIN_STATUS" >> "${0%/*}/hook-status"
`), 0700))
	d := deployer.New(s, func(context.Context, string, string, []string, io.WriteCloser, io.WriteCloser) (bool, string, error) {
		return true, "", nil // Stop the worker after the queued deployment.
	}, interrupted, path("hook"), bk)
	d.DarwinActivation = handoff
	d.Run(t.Context())
	require.True(t, d.IsDeploying())
	require.Equal(t, pending.Uuid, d.Deployment().GetUuid())
	d.Submit(&protobuf.Generation{Uuid: "next", OutPath: path("next")}, "switch", true, "")

	nextEvent := func() *protobuf.Event {
		t.Helper()
		require.Eventually(t, func() bool { return len(events) > 0 }, 5*time.Second, 10*time.Millisecond, "waiting for a recovery event")
		return <-events
	}
	require.NotNil(t, nextEvent().GetLog().GetOpen())
	live := map[string]string{}
	for range 2 {
		line := nextEvent().GetLog().GetLine()
		live[line.GetSource()] = line.GetMsg()
	}
	require.Equal(t, map[string]string{"stdout": "starting-out", "stderr": "starting-err"}, live)
	// Ask for a fresh log line while the activation is still held.
	require.NoError(t, os.WriteFile(path("proceed"), nil, 0600))
	line := nextEvent().GetLog().GetLine()
	require.Equal(t, "stderr", line.GetSource())
	require.Equal(t, "activation-resumed", line.GetMsg())
	require.NoError(t, os.WriteFile(path("release"), nil, 0600))
	require.Equal(t, "activation-completed", nextEvent().GetLog().GetLine().GetMsg())
	require.NotNil(t, nextEvent().GetLog().GetClose())
	require.Equal(t, pending.Uuid, nextEvent().GetDeploymentFinishedType().GetDeployment().GetUuid())
	require.Eventually(t, func() bool { return len(d.DeploymentDoneCh) > 0 }, 5*time.Second, 10*time.Millisecond)
	finished := <-d.DeploymentDoneCh
	require.Equal(t, pending.Uuid, finished.Uuid)
	require.Equal(t, "done", finished.Status, finished.ErrorMsg)
	require.Equal(t, profile, finished.ProfilePath)
	require.False(t, finished.GetRestartComin().GetValue())
	require.Eventually(t, func() bool { return len(d.DeploymentDoneCh) > 0 }, 5*time.Second, 10*time.Millisecond, "waiting for queued deployment completion")
	next := <-d.DeploymentDoneCh
	require.Equal(t, "next", next.GetGeneration().GetUuid())
	require.True(t, next.GetRestartComin().GetValue())
	require.Equal(t, "next", nextEvent().GetDeploymentStartedType().GetDeployment().GetGeneration().GetUuid())
	status, err := os.ReadFile(path("hook-status"))
	require.NoError(t, err)
	require.Equal(t, "fixture: done\nnext: done\n", string(status))
}

func TestDarwinActivationReportsNonzeroExit(t *testing.T) {
	out := t.TempDir()
	script, dir := filepath.Join(out, "activate"), filepath.Join(out, "darwin-activation")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nexit 23\n"), 0700))
	ctx := activation.OpenDarwin(dir).Context(t.Context(), "exit-fixture")
	require.ErrorContains(t, activation.Run(ctx, script, "profile", io.Discard, io.Discard), `exited with status "23"`)
	handoff := activation.OpenDarwin(dir)
	profile, err := handoff.Resume(io.Discard, io.Discard)
	require.ErrorContains(t, err, `exited with status "23"`)
	require.Equal(t, "profile", profile)

	for _, record := range []string{
		"exit-fixture\nprofile\n",
		"exit-fixture\nprofile\n0",
		"other-fixture\nprofile\n0\n",
		"exit-fixture\nother-profile\n0\n",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "record"), []byte(record), 0600))
		_, err := handoff.Resume(io.Discard, io.Discard)
		require.Error(t, err, "accepted invalid receipt %q", record)
	}
}
