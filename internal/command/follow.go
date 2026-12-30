// SPDX-License-Identifier: Apache-2.0

package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/sineferro/libhootl/clock"
	"github.com/spf13/cobra"

	"github.com/sineferro/owlet/internal/state"
)

func followCommand() *cobra.Command {
	var port, file string
	cmd := &cobra.Command{Use: "follow", Short: "Keep a file up to date with the machine's state",
		Args: cobra.NoArgs,
		Long: `Read the machine's state from tyto's port and keep a file up to date with it, until SIGINT, SIGTERM or SIGHUP.

The port must exist at the start: "owlet wait" waits for it. The file is one JSON object, and each change replaces it as
a whole. follow tells systemd that it is ready once it has written the file, which it does when the first whole state
arrives. Before that, it ignores what an earlier reader left in the port. While the simulator says nothing, the file
stays as it is.

When the port ends or sends a line that cannot be read, follow opens it again and gets the whole state anew. It logs a
bad line on stderr, and repeats the same message once a minute at most.`}
	portFlag(cmd, &port)
	cmd.Flags().StringVar(&file, "state", stateFile, "the file to write the state to. Its directory must exist")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		open := func() (io.ReadCloser, error) {
			f, err := os.Open(port)
			return f, noPort(err)
		}
		return withCode(keep(cmd.Context(), open, file, cmd.ErrOrStderr(), ready))
	}
	return cmd
}

// keep keeps the file in step with the port. It opens the port again whenever it ends, because each opening starts with the whole
// state.
func keep(ctx context.Context, open func() (io.ReadCloser, error), file string, stderr io.Writer, ready func() error) error {
	readyOnce := sync.OnceValue(ready)
	said := map[string]time.Time{}
	for {
		err := read(ctx, open, func(m state.Machine) error {
			if err := m.Write(file); err != nil {
				return err
			}
			return readyOnce()
		})
		switch {
		case ctx.Err() != nil && errors.Is(err, os.ErrClosed):
			return nil
		case errors.Is(err, state.ErrPort):
			// A broken simulator may cause the same error at every opening.
			if at, was := said[err.Error()]; !was || time.Since(at) >= portQuiet {
				said[err.Error()] = time.Now()
				fmt.Fprintf(stderr, "%s: the port: %v. Opening it again\n", name, err)
			}
		case err != nil:
			return err
		}
		// If nobody has the other end of a virtio-serial port open, a read returns end-of-file at once instead of blocking.
		if clock.Wait(ctx, clock.Real(), portTick) != nil {
			return nil
		}
	}
}

// read reads the port once, until it ends or sends something that cannot be read.
func read(ctx context.Context, open func() (io.ReadCloser, error), changed func(state.Machine) error) error {
	type opened struct {
		in  io.ReadCloser
		err error
	}
	port := make(chan opened, 1)
	go func() {
		in, err := open()
		port <- opened{in, err}
	}()
	var in io.ReadCloser
	// A named pipe, which can stand in for the port, opens only when somebody writes to it.
	select {
	case <-ctx.Done():
		return os.ErrClosed
	case got := <-port:
		if got.err != nil {
			return got.err
		}
		in = got.in
	}
	defer in.Close()
	defer context.AfterFunc(ctx, func() { in.Close() })()
	return state.ReadPort(in, changed)
}
