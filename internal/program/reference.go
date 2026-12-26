// SPDX-License-Identifier: Apache-2.0

package program

import (
	"bytes"
	"fmt"

	"github.com/spf13/cobra"
)

const generated = "<!-- Generated from the code by make reference. Do not edit. -->\n\n"

// Reference is the pages of docs/reference that a program's commands make, by file.
func Reference(root *cobra.Command) (map[string]string, error) {
	var help, codes bytes.Buffer
	help.WriteString(generated + "# Command line\n\nWhat each command says with `--help`.\n")
	codes.WriteString(generated + `# Exit codes

A command's exit code says how its run ended. Codes 0 to 5 mean the same for every command: 0 success, 1 findings in what
the run examined, 2 a usage error, a wrong file or address among them, 3 what the command asks unreachable, 4 a refusal on a
safety rule, 5 an internal error. Codes from 10 are each command's own. A command's ` + "`--help`" + ` lists the same codes.
`)
	root.SetOut(&help)
	for _, c := range All(root) {
		c.InitDefaultHelpFlag()
		fmt.Fprintf(&help, "\n## `%s`\n\n```text\n", c.CommandPath())
		if err := c.Help(); err != nil {
			return nil, err
		}
		help.WriteString("```\n")
		if c != root {
			fmt.Fprintf(&codes, "\n## `%s`\n\n| Code | Meaning |\n| ---- | ------- |\n%s\n",
				c.CommandPath(), c.Annotations[exits])
		}
	}
	return map[string]string{"cli.md": help.String(), "exit-codes.md": codes.String()}, nil
}
