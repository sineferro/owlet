# SPDX-License-Identifier: Apache-2.0
#
# Runs as root in a container whose PID 1 is systemd, and tests /packages. A pipe replaces the port, because no udev is running.
# See scripts/test-packages.sh.
set -eu
export LC_ALL=C DEBIAN_FRONTEND=noninteractive
fail() { echo "FAILED: $*" >&2; journalctl -o cat --no-pager -n 40 >&2; exit 1; }
is() { # is UNIT PROPERTY VALUE
  got=$(systemctl show --property "$2" --value "$1")
  [ "$got" = "$3" ] || fail "$1: $2 is '$got' and not '$3'"
}
until_so() { timeout 20 sh -c "until $1; do sleep 0.1; done" || fail "never: $1"; }
pid() { systemctl show --property MainPID --value "$1"; }
says() { printf '{"format":1,"all":%s}\n' "$(tr -d '\n' < /test/state.json)" > $port; }

until_so 'systemctl is-system-running | grep -qE "running|degraded"' # a container lacks some of what a machine has
cp /test/gpu-user.service /etc/systemd/system/

# Without the port.
dpkg -i /packages/owlet_*amd64.deb
for unit in owlet owlet-mokka; do
  is $unit ActiveState inactive
  is $unit StartLimitIntervalUSec 0
  is $unit RestartUSec 10s
  is $unit Type notify
done
[ -z "$(ls -A /run/owlet)" ] || fail "a unit that is skipped leaves files"
systemd-analyze verify /usr/lib/systemd/system/owlet.service /usr/lib/systemd/system/owlet-mokka.service
systemd-analyze verify /usr/lib/systemd/system/owlet-inventory.service /usr/lib/systemd/system/owlet-inventory.timer
udevadm verify /usr/lib/udev/rules.d/60-owlet.rules
grep -qxF 'SUBSYSTEM=="virtio-ports", ATTR{name}=="tyto.state", TAG+="systemd", ENV{SYSTEMD_WANTS}+="owlet.service"' \
  /usr/lib/udev/rules.d/60-owlet.rules || fail "the udev rule is another"

! systemctl show --property After --value multi-user.target | grep -q owlet.service ||
  fail "the boot waits for owlet"

# The inventory is off until the user turns it on, and an upgrade leaves that as it is.
timer=owlet-inventory.timer
enabled() { [ "$(systemctl is-enabled $timer)" = "$1" ] || fail "the timer is not $1"; }
enabled disabled
is $timer ActiveState inactive
is owlet-inventory ActiveState inactive
[ ! -e /var/lib/owlet ] || fail "there is an inventory that nobody asked for"
systemctl enable --now $timer
is $timer ActiveState active
dpkg -i /packages/owlet_*amd64.deb
enabled enabled
is $timer ActiveState active
systemctl disable --now $timer
dpkg -i /packages/owlet_*amd64.deb
enabled disabled
is $timer ActiveState inactive

# The unit keeps the newest inventory and the one before. The stand-ins come before the tools that a machine has in /usr/bin.
inventory=/var/lib/owlet/inventory
for tool in dmidecode lspci lshw find; do
  printf '#!/bin/sh\necho "Handle $(cat /run/serial)"\n' > /usr/sbin/$tool
  chmod +x /usr/sbin/$tool
done
for serial in first second third; do
  echo $serial > /run/serial
  systemctl start owlet-inventory
done
grep -qx "Handle third" $inventory/latest/lspci-vvv && grep -qx "Handle second" $inventory/latest.previous/lspci-vvv ||
  fail "these are not the newest two"
[ "$(ls $inventory/latest | tr '\n' ' ')" = "dmidecode lshw.json lspci-vvv sys-devices " ] || fail "a file is missing"
[ "$(ls -A $inventory | wc -l)" = 2 ] || fail "there are more than two"
[ "$(stat -c %a $inventory $inventory/latest $inventory/latest/lspci-vvv | tr '\n' ' ')" = "700 700 600 " ] ||
  fail "others can read it"
echo 'exit 1' > /usr/sbin/lshw
systemctl start owlet-inventory || fail "a failing tool fails the unit"
[ -s $inventory/latest/missing.txt ] || fail "it does not say what is missing"
rm /usr/sbin/dmidecode /usr/sbin/lspci /usr/sbin/lshw /usr/sbin/find
systemctl enable $timer
dpkg --remove owlet
[ -s $inventory/latest/lspci-vvv ] && [ -s $inventory/latest.previous/lspci-vvv ] || fail "a removal took an inventory"
[ ! -L /etc/systemd/system/timers.target.wants/$timer ] || fail "a removal left the timer enabled"
dpkg -i /packages/owlet_*amd64.deb
[ -s $inventory/latest/lspci-vvv ] || fail "installing it again took the inventory"
dpkg --purge owlet
[ ! -e /var/lib/owlet ] || fail "a purge left the inventory"
dpkg -i /packages/owlet_*amd64.deb
enabled disabled

# A loaded driver, as far as a container can imitate one.
mount -t tmpfs none /proc/driver
mkdir /proc/driver/nvidia
echo loaded > /proc/driver/nvidia/version
! dpkg -i /packages/owlet-nvml_*amd64.deb > /tmp/said 2>&1 || fail "it was not refused beside a loaded driver"
grep -q "/proc/driver/nvidia/version$" /tmp/said || { cat /tmp/said; fail "it does not say why"; }
umount /proc/driver
dpkg -i /packages/owlet-nvml_*amd64.deb

# owlet starts owlet-mokka, and a program that is ordered after owlet-mokka waits for both.
cp /usr/share/owlet/gpus.example.yaml /etc/owlet/gpus.yaml
systemctl daemon-reload
port=/dev/virtio-ports/tyto.state
mkdir -p /dev/virtio-ports
mkfifo $port
systemctl start --no-block owlet.service gpu-user.service
until_so '[ "$(systemctl show --property SubState --value owlet)" = start ]'
is gpu-user ActiveState inactive
says
until_so 'grep -q EXAMPLE-GPU-0002 /run/seen'
is owlet-mokka ActiveState active

# An upgrade restarts what is running, and nothing else.
while :; do says; sleep 0.5; done &
trap "kill $!" EXIT
upgrade() { dpkg -i /packages/owlet_*amd64.deb; }
owlet=$(pid owlet) mokka=$(pid owlet-mokka)
upgrade
is owlet ActiveState active
is owlet-mokka ActiveState active
[ "$(pid owlet)" != "$owlet" ] && [ "$(pid owlet-mokka)" != "$mokka" ] || fail "an upgrade leaves the old program"
systemctl stop owlet-mokka
upgrade
is owlet ActiveState active
is owlet-mokka ActiveState inactive
systemctl stop owlet
upgrade
is owlet ActiveState inactive
# The GPUs stay visible while owlet is stopped.
ls /run/owlet/state.json /run/owlet/mokka/config.yaml /run/owlet/mokka/overrides.yaml

# Removing the package stops both units, and installing it again starts them.
systemctl start owlet
owlet=$(pid owlet)
dpkg --remove owlet
[ ! -e "/proc/$owlet" ] || fail "it runs after its removal"
upgrade
is owlet ActiveState active
is owlet-mokka ActiveState active
