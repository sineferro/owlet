// SPDX-License-Identifier: Apache-2.0

package command

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sineferro/libhootl/cli/exitcode"
	"github.com/sineferro/libhootl/testing/await"
)

func TestFollow(t *testing.T) {
	dir := t.TempDir()
	port, file := filepath.Join(dir, "port"), filepath.Join(dir, "state.json")
	if err := syscall.Mkfifo(port, 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := os.OpenFile(port, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	manager := systemd(t)
	args := []string{"follow", "--port", port, "--state", file}
	io.WriteString(in, whole+`{"format":2}`+"\n")
	if got := run(t.Context(), args, io.Discard, t.Output()); got != unreadable {
		t.Error("another format gives", got)
	}
	if got := manager.heard(t); got != "READY=1." {
		t.Errorf("it says %q", got)
	}
	if b, err := os.ReadFile(file); string(b) != "{\"a\":\"1\"}\n" {
		t.Errorf("the file has %q, %v", b, err)
	}

	// It is told to stop while it reads a port that says nothing more.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	io.WriteString(in, whole)
	code := make(chan exitcode.Code, 1)
	go func() { code <- run(ctx, args, io.Discard, t.Output()) }()
	manager.ready(t)
	cancel()
	if got := await.Within(t, code, "the end of follow"); got != 0 {
		t.Error("it was told to stop, and gave", got)
	}
}

// A named pipe, which can stand in for the port, opens only when somebody writes to it.
func TestFollowStopsWhileThePortDoesNotOpen(t *testing.T) {
	port := filepath.Join(t.TempDir(), "port")
	if err := syscall.Mkfifo(port, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	args := []string{"follow", "--port", port, "--state", filepath.Join(t.TempDir(), "state.json")}
	code := make(chan exitcode.Code, 1)
	go func() { code <- run(ctx, args, io.Discard, t.Output()) }()
	if got := await.Within(t, code, "the end of follow"); got != 0 {
		t.Error("it was told to stop, and gave", got)
	}
	// This lets go whatever still waits.
	if w, err := os.OpenFile(port, os.O_RDWR, 0); err == nil {
		w.Close()
	}
}

// onWrite calls a function whenever something is written to it.
type onWrite func()

func (do onWrite) Write(b []byte) (int, error) { do(); return len(b), nil }

func TestFollowOpensThePortAgain(t *testing.T) {
	port := filepath.Join(t.TempDir(), "port")
	os.WriteFile(port, []byte(whole+"cut\n"), 0o600)
	later := onWrite(func() {
		os.Remove(port)
		os.WriteFile(port, []byte(`{"format":2}`+"\n"), 0o600)
	})
	args := []string{"follow", "--port", port, "--state", filepath.Join(t.TempDir(), "state.json")}
	if got := run(t.Context(), args, io.Discard, later); got != unreadable {
		t.Error("what the next opening says gives", got)
	}
}

// guestPort behaves like the port in a guest. Each opening returns the next entry of says and then stays silent, or ends after
// "".
type guestPort struct {
	says   [][]string
	opened int
	open   bool
	cancel context.CancelFunc // called when it is opened and has nothing left to say
}

func (p *guestPort) next() (io.ReadCloser, error) {
	if p.open {
		return nil, syscall.EBUSY // as on Linux
	}
	p.open = true
	if p.opened++; p.opened > len(p.says) {
		p.cancel()
		return &opening{port: p, closed: make(chan struct{})}, nil
	}
	return &opening{port: p, says: p.says[p.opened-1], closed: make(chan struct{})}, nil
}

type opening struct {
	port   *guestPort
	says   []string
	closed chan struct{}
	once   sync.Once
}

func (o *opening) Read(b []byte) (int, error) {
	if len(o.says) == 0 {
		<-o.closed
		return 0, os.ErrClosed
	}
	n := copy(b, o.says[0])
	if o.says = o.says[1:]; n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func (o *opening) Close() error {
	o.once.Do(func() { o.port.open = false; close(o.closed) })
	return nil
}

func TestThePortIsOpenedAgain(t *testing.T) {
	const a, b = `{"format":1,"all":{"a":"1"}}` + "\n", "\n" + `{"format":1,"all":{"b":"2"}}` + "\n"
	const cut, wrong = `{"format":1,"set":{"a"` + "\n", `{"format":1,"set":{"a":3}}` + "\n"
	for _, c := range []struct {
		name   string
		says   [][]string
		stderr int
	}{
		{"after an end", [][]string{{a, ""}, {b, ""}}, 0},
		{"while nobody has the other end", [][]string{{a, ""}, {""}, {""}, {b, ""}}, 0},
		{"after a line that cannot be read, with nothing behind it", [][]string{{a, cut}, {b, ""}}, 1},
		{"after what an earlier reader left", [][]string{{a + cut + b}, {cut + b, ""}}, 1},
		{"each time", [][]string{{a, cut}, {a, cut}, {a, cut}, {b, ""}}, 1},
		{"for another reason", [][]string{{a, cut}, {a, wrong}, {a, cut}, {b, ""}}, 2},
		{"for longer than a minute", append(slices.Repeat([][]string{{a, cut}}, int(portQuiet/portTick)+1), []string{b, ""}), 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "state.json")
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
				defer cancel()
				port := &guestPort{says: c.says, cancel: cancel}
				var stderr bytes.Buffer
				var told []string
				ready := func() error {
					b, err := os.ReadFile(file)
					told = append(told, string(b))
					return err
				}
				began := time.Now()
				err := keep(ctx, port.next, file, &stderr, ready)
				if err != nil || port.opened != len(c.says)+1 {
					t.Errorf("%v after %d openings", err, port.opened)
				}
				if rested := time.Since(began); rested != time.Duration(len(c.says))*portTick {
					t.Errorf("it rested for %v", rested)
				}
				if !slices.Equal(told, []string{"{\"a\":\"1\"}\n"}) {
					t.Errorf("it was ready with %q", told)
				}
				if b, _ := os.ReadFile(file); string(b) != "{\"b\":\"2\"}\n" {
					t.Errorf("%q", b)
				}
				said := stderr.String()
				if strings.Count(said, "cannot read") != c.stderr || strings.Count(said, "\n") != c.stderr {
					t.Errorf("it says %q", said)
				}
			})
		})
	}
}
