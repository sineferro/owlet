#!/usr/bin/env bash
# Compares the copied packages with those in a clone of cuckoo. It ignores what belongs to owlet alone: yamlfile's decode.go,
# which sets the format that it reads, and the names of the other projects in the package comments.
# Usage: scripts/check-copies.sh DIRECTORY
set -euo pipefail
twin=$(cd "$1" && pwd)/internal
cd "$(dirname "$0")/../internal"
diff -r program "$twin/program"
diff -r -x 'decode*.go' yamlfile "$twin/yamlfile"
diff -r -I '^// Package reference ' reference "$twin/reference"
