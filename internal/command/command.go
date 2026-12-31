// SPDX-License-Identifier: Apache-2.0

// Package command is the command line of owlet. Only this package opens the port and reads the clock, and it starts the views.
package command

import (
	"errors"
	"io/fs"
	"os"

	"github.com/sineferro/libhootl/cli/exitcode"
	"github.com/sineferro/libhootl/cli/program"
	"github.com/spf13/cobra"

	"github.com/sineferro/owlet/internal/mokka"
	"github.com/sineferro/owlet/internal/state"
)

const (
	name = "owlet"

	stateFile = "/run/owlet/state.json"
)

// unreadable is the exit code when the simulator is there but its data cannot be understood.
const unreadable exitcode.Code = 10

// New returns the program with all its commands.
func New() *cobra.Command {
	stopped := program.Exit{Code: exitcode.Done, Text: "stopped by a signal"}
	return program.New(name, "The host agent of a simulated server",
		`Owlet is the host agent of a simulated server. It runs in the server's virtual machine, keeps the state of the machine in
a file that any program can read, and shows its GPUs to programs that use NVIDIA's NVML.

follow reads the server's state from the simulator's port and keeps a file up to date with it. mokka turns that file
into the files of Mokka's library, which stands in for NVIDIA's NVML. wait waits for the port when the machine starts.
In the machine, the units owlet.service and owlet-mokka.service run all three.

inventory has nothing to do with these: it saves what the operating system of any server lists about its hardware.`,
		program.Exits(waitCommand(),
			program.Exit{Code: exitcode.Done, Text: "the port exists"},
			program.Exit{Code: exitcode.Findings, Text: "there is no port"},
			program.Exit{Code: exitcode.Usage, Text: "usage error: a bad flag, or a port path that cannot be checked"}),
		program.Exits(followCommand(), stopped,
			program.Exit{Code: exitcode.Usage, Text: "usage error: a bad flag, or a port or file that is missing or cannot " +
				"be used"},
			program.Exit{Code: unreadable, Text: "the simulator uses a different state format"}),
		program.Exits(mokkaCommand(), stopped,
			program.Exit{Code: exitcode.Usage,
				Text: "usage error: a bad flag, or a file or directory that is missing or cannot be used"},
			program.Exit{Code: unreadable, Text: "the state cannot be read, or a UUID, PCI address or fabric GUID in it is " +
				"invalid or used twice"}),
		inventoryOf(os.Geteuid(), systemDirs))
}

// withCode gives an error the exit code that fits it.
func withCode(err error) error {
	for _, is := range []error{state.ErrFormat, state.ErrFile, mokka.ErrValue} {
		if errors.Is(err, is) {
			return unreadable.Of(err)
		}
	}
	_, file := errors.AsType[*fs.PathError](err)
	_, name := errors.AsType[*os.LinkError](err)
	if file || name || errors.Is(err, fs.ErrNotExist) {
		return exitcode.Usage.Of(err)
	}
	return err
}
