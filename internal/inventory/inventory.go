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
	gaps       bool   // it ends with 1 when it leaves something out, and the rest is of use
	heed       bool   // what it writes on stderr means that it left something out
	sign       string // how a line of every listing starts
}

// maxOutput and maxDevices are also the most that roost reads of such a file.
const (
	maxOutput  = 16 << 20
	maxDevices = 256 << 20
)

// tools have the commands and the names of files that roost's guide gives.
var tools = []tool{
	// dmidecode ends with 0 even if a table is broken. lspci also warns on servers that lack nothing.
	{file: "dmidecode", name: "dmidecode", most: maxOutput, heed: true, sign: "Handle "},
	{file: "lspci-vvv", name: "lspci", args: []string{"-D", "-nn", "-vvv"}, most: maxOutput},
	{file: "lshw.json", name: "lshw", args: []string{"-json"}, most: maxOutput, heed: true},
	{file: "sys-devices", name: "find", args: []string{"/sys/devices"}, most: maxDevices, gaps: true},
}

// missing is the file that says what is not there. roost ignores it.
const missing = "missing.txt"

// How a run can end without all that it was to save.
var (
	ErrTaken   = errors.New("it is not empty, and is left as it is")
	ErrBusy    = errors.New("another inventory is being taken there")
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
	lock, err := locked(filepath.Dir(dir))
	if err != nil {
		return err
	}
	defer lock.Close()
	if _, _, err := s.has(dir); err != nil {
		return err
	}
	if s.Rotate {
		if _, _, err := s.has(dir + ".previous"); err != nil {
			return err
		}
	}
	work, err := begin(dir)
	if err != nil {
		return err
	}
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

// has says whether a directory has a result in it, and whether that is a whole one. ErrTaken is one that has something else, or
// any result without Rotate.
func (s Settings) has(dir string) (there, whole bool, err error) {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, false, nil
	} else if err != nil {
		return false, false, err
	}
	if !info.IsDir() {
		return false, false, &fs.PathError{Op: "use", Path: dir, Err: errors.New("it is a link or a file, and not a directory")}
	}
	all, err := os.ReadDir(dir)
	if err != nil {
		return false, false, err
	}
	whole = len(all) > 0
	for _, e := range all {
		known := e.Name() == missing || slices.ContainsFunc(tools, func(t tool) bool { return t.file == e.Name() })
		if !s.Rotate || !known || !e.Type().IsRegular() {
			return false, false, fmt.Errorf("%s: %w", dir, ErrTaken)
		}
		whole = whole && e.Name() != missing
	}
	return len(all) > 0, whole, nil
}

// begin makes the directory in which a run works, beside the result, and removes those of runs that were killed.
func begin(dir string) (work string, err error) {
	parent, prefix := filepath.Dir(dir), "."+filepath.Base(dir)+".unfinished-"
	all, err := os.ReadDir(parent)
	if err != nil {
		return "", err
	}
	for _, e := range all {
		if info, err := e.Info(); err == nil && e.IsDir() && strings.HasPrefix(e.Name(), prefix) && own(info) {
			if err := os.RemoveAll(filepath.Join(parent, e.Name())); err != nil {
				return "", err
			}
		}
	}
	if work, err = os.MkdirTemp(parent, prefix); err != nil {
		return "", err
	}
	// The umask can only have taken rights away from the owner.
	if err := os.Chmod(work, 0o700); err != nil { //nolint:gosec // a directory needs the x
		return "", errors.Join(err, os.RemoveAll(work))
	}
	return work, nil
}

// own says whether a file belongs to the user that the program runs as.
func own(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}

// locked locks the directory that results are in, until it is closed. One lock for a whole run keeps another from removing what
// this one works on, and from moving a result at the same moment. It leaves no file behind.
func locked(parent string) (*os.File, error) {
	f, err := os.Open(parent)
	if err != nil {
		return nil, err
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		return f, nil
	}
	f.Close()
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, fmt.Errorf("%s: %w", parent, ErrBusy)
	}
	return nil, os.NewSyscallError("flock", err)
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

// publish gives the work the name of the result, and with Rotate an earlier one the name of the previous. An earlier one that is
// not whole does not replace a previous one that is: it is removed instead.
func (s Settings) publish(work, dir string) error {
	there, whole, err := s.has(dir)
	if err != nil {
		return err
	}
	if !there {
		return place(work, dir)
	}
	previous, old := dir+".previous", work+"-old"
	_, keep, err := s.has(previous)
	if err != nil {
		return err
	}
	if keep && !whole {
		err = os.Rename(dir, old)
	} else if err = os.Rename(previous, old); err == nil || errors.Is(err, fs.ErrNotExist) {
		err = os.Rename(dir, previous)
	}
	if err != nil {
		return err
	}
	if err := place(work, dir); err != nil {
		return err
	}
	return os.RemoveAll(old)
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
