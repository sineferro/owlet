#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Checks a release binary for any platform before it is released: it was built without build tags and without cgo, it links only
# the modules in scripts/release-modules.txt, and it contains the right version. A binary for another architecture cannot run
# here, and -trimpath keeps -ldflags out of the build information, so the script searches the file for the version. If the binary
# is for this computer, the script also runs it, and it has to print exactly that version.
set -euo pipefail
if [ $# -ne 2 ]; then
	echo "usage: check-release-binary.sh BINARY VERSION" >&2
	exit 2
fi
bin=$1 want=$2 go=${GO:-go}

info=$("$go" version -m "$bin")
setting() { awk -v k="$1=" '$1 == "build" && index($2, k) == 1 { print substr($2, length(k) + 1) }' <<<"$info"; }
if [ -z "$(setting GOOS)" ]; then
	echo "$bin has no build settings, so nothing of it can be checked"; exit 1
fi
if [ -n "$(setting -tags)" ]; then
	echo "$bin was built with the tags $(setting -tags)"; exit 1
fi
if [ "$(setting CGO_ENABLED)" != 0 ]; then
	echo "$bin was built with cgo, so it needs the libraries of the computer that built it"; exit 1
fi
linked=$(awk '$1 == "dep" || $1 == "=>" { print $1, $2 }' <<<"$info")
if [ -z "$linked" ]; then
	echo "$bin names no modules"; exit 1
fi
off=$(awk '$1 == "=>" { print "replaced:", $2; next } { print $2 }' <<<"$linked" |
	grep -vxF -f <(grep -v '^#' scripts/release-modules.txt | grep .) || true)
if [ -n "$off" ]; then
	echo "$bin links modules that scripts/release-modules.txt does not have:"; echo "$off"; exit 1
fi
if ! grep -aqF -- "$want" "$bin"; then
	echo "$bin does not hold the version $want"; exit 1
fi
if [ "$(setting GOOS)/$(setting GOARCH)" = "$("$go" env GOHOSTOS)/$("$go" env GOHOSTARCH)" ]; then
	got=$("$bin" version)
	if [ "$got" != "$want" ]; then
		echo "$bin prints the version $got, want $want"; exit 1
	fi
fi
