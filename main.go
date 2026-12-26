// SPDX-License-Identifier: Apache-2.0

// Owlet is the host agent of a simulated server: it keeps the state of the machine where programs in its virtual machine can
// read it, and shows them its GPUs.
package main

import (
	"os"

	"github.com/sineferro/owlet/internal/command"
	"github.com/sineferro/owlet/internal/program"
)

func main() { os.Exit(program.Main(command.New())) }
