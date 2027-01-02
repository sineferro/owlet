// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/sineferro/libhootl/testing/repocheck"
)

// layers lists what each package may import from this module, from the lowest layer up, and which imports give it access to the
// outside. docs/architecture.md explains why.
var layers = repocheck.Layers{
	May: map[string][]string{
		"internal/state":     {},
		"internal/mokka":     {"internal/state"},
		"internal/inventory": {"os/exec"},
		"internal/command":   {"internal/state", "internal/mokka", "internal/inventory"},
		".":                  {"internal/command"},
	},
	Guarded: []string{"net/http", "os/exec"},
}

func TestLayers(t *testing.T) { repocheck.Open(t, ".").Layers(t, layers) }

func TestEveryFileNamesItsLicense(t *testing.T) { repocheck.Open(t, ".").SPDX(t, "Apache-2.0") }

// make check runs every step of CI, but for these.
func TestWorkflows(t *testing.T) {
	repocheck.Open(t, ".").Workflows(t, repocheck.Workflows{
		Skip: map[string]string{
			"integration.yml": "it needs checkouts of roost and tyto, and a virtual machine",
			"release.yml":     "it only publishes a release",
		},
		Except: map[string]string{
			"make profile":       "it measures, and judges nothing",
			"make test-mokka":    "it builds the library of Mokka",
			"make test-packages": "it needs containers",
		},
		RollUp: "verdict",
	})
}
