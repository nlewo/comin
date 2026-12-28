// Package activation handles Darwin system activation that can outlive Comin.
package activation

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Darwin holds the private activation directory and the pending deployment at startup.
type Darwin struct {
	dir, profile string
	UUID         string
}

type handoffKey struct{}

func OpenDarwin(dir string) Darwin {
	b, _ := os.ReadFile(filepath.Join(dir, "record"))
	uuid, rest, _ := strings.Cut(string(b), "\n")
	profile, _, complete := strings.Cut(rest, "\n")
	if !complete {
		return Darwin{dir: dir}
	}
	return Darwin{dir: dir, profile: profile, UUID: uuid}
}

func (d Darwin) Context(ctx context.Context, uuid string) context.Context {
	if d.dir == "" {
		return ctx
	}
	d.UUID = uuid
	return context.WithValue(ctx, handoffKey{}, d)
}

func Run(ctx context.Context, executable, profile string, stdout, stderr io.Writer) error {
	d, ok := ctx.Value(handoffKey{}).(Darwin)
	if !ok {
		cmd := exec.Command(executable)
		cmd.Stdout, cmd.Stderr = stdout, stderr
		return cmd.Run()
	}
	d.profile = profile
	cmd, err := d.start(executable)
	if err != nil {
		return err
	}
	defer cmd.Wait() //nolint:errcheck // The record carries the activation's exit status.
	return d.follow(stdout, stderr)
}

func (d Darwin) path(name string) string { return filepath.Join(d.dir, name) }
func (d Darwin) header() string          { return d.UUID + "\n" + d.profile + "\n" }

func (d Darwin) start(executable string) (*exec.Cmd, error) {
	if err := os.MkdirAll(d.dir, 0700); err != nil {
		return nil, err
	}
	record, err := os.OpenFile(d.path("record"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}
	// Close, never unlock explicitly: the worker inherits this open file description.
	defer record.Close() //nolint:errcheck
	if err := flock(record, syscall.LOCK_EX); err != nil {
		return nil, err
	}
	for _, name := range []string{"stdout", "stderr"} {
		// Unlink rather than truncate: old descendants may still write to their files.
		if err := os.Remove(d.path(name)); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err := os.WriteFile(d.path(name), nil, 0600); err != nil {
			return nil, err
		}
	}
	if err := record.Truncate(0); err != nil {
		return nil, err
	}
	if _, err := record.WriteString(d.header()); err != nil {
		return nil, err
	}
	cmd := exec.Command("/bin/sh", "-c", `exec >>"$2/stdout" 2>>"$2/stderr"
"$1" 3>&-
printf '%s\n' "$?" >&3`, "comin-activate", executable, d.dir)
	cmd.ExtraFiles = []*os.File{record}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, cmd.Start()
}

func flock(file *os.File, flags int) error {
	for {
		if err := syscall.Flock(int(file.Fd()), flags); err != syscall.EINTR {
			return err
		}
	}
}

func (d Darwin) Resume(stdout, stderr io.Writer) (string, error) {
	return d.profile, d.follow(stdout, stderr)
}

func (d Darwin) follow(stdout, stderr io.Writer) error {
	record, err := os.Open(d.path("record"))
	if err != nil {
		return err
	}
	defer record.Close() //nolint:errcheck
	tails := map[*os.File]io.Writer{}
	for name, dst := range map[string]io.Writer{"stdout": stdout, "stderr": stderr} {
		if file, err := os.Open(d.path(name)); err == nil {
			defer file.Close() //nolint:errcheck
			tails[file] = dst
		}
	}
	for {
		err := flock(record, syscall.LOCK_SH|syscall.LOCK_NB)
		if err != nil && err != syscall.EWOULDBLOCK {
			return fmt.Errorf("lock Darwin activation record: %w", err)
		}
		for file, dst := range tails {
			// Snapshot the length: even the last drain must not chase descendants.
			offset, seekErr := file.Seek(0, io.SeekCurrent)
			if st, err := file.Stat(); seekErr == nil && err == nil && st.Size() > offset {
				if _, err := io.CopyN(dst, file, st.Size()-offset); err != nil {
					delete(tails, file)
				}
			}
		}
		if err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	b, err := io.ReadAll(record)
	if err != nil {
		return err
	}
	result, matches := strings.CutPrefix(string(b), d.header())
	if !matches || d.UUID == "" {
		return fmt.Errorf("Darwin activation record does not match deployment %s", d.UUID)
	}
	if result == "0\n" {
		return nil
	}
	if code, rest, complete := strings.Cut(result, "\n"); complete && code != "" && rest == "" {
		return fmt.Errorf("Darwin activation exited with status %q", code)
	}
	return fmt.Errorf("Darwin activation did not record a complete exit status for %s", d.UUID)
}
