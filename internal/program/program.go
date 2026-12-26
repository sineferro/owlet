// SPDX-License-Identifier: Apache-2.0

// Package program is what the command lines of several programs have in common: how a command ends and what it says then, the
// help, the version, the completion for shells, and the pages of the reference. It imports nothing of this module.
//
// flightpath, owlet and cuckoo have a copy each, as one is too small to depend on another for it: what is mended here goes there.
package program

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

// Code is how a command ended. Those here mean the same in every command, and one of a program's own is from 10.
type Code int

// The codes of every command.
const (
	Done        Code = 0
	Findings    Code = 1 // it ran to its end, and found that something is not as it is to be
	Usage       Code = 2 // the command line is wrong, or a file or an address that it names
	Unreachable Code = 3 // what the command asks gave no answer
	Refused     Code = 4 // it would break a rule that keeps something safe
	Internal    Code = 5 // the program failed, which is every error that has no code
)

type ended struct {
	code Code
	error
}

func (e *ended) Unwrap() error { return e.error }

// Of is err with the code, unless it has one.
func (c Code) Of(err error) error {
	if _, has := errors.AsType[*ended](err); has || err == nil {
		return err
	}
	return &ended{c, err}
}

// Usagef is a command line that cannot be.
func Usagef(format string, a ...any) error { return Usage.Of(fmt.Errorf(format, a...)) }

// CodeOf is the code of an error.
func CodeOf(err error) Code {
	if e, has := errors.AsType[*ended](err); has {
		return e.code
	} else if err != nil {
		return Internal
	}
	return Done
}

// Exit is a line of a command's help: a code, and when the command ends with it.
type Exit struct {
	Code Code
	Text string
}

const exits = "exits" // the annotation with a command's

// always is what each command says of these codes, unless it has better words.
var always = []Exit{{Done, "done"}, {Usage, "usage error: a bad flag or argument"}, {Internal, "internal error"}}

// Exits has a command's help tell its codes.
func Exits(c *cobra.Command, own ...Exit) *cobra.Command {
	for _, e := range always {
		if !slices.ContainsFunc(own, func(o Exit) bool { return o.Code == e.Code }) {
			own = append(own, e)
		}
	}
	slices.SortFunc(own, func(a, b Exit) int { return int(a.Code - b.Code) })
	var lines []string
	if c.Long == "" {
		c.Long = c.Short + "."
	}
	c.Long += "\n\nExit codes:"
	for _, e := range own {
		c.Long += fmt.Sprintf("\n  %-3d %s", e.Code, e.Text)
		lines = append(lines, fmt.Sprintf("| %d | %s |", e.Code, e.Text))
	}
	if c.Annotations == nil {
		c.Annotations = map[string]string{}
	}
	c.Annotations[exits] = strings.Join(lines, "\n")
	return c
}

// New is a program of these commands. One that has commands of its own only prints its help.
func New(name, short, long string, commands ...*cobra.Command) *cobra.Command {
	root := &cobra.Command{Use: name, Short: short, Long: long, SilenceErrors: true, SilenceUsage: true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true}}
	// Cobra's own --version answers whatever stands beside it.
	version := root.Flags().Bool("version", false, "print the version of this build")
	root.RunE = func(c *cobra.Command, args []string) error {
		if *version && len(args) == 0 {
			return printVersion(c, args)
		}
		if len(args) > 0 || c.ArgsLenAtDash() >= 0 || c.Flags().Changed("version") {
			return Usagef("see %s --help", name)
		}
		return c.Help()
	}
	root.SetHelpCommand(helpCommand(root))
	root.AddCommand(commands...)
	root.AddCommand(completionCommand(), &cobra.Command{Use: "version", Short: "Print the version of this build",
		Args: cobra.NoArgs, RunE: printVersion})
	for _, c := range All(root)[1:] {
		if c.HasSubCommands() {
			c.Args, c.RunE = cobra.NoArgs, func(c *cobra.Command, _ []string) error { return c.Help() }
		}
		if c.Annotations[exits] == "" {
			Exits(c)
		}
	}
	return root
}

// All is a command and those below it, but for help.
func All(c *cobra.Command) []*cobra.Command {
	all := []*cobra.Command{c}
	for _, below := range c.Commands() {
		if below.Name() != "help" {
			all = append(all, All(below)...)
		}
	}
	return all
}

// ends are the signals that end a program. One that nohup started ignores SIGHUP, and asking for it would undo that.
func ends() []os.Signal {
	all := []os.Signal{syscall.SIGINT, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) {
		all = append(all, syscall.SIGHUP)
	}
	return all
}

// patience is for who sends a signal twice at once, as timeout(1) does: the second is not to cut the clean-up short.
var patience = time.Second

// Main runs the program until it is done or a signal ends it, and gives what it is to exit with.
func Main(root *cobra.Command) int {
	ctx, stop := signal.NotifyContext(context.Background(), ends()...)
	defer stop()
	// From then on a signal does what it does to any program, so that a second one ends a clean-up that hangs.
	context.AfterFunc(ctx, func() { time.AfterFunc(patience, stop) }) //nolint:forbidigo // no logic waits for it
	return int(Run(ctx, root, os.Args[1:], os.Stdout, os.Stderr))
}

// Run does a command line.
func Run(ctx context.Context, root *cobra.Command, args []string, stdout, stderr io.Writer) Code {
	began := false
	for _, c := range All(root) {
		does := c.RunE
		c.RunE = func(c *cobra.Command, args []string) error { began = true; return does(c, args) }
	}
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	c, err := root.ExecuteContextC(ctx)
	switch {
	case err == nil:
		return Done
	case !began: // Cobra did not take it
		err = Usage.Of(fmt.Errorf("%w\nsee %s --help", err, c.CommandPath()))
	case CodeOf(err) == Internal:
		err = fmt.Errorf("internal error: %w", err)
	}
	fmt.Fprintf(stderr, "%s: %v\n", c.CommandPath(), err)
	return CodeOf(err)
}

func printVersion(c *cobra.Command, _ []string) error {
	_, err := fmt.Fprintln(c.OutOrStdout(), Version())
	return err
}

// helpCommand is Cobra's, but that a topic which is no command is a wrong command line.
func helpCommand(root *cobra.Command) *cobra.Command {
	return &cobra.Command{Use: "help [command]", Short: "Help about any command",
		ValidArgsFunction: func(_ *cobra.Command, args []string, begins string) (names []string, _ cobra.ShellCompDirective) {
			if c, rest, err := root.Find(args); err == nil && len(rest) == 0 {
				for _, below := range c.Commands() {
					if strings.HasPrefix(below.Name(), begins) {
						names = append(names, below.Name()+"\t"+below.Short)
					}
				}
			}
			return names, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(_ *cobra.Command, args []string) error {
			c, rest, err := root.Find(args)
			if err != nil || len(rest) > 0 {
				return Usagef("there is no command %q", strings.Join(args, " "))
			}
			c.InitDefaultHelpFlag()
			return c.Help()
		}}
}

func completionCommand() *cobra.Command {
	all := &cobra.Command{Use: "completion", Short: "Generate the autocompletion script for bash, zsh or fish"}
	for shell, write := range map[string]func(*cobra.Command, io.Writer) error{
		"bash": func(root *cobra.Command, w io.Writer) error { return root.GenBashCompletionV2(w, true) },
		"zsh":  (*cobra.Command).GenZshCompletion,
		"fish": func(root *cobra.Command, w io.Writer) error { return root.GenFishCompletion(w, true) },
	} {
		all.AddCommand(&cobra.Command{Use: shell, Short: "Generate the autocompletion script for " + shell, Args: cobra.NoArgs,
			RunE: func(c *cobra.Command, _ []string) error { return write(c.Root(), c.OutOrStdout()) }})
	}
	return all
}
