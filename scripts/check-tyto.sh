#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Runs owlet in a virtual machine of the tyto at DIR. The guest has a kernel, busybox and owlet, and reads the port as on a real
# system. The machine is one with an accelerator from tyto's own test data: its values must arrive in the state file and in
# Mokka's files, and so must its removal.
# Usage: scripts/check-tyto.sh DIR. It needs curl and jq. QEMU names a QEMU that the tyto supports, KERNEL a Linux kernel with
# the virtio console built in, as in Debian and Ubuntu, and BUSYBOX a static busybox. The latter two must be readable.
# It works in a new temporary directory, which it names and leaves there for its logs.
set -euo pipefail
[[ $# == 1 ]] || { echo "usage: check-tyto.sh DIR" >&2; exit 2; }
owlet=$(cd "$(dirname "$0")/.." && pwd -P)
tyto=$(cd "$1" && pwd -P)
[[ $(cd "$tyto" && GOWORK=off go list -m) == github.com/sineferro/tyto ]] || { echo "check-tyto.sh: $1 is no tyto" >&2; exit 2; }
QEMU=$(command -v "${QEMU:-qemu-system-x86_64}") || { echo "check-tyto.sh: there is no QEMU" >&2; exit 2; }
for file in "${KERNEL:?}" "${BUSYBOX:?}"; do
  [[ -r $file ]] || { echo "check-tyto.sh: $file cannot be read" >&2; exit 2; }
done

work=$(mktemp -d)
echo "the logs are in $work"
pid=
finish() {
  if [[ -n $pid ]]; then kill "$pid" 2> /dev/null || true; fi
  wait
}
trap finish EXIT
(cd "$tyto" && go build -o "$work/tyto" .)
mkdir -p "$work"/root/{bin,dev,proc,sys,run} "$work/vms"
(cd "$owlet" && CGO_ENABLED=0 go build -o "$work/root/bin/owlet" .)
sed 's/^gpus: .*/gpus: [accel1]/' "$owlet/internal/mokka/testdata/gpus.yaml" > "$work/root/gpus.yaml"
cp "$KERNEL" "$work/kernel"
install -m 755 "$BUSYBOX" "$work/root/bin/busybox"
cat > "$work/root/init" <<'END'
#!/bin/busybox sh
/bin/busybox --install -s /bin
export PATH=/bin
mount -t proc proc /proc && mount -t sysfs sys /sys && mount -t devtmpfs dev /dev
exec > /dev/ttyS1 2>&1
for port in /sys/class/virtio-ports/*; do
  if [ "$(cat "$port/name")" = tyto.state ]; then owlet follow --port "/dev/${port##*/}" --state /run/state.json & fi
done
owlet mokka --gpus /gpus.yaml --state /run/state.json --dir /run &
while sleep 1; do
  if [ -e /run/overrides.yaml ]; then echo "state $(cat /run/state.json)"; echo "mokka $(tr '\n' ' ' < /run/overrides.yaml)"; fi
done
END
chmod +x "$work/root/init"
(cd "$work/root" && find . | "$BUSYBOX" cpio -o -H newc > "$work/initrd" 2> /dev/null)
cd "$work"
(umask 077 && echo 'admin:check-password-1:Administrator' > accounts)
# The guest starts without a disk, and talks on a serial port of its own, as tyto has the first.
cat > qemu <<END
#!/bin/sh
exec "$QEMU" "\$@" -kernel "$work/kernel" -initrd "$work/initrd" -append "quiet panic=-1" \
  -chardev "file,id=said,path=$work/said" -device isa-serial,chardev=said,index=1
END
chmod +x qemu
firmware=$(cd "$(dirname "$QEMU")/../share/qemu" && pwd -P)
cat > vm.yaml <<END
qemu: ./qemu
code: $firmware/edk2-x86_64-code.fd
vars: $firmware/edk2-i386-vars.fd
directory: vms
state-port: true
END
token=not-a-secret-token-1
TYTO_ADMIN_TOKEN=$token ./tyto serve --roost "$tyto/testing/roost" --platform riser --accounts accounts --vm vm.yaml \
  --addr 127.0.0.1:0 --admin-addr 127.0.0.1:0 > tyto.log 2>&1 &
pid=$!

within() { # within SECONDS COMMAND...
  local end=$((SECONDS + $1))
  shift
  until "$@"; do
    if ((SECONDS >= end)) || ! kill -0 "$pid" 2> /dev/null; then
      echo "check-tyto.sh: never: $*. tyto, and the end of what the guest said:" >&2
      cat tyto.log >&2
      if [[ -e said ]]; then tail -n 5 said >&2; fi
      return 1
    fi
    sleep 0.5
  done
}
served() { admin=$(sed -n 's/^admin //p' tyto.log) && [[ -n $admin ]]; }
operator() { curl -sSf -H "Authorization: Bearer $token" "http://$admin/admin/v1/$1" "${@:2}"; }
value() { operator machine | jq -r --arg key "$1" '.state[] | select(.key == $key) | .value'; }
last() { tr -d '\r' < said | sed -n "s/^$1 //p" | tail -n 1; }
state_is() { [[ -e said && $(last state | jq -r --arg key "$1" '.[$key]' 2> /dev/null) == "$2" ]]; }
mokka_is() { [[ -e said ]] && last mokka | jq -e ".devices[\"0\"] | $1" > /dev/null 2>&1; }
held() { held=$(value q:accel1.temp0) && [[ $held == 36* ]]; } # it shows once the signal is sampled again

within 60 served
operator machine/hold -d '{"signal": "accel1.temp0", "value": "36.25"}'
within 60 held
within 120 state_is q:accel1.temp0 "$held"
for key in q:accel1.serial accel1.power accel1.health; do
  want=$(value "$key")
  [[ -n $want ]] || { echo "check-tyto.sh: tyto has no $key" >&2; exit 1; }
  within 60 state_is "$key" "$want"
done
within 60 mokka_is '.thermal.temperature_gpu_c == 36 and .failure == null'
echo "the guest has the state of the machine, and Mokka's files show it"
operator machine/remove -d '{"component": "accel1"}'
within 60 state_is f:accel1.absent ""
within 60 mokka_is '.failure.mode == "lost" and .thermal == null'
echo "an accelerator that is removed is lost there too"
