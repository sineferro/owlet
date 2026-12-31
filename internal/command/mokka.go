// SPDX-License-Identifier: Apache-2.0

package command

import (
	"fmt"

	"github.com/sineferro/libhootl/cli/exitcode"
	"github.com/spf13/cobra"

	"github.com/sineferro/owlet/internal/mokka"
)

func mokkaCommand() *cobra.Command {
	var file, gpus, dir string
	cmd := &cobra.Command{Use: "mokka", Short: "Show the machine's GPUs through NVIDIA's Mokka",
		Args: cobra.NoArgs,
		Long: `Keep the files that Mokka's library reads up to date with the state file that "owlet follow" writes, until SIGINT,
SIGTERM or SIGHUP.

The files are config.yaml and overrides.yaml, and each change replaces a file as a whole. mokka reports a value that it
cannot show as unknown, and logs one line on stderr when that starts. It also logs when a GPU has no UUID or PCI address.
If a UUID, PCI address or fabric GUID is invalid or used twice, mokka exits and leaves both files unchanged.
It tells systemd that it is ready once it has written both.

The package has an example of the file that describes the GPUs, /usr/share/owlet/gpus.example.yaml.`}
	cmd.Flags().StringVar(&gpus, "gpus", "/etc/owlet/gpus.yaml", "the file that describes the GPUs")
	cmd.Flags().StringVar(&file, "state", stateFile, "the file to read the state from. Its directory must exist")
	cmd.Flags().StringVar(&dir, "dir", "/run/owlet/mokka", "the directory for Mokka's files, which must exist")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		p, err := mokka.Load(gpus)
		if err != nil {
			return exitcode.Usage.Of(err)
		}
		warn := func(what string) { fmt.Fprintf(cmd.ErrOrStderr(), "%s: %s\n", name, what) }
		return withCode(mokka.Keep(cmd.Context(), file, p, dir, warn, ready))
	}
	return cmd
}
