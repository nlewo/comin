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
	if fields := strings.SplitN(string(b), "\n", 3); len(fields) == 3 {
		return Darwin{dir: dir, UUID: fields[0], profile: fields[1]}
	}
	return Darwin{dir: dir}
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
	var logs [2]*os.File
	for i, name := range []string{"stdout", "stderr"} {
		// Old descendants may still write to the unlinked files; O_EXCL catches failed removal.
		_ = os.Remove(d.path(name))
		logs[i], err = os.OpenFile(d.path(name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return nil, err
		}
		defer logs[i].Close() //nolint:errcheck
	}
	if err := record.Truncate(0); err != nil {
		return nil, err
	}
	if _, err := record.WriteString(d.header()); err != nil {
		return nil, err
	}
	cmd := exec.Command("/bin/sh", "-c", `"$0" 3>&-; printf '%s\n' "$?" >&3`, executable)
	cmd.Stdout, cmd.Stderr = logs[0], logs[1]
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
	out, _ := os.Open(d.path("stdout"))
	errOut, _ := os.Open(d.path("stderr"))
	defer out.Close()    //nolint:errcheck
	defer errOut.Close() //nolint:errcheck
	for {
		err := flock(record, syscall.LOCK_SH|syscall.LOCK_NB)
		if err != nil && err != syscall.EWOULDBLOCK {
			return fmt.Errorf("lock Darwin activation record: %w", err)
		}
		drain(stdout, out)
		drain(stderr, errOut)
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
	code, rest, complete := strings.Cut(result, "\n")
	if !complete || code == "" || rest != "" {
		return fmt.Errorf("Darwin activation did not record a complete exit status for %s", d.UUID)
	}
	return fmt.Errorf("Darwin activation exited with status %q", code)
}

// Snapshot the length so even the last drain cannot chase descendant output.
func drain(dst io.Writer, file *os.File) {
	st, statErr := file.Stat()
	if offset, err := file.Seek(0, io.SeekCurrent); statErr == nil && err == nil && st.Size() > offset {
		if _, err := io.CopyN(dst, file, st.Size()-offset); err != nil {
			_ = file.Close()
		}
	}
}
