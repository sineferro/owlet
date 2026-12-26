// SPDX-License-Identifier: Apache-2.0

package command

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/spf13/cobra"

	"github.com/sineferro/owlet/internal/program"
)

const (
	// The name comes from tyto. The udev rule of the package uses it too.
	statePort = "/dev/virtio-ports/tyto.state"

	portWait = 5 * time.Second
	portTick = 100 * time.Millisecond

	portQuiet = time.Minute
)

// serialController matches the virtio-serial controller that every port of a guest needs, in its older and newer form.
var serialController = regexp.MustCompile(`^pci:v00001AF4d0000(1003|1043)sv`)

func waitCommand() *cobra.Command {
	var port string
	cmd := &cobra.Command{Use: "wait", Short: "Wait for tyto's port, and fail if there is none",
		Args: cobra.NoArgs,
		Long: `Wait until the port exists, for up to five seconds. The kernel finds a port some time after its controller, so
a program that starts at boot may be too early. If there is no virtio-serial controller on PCI, as on any real server,
wait fails at once.`}
	portFlag(cmd, &port)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		err := waitPort(cmd.Context(), port, "/sys/bus/pci/devices")
		if errors.Is(err, fs.ErrNotExist) {
			return program.Findings.Of(noPort(err))
		}
		return program.Usage.Of(err)
	}
	return cmd
}

// noPort adds advice to an error that says that the port does not exist.
func noPort(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w. In a tyto guest, turn on state-port in tyto's settings for the virtual machine", err)
	}
	return err
}

func portFlag(cmd *cobra.Command, port *string) {
	cmd.Flags().StringVar(port, "port", statePort, "the port on which tyto sends the state")
}

// waitPort, hasSerial and ready, and the constants that they use, are copied from cuckoo, because they are too small to justify a
// dependency. Make any fix in both projects.
func waitPort(ctx context.Context, port, devices string) error {
	ctx, cancel := context.WithTimeout(ctx, portWait)
	defer cancel()
	for {
		_, err := os.Stat(port)
		if !errors.Is(err, fs.ErrNotExist) || !hasSerial(devices) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(portTick):
		}
	}
}

func hasSerial(devices string) bool {
	all, _ := filepath.Glob(filepath.Join(devices, "*", "modalias"))
	for _, path := range all {
		if b, err := os.ReadFile(path); err == nil && serialController.Match(b) {
			return true
		}
	}
	return false
}

// ready tells systemd that the program is ready, if systemd started it.
func ready() error {
	socket := os.Getenv("NOTIFY_SOCKET")
	if socket == "" {
		return nil
	}
	c, err := net.Dial("unixgram", socket) //nolint:gosec // systemd chooses the socket
	if err != nil {
		return program.Internal.Of(err)
	}
	defer c.Close()
	_, err = c.Write([]byte("READY=1"))
	return program.Internal.Of(err)
}
