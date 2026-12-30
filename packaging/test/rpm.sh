# SPDX-License-Identifier: Apache-2.0
#
# The parts of run.sh that are specific to an rpm.
format=rpm
amd64=x86_64
arm64=aarch64
license=/usr/share/licenses/owlet-nvml/LICENSE
libdir=/usr/lib64
contents() { # contents ARCHITECTURE
  for p in /packages/*"$1.rpm"; do
    rpm -qp --qf '%{NAME} %{ARCH} %{LICENSE}\n' "$p"
    rpm -qp --qf '[%{FILEMODES:perms} %{FILEUSERNAME}/%{FILEGROUPNAME} %{FILENAMES} %{FILELINKTOS}\n]' "$p" |
      sed 's/ *$//'
    rpm -qp --requires "$p" | grep -v '^rpmlib' | sed 's/^/requires /'
    rpm -qp --recommends "$p" | sed 's/^/recommends /'
    rpm -qp --conflicts "$p" | sed 's/^/conflicts /'
    rpm -qp --provides "$p" | sed 's/^/provides /; s/ = .*//'
    rpm -qp --scripts "$p" | grep -oE '^(pre|post)[a-z]+ scriptlet'
    echo
  done
}
install() { dnf install -y --disablerepo='*' "$@"; }
version() { rpm -q --qf '%{VERSION}' "$1"; }
remove() { rpm -e "$@"; }
delete_inventories() { rm -r /var/lib/owlet/inventory; } # as docs/guides/inventory.md says
beside_a_driver() {
  for stub in /work/stubs/*.rpm; do
    name=$(rpm -qp --qf '%{NAME}' "$stub")
    refused install "$stub"
    refused rpm -i "$stub"
    rpm -e owlet-nvml
    rpm -i "$stub"
    refused install /packages/owlet-nvml*x86_64.rpm
    refused rpm -i /packages/owlet-nvml*x86_64.rpm
    rpm -q "$name" || fail "$name is gone"
    rpm -e "$name"
    install /packages/owlet-nvml*x86_64.rpm
  done
}
