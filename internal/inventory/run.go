// SPDX-License-Identifier: Apache-2.0

package inventory

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// save runs a tool and saves what it prints. If that is not all, why says so. The error is of this program's own files, or that
// the run is to stop.
func (s Settings) save(ctx context.Context, t tool, path string) (saved bool, why string, err error) {
	f, err := create(path)
	if err != nil {
		return false, "", err
	}
	limited, cancel := s.Limit(ctx)
	defer cancel()
	saved, why, err = s.run(limited, t, f)
	if err == nil {
		err = ctx.Err()
	}
	if err == nil && saved && !t.listed(f) {
		saved, why = false, t.name+" listed nothing"
	}
	err = finish(f, err)
	if !saved {
		err = errors.Join(err, os.Remove(path))
	}
	return saved, why, err
}

// run has a tool write to a file until it ends, prints too much or ctx is done.
func (s Settings) run(ctx context.Context, t tool, to *os.File) (whole bool, why string, err error) {
	path := s.find(t.name)
	if path == "" {
		return false, t.name + " is not in " + strings.Join(s.Tools, ", "), nil
	}
	r, w, err := os.Pipe()
	if err != nil {
		return false, "", err
	}
	defer r.Close()
	warnings, stderr, err := os.Pipe()
	if err != nil {
		w.Close()
		return false, "", err
	}
	defer warnings.Close()
	cmd := exec.Command(path, t.args...) //nolint:gosec,noctx // one of the table's, and ctx ends the whole group below
	cmd.Stdout, cmd.Dir = w, "/"
	cmd.Env = []string{"LC_ALL=C", "PATH=" + strings.Join(s.Tools, ":")}
	if t.heed {
		cmd.Stderr = stderr
	}
	// A group of its own, so that the signal for this program is not also the tool's, and all that it starts can be ended.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = cmd.Start()
	w.Close()
	stderr.Close()
	if err != nil {
		if p, is := errors.AsType[*os.PathError](err); is {
			err = p.Err
		}
		return false, fmt.Sprintf("%s could not be started: %v", t.name, err), nil
	}
	copied, exited, warned := make(chan struct{}), make(chan struct{}), make(chan bool, 1)
	var n int64
	go func() {
		n, err = io.Copy(to, io.LimitReader(r, t.most+1))
		close(copied)
	}()
	go func() {
		n, _ := io.Copy(io.Discard, warnings)
		warned <- n > 0
	}()
	kill := func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	// A tool that waits for a broken device cannot be killed before that answers. So nothing here waits for it to be gone.
	giveUp := func(why string, err error) (bool, string, error) {
		kill()
		go func() { _ = cmd.Wait() }()
		return false, t.name + why, err
	}
	const late = " did not end in time"
	select {
	case <-copied:
	case <-ctx.Done():
		// What has left the group lives on, and can hold the pipe open.
		r.Close()
		<-copied
		return giveUp(late, nil)
	}
	if err != nil || n > t.most {
		return giveUp(fmt.Sprintf(" printed more than %d MiB", t.most>>20), err)
	}
	go func() {
		// Without reaping it: until then no other group can have its number, and what it left behind can be ended safely.
		for unix.Waitid(unix.P_PID, cmd.Process.Pid, nil, unix.WEXITED|unix.WNOWAIT, nil) == unix.EINTR {
		}
		close(exited)
	}()
	select {
	case <-exited:
		kill()
	case <-ctx.Done():
		return giveUp(late, nil)
	}
	err = cmd.Wait()
	if err != nil {
		return t.gaps && cmd.ProcessState.ExitCode() == 1, fmt.Sprintf("%s ended with %v", t.name, err), nil
	}
	select {
	case wrote := <-warned:
		if wrote {
			why = t.name + " wrote on stderr"
		}
		return true, why, nil
	case <-ctx.Done():
		return false, t.name + late, nil
	}
}

// find returns the path of a program in the directories of the tools, or "".
func (s Settings) find(name string) string {
	for _, dir := range s.Tools {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return path
		}
	}
	return ""
}

// listed says whether a file has a listing, and not only blank lines or what a tool says of itself.
func (t tool) listed(f *os.File) bool {
	if t.sign == "" {
		head := make([]byte, 4096)
		n, err := f.ReadAt(head, 0)
		return err == nil || len(bytes.TrimSpace(head[:n])) > 0
	}
	all, _ := io.ReadAll(io.NewSectionReader(f, 0, t.most))
	return bytes.HasPrefix(all, []byte(t.sign)) || bytes.Contains(all, []byte("\n"+t.sign))
}
