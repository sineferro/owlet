#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Has the roost at DIR sanitize an inventory of this owlet. The tools are stand-ins that print invented hardware, so nothing of
# this computer is listed. roost must take every file, hide every identifier, and leave the rest readable.
# Usage: scripts/check-roost.sh DIR
set -euo pipefail
[[ $# == 1 ]] || { echo "usage: check-roost.sh DIR" >&2; exit 2; }
owlet=$(cd "$(dirname "$0")/.." && pwd -P)
roost=$(cd "$1" && pwd -P)
[[ $(cd "$roost" && GOWORK=off go list -m) == github.com/sineferro/roost ]] ||
  { echo "check-roost.sh: $1 is no roost" >&2; exit 2; }

[[ -z ${JSONDIR:-} ]] || { mkdir -p "$JSONDIR" && JSONDIR=$(cd "$JSONDIR" && pwd); }
# Where JSONDIR is set, the events of the tests go there too, as go test -json, for their times.
tests() {
  if [[ -z ${JSONDIR:-} ]]; then "${GO:-go}" test "$@"; return; fi
  "${GO:-go}" test -json "$@" | tee "$JSONDIR/roost-${roost##*/}.json" | jq -j '.Output // empty'
}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
(cd "$roost" && GOWORK=off go build -o "$work/roost" ./cmd/roost)
cd "$owlet"
OWLET_ROOST=$work/roost tests -count=1 -run '^TestRoostTakesAnInventory$' -v ./internal/command 2>&1 | tee "$work/said"
if grep -F 'no tests to run' "$work/said"; then
  echo "check-roost.sh: the test is not there" >&2
  exit 1
fi
