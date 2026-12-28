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
	"sync"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"
)

// Darwin holds the private activation directory and its pending record at startup.
type Darwin struct {
	dir           string
	UUID, Profile string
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
		return (Darwin{h.dir, h.uuid, profile}).run(executable, stdout, stderr)
	}
	cmd := exec.Command(executable)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return cmd.Run()
}

func (d Darwin) path(name string) string { return filepath.Join(d.dir, name) }

func (d Darwin) Resume(stdout, stderr io.Writer) (string, error) {
	return d.Profile, d.run("", stdout, stderr)
}

// With an empty executable, follow the previous daemon's worker until it releases the lock.
func (d Darwin) run(executable string, stdout, stderr io.Writer) error {
	if err := os.MkdirAll(d.dir, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(d.path("lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	// Close only: unlocking would also unlock the shell's inherited descriptor.
	defer lock.Close() //nolint:errcheck
	if executable == "" {
		return d.follow(stdout, stderr, func() error { return lockExclusive(lock) })
	}
	if err := lockExclusive(lock); err != nil {
		return err
	}
	// Unlink logs instead of truncating: descendants may still hold the old files open.
	for _, name := range []string{"status", "stdout", "stderr"} {
		if err := os.Remove(d.path(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if name != "status" {
			if err := os.WriteFile(d.path(name), nil, 0600); err != nil {
				return err
			}
		}
	}
	b, _ := json.Marshal(d) // only the exported strings are written
	if err := os.WriteFile(d.path("pending.json"), b, 0600); err != nil {
		return err
	}
	// The shell holds fd 3 until it publishes the result; activate and its descendants do not inherit it.
	worker := exec.Command("/bin/sh", "-c", `exec >>"$2/stdout" 2>>"$2/stderr"
"$1" 3>&-
printf '%s\n%s\n' "$?" "$3" >"$2/status.tmp" && PATH=/bin:$PATH exec mv -f "$2/status.tmp" "$2/status"`, "comin-activate", executable, d.dir, d.UUID)
	worker.ExtraFiles = []*os.File{lock}
	worker.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return d.follow(stdout, stderr, worker.Run)
}

func lockExclusive(lock *os.File) error {
	for {
		if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != syscall.EINTR {
			return err
		}
	}
}

// Open each stream at byte zero and keep its offset across polls and the final drain.
func (d Darwin) follow(stdout, stderr io.Writer, wait func() error) error {
	done := make(chan struct{})
	var wg sync.WaitGroup
	for name, writer := range map[string]io.Writer{"stdout": stdout, "stderr": stderr} {
		wg.Go(func() {
			f, err := os.Open(d.path(name))
			if err != nil {
				logrus.Warnf("Darwin activation: cannot follow %s: %v", name, err)
				return
			}
			defer f.Close() //nolint:errcheck
			ticker := time.NewTicker(50 * time.Millisecond)
			defer ticker.Stop()
			var offset int64
			for finished := false; ; {
				// Snapshot the length: descendants may keep writing after the worker exits.
				info, err := f.Stat()
				if err != nil {
					return
				}
				if _, err := io.CopyN(writer, f, info.Size()-offset); err != nil || finished {
					return
				}
				offset = info.Size()
				select {
				case <-done:
					finished = true
				case <-ticker.C:
				}
			}
		})
	}
	err := wait()
	close(done)
	wg.Wait()
	return errors.Join(err, d.result())
}

func (d Darwin) result() error {
	b, err := os.ReadFile(d.path("status"))
	if err != nil {
		return fmt.Errorf("Darwin activation did not record an exit status: %w", err)
	}
	code, owner, _ := strings.Cut(string(b), "\n")
	if owner != d.UUID+"\n" {
		return fmt.Errorf("Darwin activation result does not match deployment %s", d.UUID)
	}
	if code != "0" {
		return fmt.Errorf("Darwin activation exited with status %q", code)
	}
	return nil
}
