// SPDX-License-Identifier: Apache-2.0

package command

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sineferro/owlet/internal/program"
)

// systemd listens like systemd does. It returns a function that says what it has been told so far, without waiting.
func systemd(t *testing.T) func() string {
	socket := filepath.Join(t.TempDir(), "notify")
	c, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: socket, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	t.Setenv("NOTIFY_SOCKET", socket)
	return func() (all string) {
		if _, err := c.WriteTo([]byte("."), c.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		for !strings.HasSuffix(all, ".") {
			b := make([]byte, 100)
			n, err := c.Read(b)
			if err != nil {
				t.Fatal(err)
			}
			all += string(b[:n])
		}
		return all
	}
}

// whole returns a line of the port that has a whole state.
const whole = `{"format":1,"all":{"a":"1"}}` + "\n"

// run runs a command line.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) program.Code {
	return program.Run(ctx, New(), args, stdout, stderr)
}

func TestExitCodes(t *testing.T) {
	dir := t.TempDir()
	port, tray := filepath.Join(dir, "port"), "mokka --gpus ../mokka/testdata/gpus.yaml --dir "+dir
	os.WriteFile(port, nil, 0o600)
	os.WriteFile(filepath.Join(dir, "list.json"), []byte("[]"), 0o600)
	os.WriteFile(filepath.Join(dir, "state.port"), []byte(whole), 0o600)
	os.MkdirAll(filepath.Join(dir, "taken", "config.yaml", "x"), 0o700)
	os.WriteFile(filepath.Join(dir, "state.json"), []byte("{}"), 0o600)
	for _, c := range []struct {
		args string
		code program.Code
		says string
	}{
		{"wait --port .", 0, ""},
		{"wait --port /nowhere/port", 1, "directory. In a tyto guest, turn on state-port"},
		{"wait --port " + port + "/x", 2, "not a directory"},
		{"follow --port /nowhere/port", 2, "directory. In a tyto guest, turn on state-port"},
		{"follow --state /nowhere/state.json --port " + dir + "/state.port", 2, "/nowhere"},
		{"follow --state " + dir + "/taken --port " + dir + "/state.port", 2, dir + "/taken"},
		{"mokka --gpus /nowhere/gpus.yaml", 2, "/nowhere/gpus.yaml"},
		{"mokka --gpus " + dir + "/list.json", 2, dir + "/list.json has a value of the wrong type: line 1: a list"},
		{"mokka --gpus ../mokka/testdata/gpus.yaml --dir /nowhere/dir", 2, "/nowhere/dir"},
		{tray + " --state /nowhere/state.json", 2, "/nowhere"},
		{"mokka --gpus ../mokka/testdata/gpus.yaml --dir " + dir + "/taken --state " + dir + "/state.json", 2, "config.yaml"},
		{tray + " --state " + dir + "/list.json/state.json", 2, "not a directory"},
		{tray + " --state " + dir + "/list.json", 10, "not a machine's state"},
	} {
		var out bytes.Buffer
		code := run(t.Context(), strings.Fields(c.args), &out, &out)
		if code != c.code || !strings.Contains(out.String(), c.says) {
			t.Errorf("%s: %d, %s", c.args, code, &out)
		}
	}
}
