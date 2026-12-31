#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Builds the files of a release other than the packages into a directory, and replaces what an earlier run left there: the program
# for each architecture, and the licenses of everything in it. Two runs with the same Go and commit produce identical files.
# Usage: scripts/build-release.sh DIRECTORY
set -euo pipefail
cd "$(dirname "$0")/.."
go=${GO:-go} out=$1
version=$(scripts/version.sh)
# Found before the environment of the build is set, which is not that of this tool.
release=$("$go" tool -n release)
mkdir -p "$out"
rm -f "$out"/owlet-linux-* "$out/LICENSES.txt"
# Otherwise the builder's environment would affect the result.
export CGO_ENABLED=0 GOFLAGS='' GOWORK=off GOAMD64=v1 GOARM64=v8.0
for arch in amd64 arm64; do
  file=$out/owlet-linux-$arch
  GOOS=linux GOARCH=$arch "$go" build -trimpath \
    -ldflags "-X main.stamped=$version" -o "$file" .
  "$release" check "$file" "$version"
done
# The licenses are the same for both architectures.
"$release" licenses . > "$out/LICENSES.txt"
