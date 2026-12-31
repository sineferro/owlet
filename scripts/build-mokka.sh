#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Builds Mokka's library from source, at the commit that go.mod names and with the checksum in go.sum, with the patches in
# third-party/mokka. Usage: scripts/build-mokka.sh DIRECTORY [test]. The directory gets the library, under its real name and as
# libnvidia-ml.so.1, and the licenses of everything in it. With test, it also runs the patches' own tests.
set -euo pipefail
cd "$(dirname "$0")/.."
patches=$PWD/third-party/mokka
notice=$PWD/NOTICE
out=$(mkdir -p "$1" && cd "$1" && pwd)
module=github.com/NVIDIA/k8s-test-infra
go=${GO:-go}
# The tool has to run here, also when the library is for another architecture.
release=$(env -u GOOS -u GOARCH CGO_ENABLED=0 "$go" tool -n release)

"$go" mod download "$module"
source=$("$go" list -m -f '{{.Dir}}' "$module")
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
# The module cache is read-only, and should not contain build results.
cp -r --no-preserve=mode "$source/." "$work"
for p in "$patches"/*.patch; do
  patch --quiet --fuzz=0 --directory "$work" --strip 1 < "$p"
done
# Mokka's Makefile does not let us choose the Go command.
PATH="$("$go" env GOROOT)/bin:$PATH" make --directory "$work/pkg/gpu/mocknvml" NO_PADDING=1
cp -P "$work"/pkg/gpu/mocknvml/libnvidia-ml.so.*[0-9] "$out"
cd "$work"
if [[ ${2:-} == test ]]; then
  # go test succeeds even if no test has the given name.
  "$go" test -v -run '^TestNVLinkDown' ./pkg/gpu/mocknvml/engine | tee "$work/said"
  "$go" test -v -run '^TestOverridesAreReadOnly$' ./pkg/gpu/mocknvml/bridge | tee -a "$work/said"
  for test in TestNVLinkDown TestOverridesAreReadOnly; do grep -q "^--- PASS: $test" "$work/said"; done
fi
# The library is compiled with NVML's header, whose license requires its first comment to be in the documentation.
header=$("$go" list -f '{{.Dir}}' github.com/NVIDIA/go-nvml/pkg/nvml)/nvml.h
disclaimer=$(sed -n '/^\/\*$/,/^ \*\/$/p; /^ \*\/$/q' "$header")
grep -q 'NVIDIA DISCLAIMS ALL WARRANTIES' <<< "$disclaimer"
# State first that this is a modified Mokka.
{ cat "$notice"; echo; "$release" licenses ./pkg/gpu/mocknvml/bridge; printf '==== nvml.h\n\n%s\n' "$disclaimer"; } \
  > "$out/libnvidia-ml.licenses"
