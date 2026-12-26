// SPDX-License-Identifier: Apache-2.0

// Owlet makes the GPUs of a simulated server visible inside its virtual machine.
package main

import (
	"os"

	"github.com/sineferro/owlet/internal/command"
	"github.com/sineferro/owlet/internal/program"
)

func main() { os.Exit(program.Main(command.New())) }
