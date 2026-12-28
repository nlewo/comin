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

// Darwin is the private activation directory under Comin's state directory.
type Darwin string

type pending struct{ UUID, Profile, Boot string }
type runnerKey struct{}

func (d Darwin) Context(ctx context.Context, uuid string) context.Context {
	if d == "" {
		return ctx
	}
	return context.WithValue(ctx, runnerKey{}, func(cmd *exec.Cmd, profile string) error {
		return d.start(cmd, pending{uuid, profile, bootID()})
	})
}

func Run(ctx context.Context, cmd *exec.Cmd, profile string) error {
	if run, ok := ctx.Value(runnerKey{}).(func(*exec.Cmd, string) error); ok {
		return run(cmd, profile)
	}
	return cmd.Run()
}

func (d Darwin) path(name string) string { return filepath.Join(string(d), name) }

func (d Darwin) pending() (p pending) {
	if d != "" {
		if b, err := os.ReadFile(d.path("pending.json")); err == nil && json.Unmarshal(b, &p) == nil {
			return p
		}
	}
	return pending{}
}

func (d Darwin) PendingUUID() string { return d.pending().UUID }

func (d Darwin) lock() (*os.File, error) {
	f, err := os.OpenFile(d.path("lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		switch err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err {
		case nil:
			return f, nil
		case syscall.EINTR:
			continue
		default:
			_ = f.Close()
			return nil, err
		}
	}
}

func bootID() string {
	b, _ := exec.Command("/usr/sbin/sysctl", "-n", "kern.bootsessionuuid").Output()
	return strings.TrimSpace(string(b))
}

func (d Darwin) start(cmd *exec.Cmd, p pending) error {
	if err := os.MkdirAll(string(d), 0700); err != nil {
		return err
	}
	lock, err := d.lock()
	if err != nil {
		return err
	}
	// Close only: unlocking would also unlock the shell's inherited descriptor.
	defer lock.Close() //nolint:errcheck
	for _, name := range []string{"status", "output"} {
		if err := os.Remove(d.path(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	b, _ := json.Marshal(p) // pending contains only strings
	if err := os.WriteFile(d.path("pending.json"), b, 0600); err != nil {
		return err
	}
	// The shell holds fd 3 until it publishes the result; activate and its descendants do not inherit it.
	worker := exec.Command("/bin/sh", "-c", `exec >output 2>&1
"$1" 3>&-
printf '%s\n' "$?" > status.tmp && exec /bin/mv -f status.tmp status`, "comin-activate", cmd.Path)
	worker.Dir, worker.ExtraFiles = string(d), []*os.File{lock}
	worker.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return errors.Join(worker.Run(), d.result(cmd.Stdout))
}

func (d Darwin) Resume(uuid string, stdout io.Writer) (string, error) {
	lock, err := d.lock()
	if err != nil {
		return "", err
	}
	defer lock.Close() //nolint:errcheck
	p := d.pending()
	if p.UUID != uuid {
		return "", fmt.Errorf("Darwin activation does not match deployment %s", uuid)
	}
	result := d.result(stdout)
	if p.Boot == "" || p.Boot != bootID() {
		return p.Profile, errors.New("cannot recover Darwin activation across a reboot or without a boot session ID")
	}
	return p.Profile, result
}

func (d Darwin) result(stdout io.Writer) error {
	if f, err := os.Open(d.path("output")); err == nil {
		_, _ = io.Copy(stdout, f)
		_ = f.Close()
	}
	b, err := os.ReadFile(d.path("status"))
	if err != nil {
		return fmt.Errorf("Darwin activation did not record an exit status: %w", err)
	}
	if string(b) != "0\n" {
		return fmt.Errorf("Darwin activation exited with status %q", strings.TrimSpace(string(b)))
	}
	return nil
}
