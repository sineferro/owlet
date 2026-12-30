# SPDX-License-Identifier: Apache-2.0
#
# The parts of run.sh that are specific to a deb.
format=deb
amd64=amd64
arm64=arm64
license=/usr/share/doc/owlet-nvml/copyright
libdir=/usr/lib/x86_64-linux-gnu
contents() { # contents ARCHITECTURE
  for p in /packages/*"$1.deb"; do
    dpkg-deb -f "$p" Package Architecture Depends Recommends Conflicts Provides
    dpkg-deb --ctrl-tarfile "$p" | tar -t | grep -vE '^\./(control|md5sums)$' | tr '\n' ' '
    echo
    dpkg-deb -c "$p" | awk '{ print $1, $2, $6, $7, $8 }' | sed 's/ *$//'
    echo
  done
}
# There is no network, so that these packages are the only choice.
install() { apt-get install -y "$@" < /dev/null; }
version() { dpkg-query -f '${Version}' -W "$1"; }
installed() { [ "$(dpkg-query -f '${db:Status-Status}' -W "$1" 2> /dev/null)" = installed ]; }
remove() { apt-get remove -y "$@"; }
delete_inventories() { apt-get purge -y owlet; }
beside_a_driver() {
  library=$libdir/libnvidia-ml.so.1
  for stub in /work/stubs/*.deb; do
    name=$(dpkg-deb -f "$stub" Package)
    dpkg --purge owlet-nvml
    dpkg -i "$stub"
    [ "$(cat $library)" = "of a driver" ] || fail "$name is no stand-in for a driver"
    for how in install "dpkg -i"; do
      refused $how /packages/owlet-nvml*amd64.deb
      grep -q "driver.*$library" /tmp/said || { cat /tmp/said; fail "it does not say why"; }
      installed "$name" || fail "$name is gone"
      ! installed owlet-nvml || fail "owlet-nvml is beside $name"
      [ "$(cat $library)" = "of a driver" ] || fail "the library of $name was changed"
    done
    dpkg --purge "$name"
    install /packages/owlet-nvml*amd64.deb
  done
  # A driver that is installed later. dpkg refuses its file, but not its link.
  refused dpkg -i /work/stubs/libnvidia-compute*.deb
  dpkg -i /work/stubs/libnvidia-ml1*.deb
  [ "$(cat $library)" = "of a driver" ] || fail "the link of a later driver is not there"
  dpkg --purge libnvidia-ml1 owlet-nvml
  install /packages/owlet-nvml*amd64.deb
}
