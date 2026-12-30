// SPDX-License-Identifier: Apache-2.0

package command

import (
	"testing"

	"github.com/sineferro/libhootl/cli/program"
	"github.com/sineferro/libhootl/testing/reference"
)

func TestReference(t *testing.T) {
	pages, err := program.Reference(New())
	if err != nil {
		t.Fatal(err)
	}
	for file, text := range pages {
		reference.Matches(t, file, text)
	}
}
