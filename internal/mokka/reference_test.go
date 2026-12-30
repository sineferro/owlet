// SPDX-License-Identifier: Apache-2.0

package mokka

import (
	"testing"

	"github.com/sineferro/libhootl/testing/reference"
)

func TestReference(t *testing.T) {
	reference.Matches(t, "gpus-file.md", "# /etc/owlet/gpus.yaml\n\n"+
		"[The guide](../guides/gpus.md) explains how to use the file. A key that is not in this table is an error.\n\n"+
		"| Key | Value | What |\n| --- | --- | --- |\n"+reference.Members[GPUs](t, "json"))
}
