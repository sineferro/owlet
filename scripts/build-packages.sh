#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Builds the deb, rpm and tar.gz packages for amd64 and arm64 into a directory, and replaces those that are there.
# Usage: scripts/build-packages.sh DIRECTORY
# VERSION defaults to the version from git, as in the program. NFPM names the nFPM command, as in the Makefile.
set -euo pipefail
: "${NFPM:?}"
cd "$(dirname "$0")/.."
go=${GO:-go}
containers=${CONTAINERS:-$(command -v docker || command -v nerdctl)}
out=$1
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$out"
rm -f "$out"/owlet[_-]*.{deb,rpm,tar.gz}

for ARCH in amd64 arm64; do
  export ARCH BUILT=$work/$ARCH
  case $ARCH in amd64) DEB_ARCH=x86_64 ;; arm64) DEB_ARCH=aarch64 ;; esac
  "$containers" build --target built --build-arg ARCH=$ARCH --build-arg "TRIPLET=$DEB_ARCH-linux-gnu" \
    --output "type=local,dest=$BUILT" --file packaging/Dockerfile .
  GLIBC=$(< "$BUILT/glibc")
  LIBRARY=$(basename "$BUILT"/libnvidia-ml.so.*.*)
  if [[ -z ${VERSION:-} ]]; then
    VERSION=$("$go" version -m "$BUILT/owlet" | awk '$1 == "mod" { print $3 }')
  fi
  SOURCE_DATE_EPOCH=$(git log -1 --format=%ct)
  export DEB_ARCH GLIBC LIBRARY VERSION SOURCE_DATE_EPOCH
  for package in owlet owlet-nvml; do
    for format in deb rpm; do
      "$go" run "$NFPM" package --config "packaging/$package.yaml" --packager $format --target "$out"
    done
    # For other distributions: the files of the deb, relative to the root.
    ar p "$out/${package}_"*"_$ARCH.deb" data.tar.gz > "$out/${package}_${VERSION#v}_linux_$ARCH.tar.gz"
  done
done
