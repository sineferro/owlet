#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests the packages for this computer's architecture in containers of the supported distributions: it installs and upgrades them,
# checks that a program sees the GPUs, tries them beside a driver, and removes them. Then it tests the units in a container with
# systemd.
# Usage: scripts/test-packages.sh DIRECTORY [IMAGE...], after scripts/build-packages.sh DIRECTORY, and with the same NFPM.
set -euo pipefail
: "${NFPM:?}"
packages=$(cd "$1" && pwd)
shift
cd "$(dirname "$0")/.."
images=("$@")
if [[ $# == 0 ]]; then
  images=(debian:12 debian:13 ubuntu:22.04 ubuntu:24.04 rockylinux/rockylinux:9 rockylinux/rockylinux:10)
fi
containers=${CONTAINERS:-$(command -v docker || command -v nerdctl)}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The first build goes into a directory that already has an older package and an unrelated file.
mkdir "$work/old"
touch "$work/old/owlet_0.0.0_amd64.deb" "$work/old/notes.deb"
VERSION=v0.0.0-0 scripts/build-packages.sh "$work/old"
[[ -e $work/old/notes.deb && ! -e $work/old/owlet_0.0.0_amd64.deb ]]
"$containers" build --target reader --output "type=local,dest=$work" --file packaging/Dockerfile .

# Packages with the names of a driver's packages. For a deb, what counts is the library itself, either as a file or, as in Debian,
# as a link of update-alternatives. For an rpm, it is what the package says that it provides.
stub() { # stub FORMAT NAME, with the rest of the configuration
  { printf 'name: %s\narch: amd64\nversion: 1.0.0\nmaintainer: nobody <nobody@example.com>\ndescription: Empty\n' "$2"
    cat; } > "$work/stub.yaml"
  (cd "$work" && "${GO:-go}" run "$NFPM" package --config stub.yaml --packager "$1" --target stubs)
}
mkdir "$work/stubs"
echo "of a driver" > "$work/library"
libdir=/usr/lib/x86_64-linux-gnu
printf '#!/bin/sh\nupdate-alternatives --install %s nvidia--libnvidia-ml.so.1 %s 100\n' \
  $libdir/libnvidia-ml.so.1 $libdir/nvidia/current/libnvidia-ml.so.1 > "$work/link.sh"
printf '#!/bin/sh\nupdate-alternatives --remove nvidia--libnvidia-ml.so.1 %s\n' \
  $libdir/nvidia/current/libnvidia-ml.so.1 > "$work/unlink.sh"
stub deb libnvidia-compute-620-server << END
contents: [{src: library, dst: $libdir/libnvidia-ml.so.1}]
END
stub deb libnvidia-ml1 << END
contents: [{src: library, dst: $libdir/nvidia/current/libnvidia-ml.so.1}]
scripts: {postinstall: link.sh, preremove: unlink.sh}
END
for driver in libnvidia-ml nvidia-driver-common; do
  stub rpm $driver <<< 'provides: ["libnvidia-ml.so.1()(64bit)"]'
done

chmod -R a+rX "$work"
name=owlet-test-$$
with=(--network none --volume "$packages:/packages:ro" --volume "$work:/work:ro" --volume "$PWD/packaging/test:/test:ro")
for image in "${images[@]}"; do
  echo "== $image"
  "$containers" run --rm --name "$name" "${with[@]}" "$image" sh /test/run.sh
done

echo "== systemd"
trap '"$containers" rm --force "$name" > /dev/null; "$containers" rmi "$name" > /dev/null; rm -rf "$work"' EXIT
"$containers" build --target systemd --tag "$name" --file packaging/Dockerfile .
"$containers" run --detach --cap-add SYS_ADMIN --security-opt apparmor=unconfined --cgroupns private \
  --tmpfs /run --tmpfs /tmp --name "$name" "${with[@]}" "$name"
"$containers" exec "$name" sh /test/units.sh
