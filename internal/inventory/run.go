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
	if err == nil && saved && silent(f) {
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
	cmd := exec.Command(path, t.args...) //nolint:gosec,noctx // one of the table's, and ctx ends the whole group below
	cmd.Stdout, cmd.Dir = w, "/"
	cmd.Env = []string{"LC_ALL=C", "PATH=" + strings.Join(s.Tools, ":")}
	// A group of its own, so that the signal for this program is not also the tool's, and all that it starts can be ended.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = cmd.Start()
	w.Close()
	if err != nil {
		if p, is := errors.AsType[*os.PathError](err); is {
			err = p.Err
		}
		return false, fmt.Sprintf("%s could not be started: %v", t.name, err), nil
	}
	copied, ended := make(chan struct{}), make(chan error, 1)
	var n int64
	go func() {
		n, err = io.Copy(to, io.LimitReader(r, t.most+1))
		close(copied)
	}()
	// A tool that waits for a broken device cannot be killed before that answers. So nothing here waits for it to be gone.
	kill := func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	const late = " did not end in time"
	select {
	case <-copied:
	case <-ctx.Done():
		kill()
		r.Close()
		<-copied
		go func() { _ = cmd.Wait() }()
		return false, t.name + late, nil
	}
	if err != nil || n > t.most {
		kill()
		go func() { _ = cmd.Wait() }()
		return false, fmt.Sprintf("%s printed more than %d MiB", t.name, t.most>>20), err
	}
	go func() { ended <- cmd.Wait() }()
	select {
	case err = <-ended:
	case <-ctx.Done():
		kill()
		return false, t.name + late, nil
	}
	if err == nil {
		return true, "", nil
	}
	return t.gaps && cmd.ProcessState.ExitCode() == 1, fmt.Sprintf("%s ended with %v", t.name, err), nil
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

// silent says whether there is nothing in a file but blank lines and comments, as dmidecode prints where there is no table.
func silent(f *os.File) bool {
	head := make([]byte, 4096)
	n, err := f.ReadAt(head, 0)
	if err == nil {
		return false // it is longer
	}
	for line := range bytes.Lines(head[:n]) {
		if line = bytes.TrimSpace(line); len(line) > 0 && line[0] != '#' {
			return false
		}
	}
	return true
}
