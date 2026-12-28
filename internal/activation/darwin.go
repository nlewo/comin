// Package activation handles the Darwin system activation that can outlive Comin.
package activation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Darwin holds the private activation directory and its pending record at startup.
type Darwin struct {
	dir                 string
	UUID, Profile, Boot string
}

type handoff struct{ dir, uuid string }
type handoffKey struct{}

func OpenDarwin(dir string) Darwin {
	d := Darwin{dir: dir}
	if b, err := os.ReadFile(d.path("pending.json")); err == nil && json.Unmarshal(b, &d) != nil {
		return Darwin{dir: dir}
	}
	return d
}

func (d Darwin) Context(ctx context.Context, uuid string) context.Context {
	if d.dir == "" {
		return ctx
	}
	return context.WithValue(ctx, handoffKey{}, handoff{d.dir, uuid})
}

func Run(ctx context.Context, executable, profile string, stdout, stderr io.Writer) error {
	if h, ok := ctx.Value(handoffKey{}).(handoff); ok {
		return (Darwin{h.dir, h.uuid, profile, bootID()}).run(executable, stdout)
	}
	cmd := exec.Command(executable)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return cmd.Run()
}

func (d Darwin) path(name string) string { return filepath.Join(d.dir, name) }

func bootID() string {
	b, _ := exec.Command("/usr/sbin/sysctl", "-n", "kern.bootsessionuuid").Output()
	return strings.TrimSpace(string(b))
}

func (d Darwin) Resume(stdout io.Writer) (string, error) { return d.Profile, d.run("", stdout) }

// With an empty executable, only collect the result from the previous daemon's worker.
func (d Darwin) run(executable string, stdout io.Writer) error {
	if err := os.MkdirAll(d.dir, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(d.path("lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	// Close only: unlocking would also unlock the shell's inherited descriptor.
	defer lock.Close() //nolint:errcheck
	for {
		err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		return err
	}
	if executable == "" {
		if d.Boot == "" || d.Boot != bootID() {
			err = errors.New("cannot recover Darwin activation across a reboot or without a boot session ID")
		}
		return errors.Join(err, d.result(stdout))
	}

	for _, name := range []string{"status", "output"} {
		if err := os.Remove(d.path(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	b, _ := json.Marshal(d) // only the three exported strings are written
	if err := os.WriteFile(d.path("pending.json"), b, 0600); err != nil {
		return err
	}
	// The shell holds fd 3 until it publishes the result; activate and its descendants do not inherit it.
	worker := exec.Command("/bin/sh", "-c", `exec >"$2/output" 2>&1
"$1" 3>&-
printf '%s\n%s\n' "$?" "$3" >"$2/status.tmp" && exec /bin/mv -f "$2/status.tmp" "$2/status"`, "comin-activate", executable, d.dir, d.UUID)
	worker.ExtraFiles = []*os.File{lock}
	worker.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return errors.Join(worker.Run(), d.result(stdout))
}

func (d Darwin) result(stdout io.Writer) error {
	b, err := os.ReadFile(d.path("status"))
	code, owner, _ := strings.Cut(string(b), "\n")
	if err == nil && owner != d.UUID+"\n" {
		return fmt.Errorf("Darwin activation result does not match deployment %s", d.UUID)
	}
	if f, err := os.Open(d.path("output")); err == nil {
		_, _ = io.Copy(stdout, f)
		_ = f.Close()
	}
	if err != nil {
		return fmt.Errorf("Darwin activation did not record an exit status: %w", err)
	}
	if code != "0" {
		return fmt.Errorf("Darwin activation exited with status %q", code)
	}
	return nil
}
