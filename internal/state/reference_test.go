// SPDX-License-Identifier: Apache-2.0

package state

import (
	"fmt"
	"testing"

	"github.com/sineferro/owlet/internal/reference"
)

func TestReference(t *testing.T) {
	reference.Is(t, "state-format.md", reference.Header+"# A line of the machine's state\n\n"+
		"What the port carries, as [the guide](../data-path.md#the-port) says. "+
		fmt.Sprintf("The format is %d.\n\n", format)+
		"| Key | Value | What |\n| --- | --- | --- |\n"+reference.Members(t, "state.go", "message", "json"))
}
