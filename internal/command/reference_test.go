// SPDX-License-Identifier: Apache-2.0

package command

import (
	"testing"

	"github.com/sineferro/owlet/internal/program"
	"github.com/sineferro/owlet/internal/reference"
)

func TestReference(t *testing.T) {
	pages, err := program.Reference(New())
	if err != nil {
		t.Fatal(err)
	}
	for file, text := range pages {
		reference.Is(t, file, text)
	}
}
