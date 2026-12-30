# SPDX-License-Identifier: Apache-2.0
#
# Runs as root in a container of a distribution. It tests /packages, with older packages and packages named like a driver's in
# /work. See scripts/test-packages.sh.
set -eu
export LC_ALL=C DEBIAN_FRONTEND=noninteractive
fail() { echo "FAILED: $*" >&2; exit 1; }
refused() { if "$@" > /tmp/said 2>&1; then cat /tmp/said; fail "it was not refused: $*"; fi; }
same() { # same WANT GOT, because small images have no diff
  [ "$(cat "$1")" != "$(cat "$2")" ] || return 0
  grep -vxFf "$2" "$1" | sed 's/^/only wanted: /'
  grep -vxFf "$1" "$2" | sed 's/^/only there: /'
  return 1
}
files() {
  find / -xdev \( -path /proc -o -path /sys -o -path /dev -o -path /tmp -o -path /run -o -path /var/lib/dpkg \
    -o -path /var/lib/rpm -o -path /var/lib/apt -o -path /var/lib/dnf -o -path /var/cache -o -path /var/log \
    -o -path /usr/lib/sysimage \) -prune -o -print | sort
}

if command -v dpkg > /dev/null; then
  . /test/deb.sh
else
  . /test/rpm.sh
fi

# The oldest glibc has to be the one that docs/guides/install.md names.
for of in "$amd64 x86[_-]64 2\.14" "$arm64 aarch-*64 2\.17"; do
  set -- $of
  contents "$1" | sed "s/$1/ARCH/; s/$2/ARCH/; s/$3/OLDEST/; s/550\.163\.01/DRIVER/g" > /tmp/contents
  same "/test/$format.txt" /tmp/contents || fail "the packages for $1 do not have what they should"
done

mkdir /etc/nvml-mock
echo "of the user" > /etc/nvml-mock/config.yaml
files > /tmp/before
install /work/old/owlet[_-][0-9]*$amd64.$format /work/old/owlet-nvml*$amd64.$format
old=$(version owlet)
echo mine > /etc/owlet/gpus.yaml
mkdir -p /var/lib/owlet/inventory/latest
echo raw > /var/lib/owlet/inventory/latest/dmidecode
echo mine > /var/lib/owlet/notes
install /packages/owlet[_-][0-9]*$amd64.$format /packages/owlet-nvml*$amd64.$format
[ "$(version owlet)" != "$old" ] || fail "the version is still $old"
[ "$(cat /etc/owlet/gpus.yaml)" = mine ] || fail "an upgrade changed the user's gpus.yaml"
rm /etc/owlet/gpus.yaml
# The program reports the tag and the commit. The package has the tag, or else the version that Go derives from the commit.
said=$(owlet version | sed 's/-dirty$//')
case "v$(version owlet | tr '~_' -)" in
  "${said%-*}" | "${said%-*}+dirty" | *-"$said"*) ;;
  *) fail "$said is in the package $(version owlet)" ;;
esac
for text in 'NVIDIA DISCLAIMS ALL WARRANTIES' 'U\.S\. Government End Users\.'; do
  grep -q "$text" $license || fail "the library's licence does not have: $text"
done

ldconfig -p | grep -q 'libnvidia-ml\.so\.1 ' || fail "the loader does not know the library"
mkdir -p /run/owlet/mokka
cp /test/state.json /run/owlet/
owlet mokka --gpus /usr/share/owlet/gpus.example.yaml &
mokka=$!
timeout 20 sh -c 'until [ -e /run/owlet/mokka/config.yaml ]; do sleep 0.1; done' || fail "owlet wrote nothing"
OWLET_TEST_NVML_READER=1 OWLET_MOKKA_LIBRARY=libnvidia-ml.so.1 /work/nvml-reader < /dev/null > /tmp/seen
for serial in EXAMPLE-GPU-0001 EXAMPLE-GPU-0002; do
  grep -q "$serial" /tmp/seen || { cat /tmp/seen; fail "a program does not see $serial"; }
done
kill $mokka
wait $mokka || fail "owlet ended with $?"

beside_a_driver

remove owlet owlet-nvml
[ "$(cat /etc/nvml-mock/config.yaml)" = "of the user" ] || fail "a removal took a file that is not owlet's"
[ ! -e /run/owlet ] || fail "a removal left the state"
[ "$(cat /var/lib/owlet/inventory/latest/dmidecode)" = raw ] || fail "a removal took the inventory"
delete_inventories
[ ! -e /var/lib/owlet/inventory ] || fail "the inventory is still there"
[ "$(cat /var/lib/owlet/notes)" = mine ] || fail "a file beside the inventory is gone"
rm -r /var/lib/owlet
files > /tmp/after
same /tmp/before /tmp/after || fail "something is left"

library=$libdir/libnvidia-ml.so.1
echo "of an installer" > "$library"
refused install /packages/owlet-nvml*$amd64.$format
grep -q "$library" /tmp/said || { cat /tmp/said; fail "it does not say why"; }
[ "$(cat "$library")" = "of an installer" ] || fail "the library of another was changed"
