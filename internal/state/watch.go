// SPDX-License-Identifier: Apache-2.0

package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
)

var (
	// ErrFile is a file that does not contain a state.
	ErrFile = errors.New("not a machine's state")
	errGone = fmt.Errorf("the directory of the state file is gone: %w", fs.ErrNotExist)
)

// Watch passes on the machine in a file, now and each time that the file is replaced, until ctx is done. If the file does not
// exist yet, it waits for it.
func Watch(ctx context.Context, path string, changed func(Machine) error) error {
	path, err := filepath.Abs(path) // for a path without a directory, fsnotify reports another name
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()
	if err := w.Add(dir); err != nil {
		return &fs.PathError{Op: "watch", Path: dir, Err: err}
	}
	for {
		m, err := read(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return fmt.Errorf("%s: %w", path, err)
		default:
			if err := changed(m); err != nil {
				return err
			}
		}
		if err := replaced(ctx, w, path, dir); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}

func read(path string) (Machine, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var all map[string]*string
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFile, err)
	}
	if all == nil {
		return nil, ErrFile
	}
	m := Machine{}
	m.set(all)
	return m, nil
}

func replaced(ctx context.Context, w *fsnotify.Watcher, path, dir string) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-w.Errors:
			if errors.Is(err, fsnotify.ErrEventOverflow) {
				return nil // one of the lost events may have been for this file
			}
			return err
		case e := <-w.Events:
			switch {
			case filepath.Clean(e.Name) == path && e.Has(fsnotify.Create):
				return nil
			case e.Name == dir && (e.Has(fsnotify.Remove) || e.Has(fsnotify.Rename)):
				return fmt.Errorf("%s: %w", dir, errGone)
			}
		}
	}
}
