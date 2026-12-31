// SPDX-License-Identifier: Apache-2.0

package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/sineferro/libhootl/cli/exitcode"
	"github.com/sineferro/libhootl/cli/program"
	"github.com/spf13/cobra"

	"github.com/sineferro/owlet/internal/inventory"
)

const (
	incomplete exitcode.Code = 10
	nothing    exitcode.Code = 11
)

// toolTime is for a large server, on which lshw alone can take a minute.
const toolTime = 5 * time.Minute

// systemDirs are where the tools are looked for, and not in PATH, because they run as root.
var systemDirs = []string{"/usr/sbin", "/usr/bin", "/sbin", "/bin"}

func toolLimit(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, toolTime)
}

// inventoryOf is the command for a user, with the directories of the tools.
func inventoryOf(uid int, dirs []string) *cobra.Command {
	set := inventory.Settings{Tools: dirs, Limit: toolLimit}
	cmd := &cobra.Command{Use: "inventory --out DIR", Short: "Save what the operating system lists about the hardware",
		Args: cobra.NoArgs,
		Long: `Save what this server's operating system lists about its hardware, in a new directory. It works on any server,
with or without a simulator, and sends nothing anywhere. It must run as root. Only one can run at a time for all
results in the same parent directory.

These are the files, and the commands whose output they hold:

  dmidecode     dmidecode
  lspci-vvv     lspci -D -nn -vvv
  lshw.json     lshw -json
  sys-devices   find /sys/devices

They hold serial numbers and addresses, and only root can read them. Before you share them, replace those with
"roost capture sanitize", which reads this directory.

A tool that is missing, fails, prints too much or takes longer than five minutes does not stop the others. inventory
says so on stderr and in the file missing.txt. It also does so if dmidecode or lshw writes on stderr, because its
listing may then lack something. The directory appears when all tools have ended. A run that is killed leaves only a directory
.NAME.unfinished-NUMBER beside it, which the next run for the same directory removes.`}
	cmd.Flags().StringVar(&set.Dir, "out", "", "the directory to write, which must be empty or not exist; required")
	cmd.Flags().BoolVar(&set.Rotate, "rotate", false,
		"replace an earlier inventory in that directory, and keep it as DIR.previous, but never in place of the last whole one")
	_ = cmd.MarkFlagRequired("out")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if uid != 0 {
			return exitcode.Usagef("it must run as root: for other users lspci and lshw leave things out and do not say so")
		}
		set.Warn = func(what string) { fmt.Fprintf(cmd.ErrOrStderr(), "%s: %s\n", name, what) }
		err := inventory.Take(cmd.Context(), set)
		if err == nil || errors.Is(err, inventory.ErrSome) {
			fmt.Fprintf(cmd.OutOrStdout(), "%s holds serial numbers. Before you share it: "+
				"roost capture sanitize --in %[1]s --out NEW-DIR\n", set.Dir)
		}
		switch {
		case errors.Is(err, inventory.ErrTaken), errors.Is(err, inventory.ErrBusy):
			return exitcode.Refused.Of(err)
		case errors.Is(err, inventory.ErrSome):
			return incomplete.Of(err)
		case errors.Is(err, inventory.ErrNothing):
			return nothing.Of(err)
		case errors.Is(err, context.Canceled):
			return nothing.Of(errors.New("stopped by a signal"))
		}
		return withCode(err)
	}
	return program.Exits(cmd,
		program.Exit{Code: exitcode.Done, Text: "all four files are there"},
		program.Exit{Code: exitcode.Usage,
			Text: "usage error: a bad flag, not root, or a directory that is a link or cannot be written"},
		program.Exit{Code: exitcode.Refused,
			Text: "the directory has something in it (with --rotate, something else than an inventory), or another run is " +
				"at work beside it"},
		program.Exit{Code: incomplete, Text: "the directory is there, but a file is missing or may lack something"},
		program.Exit{Code: nothing, Text: "no tool gave anything, or a signal stopped the run: the directory was not written"})
}
