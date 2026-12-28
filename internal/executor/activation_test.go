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
	"github.com/stretchr/testify/require"
)

func TestDarwinActivationSurvivesDaemonExit(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("tests Darwin activation")
	}
	if len(os.Args) == 6 && os.Args[3] == "--activate-fixture" {
		out := os.Args[4]
		handoff := activation.Darwin(filepath.Join(out, "darwin-activation"))
		ctx := handoff.Context(t.Context(), os.Args[5])
		require.NoError(t, switchToConfigurationDarwin(ctx, out, "profile-7-link", false, os.Stdout, os.Stderr))
		return
	}
	out := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(out, name), []byte(content), 0700))
	}
	write("activate", `#!/bin/sh
set -e
cd "${0%/*}"
if ( : <&3 ) 2>/dev/null; then exit 89; fi
printf . >> started
while [ ! -e release ]; do /bin/sleep 0.02; done
echo activation-completed >&2
`)
	write("hook", `#!/bin/sh
printf '%s\n' "$COMIN_STATUS" > "${0%/*}/hook-$COMIN_GENERATION"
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
	cmd := exec.Command(os.Args[0], "-test.run=^TestDarwinActivationSurvivesDaemonExit$", "--", "--activate-fixture", out, dpl.Uuid)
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

	handoff := activation.Darwin(filepath.Join(out, "darwin-activation"))
	s = newStore()
	require.NoError(t, s.LoadResuming(handoff.PendingUUID()))
	_, last := s.LastDeployment()
	require.Equal(t, dpl.Uuid, last.Uuid)
	require.Equal(t, "running", last.Status)
	logs := bk.SubscribeWithFilter("activation fixture", func(e *protobuf.Event) bool { return e.GetLog().GetLine() != nil })
	d := deployer.New(s, func(context.Context, string, string, []string, io.WriteCloser, io.WriteCloser) (bool, string, error) {
		return false, "", nil
	}, last, filepath.Join(out, "hook"), bk)
	d.DarwinActivation = handoff
	d.Run(t.Context())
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
	require.Eventually(t, func() bool { return len(logs) != 0 }, 5*time.Second, 10*time.Millisecond)
	require.Equal(t, "activation-completed", (<-logs).GetLog().GetLine().Msg)
	for file, want := range map[string]string{"started": ".", "hook-fixture": "done\n"} {
		b, err := os.ReadFile(filepath.Join(out, file))
		require.NoError(t, err)
		require.Equal(t, want, string(b))
	}
}
