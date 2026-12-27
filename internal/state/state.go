// SPDX-License-Identifier: Apache-2.0

// Package state holds the state of a machine, as tyto reports it to the guest.
package state

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"time"
)

const format = 1

// unsaid stands for the format of a line that has none, or one that is not a number.
const unsaid = math.MinInt

// maxLine is owlet's own limit, because the format has none. It applies to a line, and also to all keys and values together,
// because one line has to hold them.
const maxLine = 16 << 20

// Machine is what is known about a machine: values under the keys of tyto's model, which this package does not interpret, and the
// facts beside them, whose keys are never a value's. A value may be empty.
type Machine map[string]string

// message is a line of the port.
type message struct {
	// The number of the format, in every line. Owlet refuses any number but this one.
	Format int `json:"format"`
	// The whole state: a text for each key. It replaces everything sent before.
	All map[string]*string `json:"all"`
	// The keys that changed since the line before, in a line without `all`. A key that is gone has null.
	Set map[string]*string `json:"set"`
	// What is fixed about the machine and not part of its state, such as the PCI address of a part: all of it in a line with
	// `all`, and otherwise the keys that changed. A key that is gone has null.
	Facts map[string]*string `json:"facts"`
}

// Errors in what the simulator sends.
var (
	ErrFormat = errors.New("the simulator uses a different state format")
	ErrPort   = errors.New("cannot read what the simulator sent")
)

// ReadPort reads a port until it ends, and passes on the machine after each message, starting with the first whole state.
// Anything before that may be left over from an earlier reader, such as the end of a line. A complete line that cannot be read is
// an error at once, because nobody knows when the next one will arrive. A line that is cut off by the end of the port is ignored.
func ReadPort(port io.Reader, changed func(Machine) error) error {
	var m Machine
	lines := bufio.NewScanner(port)
	lines.Buffer(nil, maxLine)
	lines.Split(func(data []byte, atEnd bool) (int, []byte, error) {
		if atEnd && bytes.IndexByte(data, '\n') < 0 {
			return len(data), nil, nil
		}
		return bufio.ScanLines(data, atEnd)
	})
	for lines.Scan() {
		if len(lines.Bytes()) == 0 {
			continue
		}
		got := message{Format: unsaid}
		err := json.Unmarshal(lines.Bytes(), &got)
		_, rest := errors.AsType[*json.SyntaxError](err)
		if rest {
			err = errors.New("a line is not JSON")
		} else if err != nil { // its own message names Go types and quotes the line
			err = errors.New("a line has a value of the wrong type")
		}
		switch {
		case got.Format != unsaid && got.Format != format:
			return fmt.Errorf("%w: %d, but owlet reads %d", ErrFormat, got.Format, format)
		case err == nil && got.Format == unsaid:
			err = errors.New("a line has no format number")
		}
		switch {
		case err == nil && got.All != nil:
			m = Machine{}
			m.set(got.All)
			m.set(got.Facts)
		case m == nil && (err == nil || rest):
			continue
		case err != nil:
			return fmt.Errorf("%w: %w", ErrPort, err)
		case got.Set == nil && got.Facts == nil:
			continue
		default:
			m.set(got.Set)
			m.set(got.Facts)
		}
		if m.size() > maxLine {
			return fmt.Errorf("%w: the state is too large", ErrPort)
		}
		if err := changed(m); err != nil {
			return err
		}
	}
	if errors.Is(lines.Err(), bufio.ErrTooLong) {
		return fmt.Errorf("%w: a line is too long", ErrPort)
	}
	return lines.Err()
}

// set applies changes to the machine. A nil value removes the key.
func (m Machine) set(now map[string]*string) {
	for key, value := range now {
		if value == nil {
			delete(m, key)
		} else {
			m[key] = *value
		}
	}
}

func (m Machine) size() (n int) {
	for key, value := range m {
		n += len(key) + len(value)
	}
	return n
}

// Write replaces a file with the state of the machine. A reader gets either the old state or the new one, never a mix.
func (m Machine) Write(path string) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return Replace(path, append(b, '\n'))
}

// Replace replaces the file at path as a whole, readable for every user. Each path can have only one writer, because the
// temporary file has a fixed name, so that the next run overwrites what a killed program left behind.
func Replace(path string, data []byte) error {
	f, err := os.Create(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".new"))
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Chmod(0o644), later(f, path), f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name()) // it may be what filled the disk
	}
	return err
}

// later gives f a later modification time than the file at path. Some readers detect a change only by time and size, and two
// files that are written in quick succession can have the same time.
func later(f *os.File, path string) error {
	old, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	now, err := f.Stat()
	if err != nil || now.ModTime().After(old.ModTime()) {
		return err
	}
	return os.Chtimes(f.Name(), time.Time{}, old.ModTime().Add(1))
}
