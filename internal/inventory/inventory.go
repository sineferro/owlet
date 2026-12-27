// SPDX-License-Identifier: Apache-2.0

// Package inventory saves what the operating system of a server lists about its hardware, by the usual tools, for roost's
// "capture sanitize" to read. What it saves is raw: it holds serial numbers. So its messages never quote what a tool printed,
// on stderr either.
package inventory

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// tool is a program, and the file for what it prints.
type tool struct {
	file, name string
	args       []string
	most       int64
	gaps       bool // it ends with 1 when it leaves something out, and the rest is of use
}

// maxOutput and maxDevices are also the most that roost reads of such a file.
const (
	maxOutput  = 16 << 20
	maxDevices = 256 << 20
)

// tools have the commands and the names of files that roost's guide gives.
var tools = []tool{
	{"dmidecode", "dmidecode", nil, maxOutput, false},
	{"lspci-vvv", "lspci", []string{"-D", "-nn", "-vvv"}, maxOutput, false},
	{"lshw.json", "lshw", []string{"-json"}, maxOutput, false},
	{"sys-devices", "find", []string{"/sys/devices"}, maxDevices, true},
}

// missing is the file that says what is not there. roost ignores it.
const missing = "missing.txt"

// How a run can end without all that it was to save.
var (
	ErrTaken   = errors.New("it is not empty, and is left as it is")
	ErrSome    = errors.New("incomplete")
	ErrNothing = errors.New("nothing could be listed, so there is no result")
)

// Settings are what a run is to do.
type Settings struct {
	Dir    string   // the result
	Rotate bool     // keep a result that is there as Dir.previous
	Tools  []string // the directories to look for the tools in
	Limit  func(context.Context) (context.Context, context.CancelFunc)
	Warn   func(string)
}

// Take runs every tool, one after the other, and saves what they print. Dir appears when all have ended.
func Take(ctx context.Context, s Settings) (err error) {
	dir, err := filepath.Abs(s.Dir)
	if err != nil {
		return err
	}
	if _, err := s.has(dir); err != nil {
		return err
	}
	if s.Rotate {
		if _, err := s.has(dir + ".previous"); err != nil {
			return err
		}
	}
	work, lock, err := begin(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	defer func() { err = errors.Join(err, os.RemoveAll(work)) }()

	var amiss []string
	got := 0
	for _, t := range tools {
		saved, why, err := s.save(ctx, t, filepath.Join(work, t.file))
		if err != nil {
			return err
		}
		if saved {
			got++
		}
		switch {
		case why == "":
			continue
		case saved:
			why = t.file + " may lack something: " + why
		default:
			why = "no " + t.file + ": " + why
		}
		s.Warn(why)
		amiss = append(amiss, why+"\n")
	}
	if got == 0 {
		return ErrNothing
	}
	if len(amiss) > 0 {
		f, err := create(filepath.Join(work, missing))
		if err != nil {
			return err
		}
		_, err = f.WriteString(strings.Join(amiss, ""))
		if err := finish(f, err); err != nil {
			return err
		}
	}
	if err := s.publish(work, dir); err != nil {
		return err
	}
	if len(amiss) > 0 {
		return fmt.Errorf("%w: %d of %d listings are missing or may lack something", ErrSome, len(amiss), len(tools))
	}
	return nil
}

// has says whether a directory has a result in it. ErrTaken is one that has something else, or any result without Rotate.
func (s Settings) has(dir string) (bool, error) {
	all, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	for _, e := range all {
		known := e.Name() == missing || slices.ContainsFunc(tools, func(t tool) bool { return t.file == e.Name() })
		if !s.Rotate || !known {
			return false, fmt.Errorf("%s: %w", dir, ErrTaken)
		}
	}
	return len(all) > 0, nil
}

// begin makes the directory in which a run works, beside the result, and removes those of runs that were killed. A run at work
// has a lock on its own.
func begin(dir string) (work string, lock *os.File, err error) {
	parent, prefix := filepath.Dir(dir), "."+filepath.Base(dir)+".unfinished-"
	all, err := os.ReadDir(parent)
	if err != nil {
		return "", nil, err
	}
	for _, e := range all {
		if info, err := e.Info(); err == nil && e.IsDir() && strings.HasPrefix(e.Name(), prefix) && own(info) {
			left := filepath.Join(parent, e.Name())
			if f, err := locked(left); err == nil {
				err = os.RemoveAll(left)
				f.Close()
				if err != nil {
					return "", nil, err
				}
			}
		}
	}
	if work, err = os.MkdirTemp(parent, prefix); err != nil {
		return "", nil, err
	}
	// The umask can only have taken rights away from the owner.
	if err = os.Chmod(work, 0o700); err == nil { //nolint:gosec // a directory needs the x
		lock, err = locked(work)
	}
	if err != nil {
		return "", nil, errors.Join(err, os.RemoveAll(work))
	}
	return work, lock, nil
}

// own says whether a file belongs to the user that the program runs as.
func own(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}

// locked opens a directory that no other process has locked, and locks it until it is closed.
func locked(dir string) (*os.File, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// create makes a file that only its owner can read, whatever the umask.
func create(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// finish closes a file that was written with this error. It is on the disk then, so that a result which is there after a power
// failure is whole.
func finish(f *os.File, err error) error {
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// publish gives the work the name of the result, and with Rotate an earlier one the name of the previous.
func (s Settings) publish(work, dir string) error {
	there, err := s.has(dir)
	if err != nil {
		return err
	}
	if there {
		previous, old := dir+".previous", work+"-old"
		if err := os.Rename(previous, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.Rename(dir, previous); err != nil {
			return err
		}
		if err := place(work, dir); err != nil {
			return err
		}
		return os.RemoveAll(old)
	}
	return place(work, dir)
}

// place is a rename. os.Rename refuses any directory that is there, and the kernel only one with something in it.
func place(work, dir string) error {
	err := syscall.Rename(work, dir)
	if errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.EEXIST) {
		return fmt.Errorf("%s: %w", dir, ErrTaken)
	} else if err != nil {
		return &os.LinkError{Op: "rename", Old: work, New: dir, Err: err}
	}
	return nil
}
