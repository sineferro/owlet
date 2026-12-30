#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Fails if the package owlet has a file that anyone but its owner can write, even if both the umask and the checkout allow the
# group to write. NFPM names the nFPM command, as in the Makefile.
set -euo pipefail
: "${NFPM:?}"
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
umask 002
mkdir -p "$work/internal/mokka"
cp -r packaging "$work"
cp -r internal/mokka/testdata "$work/internal/mokka"
echo program > "$work/owlet"
echo licences > "$work/owlet.licenses"
chmod -R g+w "$work"
chmod a+x "$work/owlet"
GOBIN=$work/bin "${GO:-go}" install "$NFPM"
(cd "$work" && ARCH=amd64 VERSION=v0.0.0 BUILT=. bin/nfpm package --config packaging/owlet.yaml --packager deb --target owlet.deb)
files=$(ar p "$work/owlet.deb" data.tar.gz | tar -tvz)
grep -q '/usr/bin/owlet$' <<< "$files"
if grep -E '^[^l]....w|^[^l].......w' <<< "$files"; then
  echo "others than their owner may write these" >&2
  exit 1
fi
