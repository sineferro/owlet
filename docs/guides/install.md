# Get owlet into a guest

| Package | Contains | Needs |
| --- | --- | --- |
| `owlet` | The program, statically linked, and its systemd units | systemd 249 or newer |
| `owlet-nvml` | Mokka's library, in the place of NVIDIA's `libnvidia-ml.so.1` | glibc 2.14 on amd64, 2.17 on arm64 |

The packages are for amd64 and arm64. Those for amd64 are tested on Debian 12 and 13, Ubuntu 22.04 and 24.04, and Rocky Linux 9
and 10 as rebuilds of RHEL.

1. **Turn on the port.** In the settings file that you give to `tyto serve --vm`, set `state-port: true`. [tyto's
   guide](https://github.com/sineferro/tyto/blob/main/docs/guides/host-vm.md#the-state-of-the-machine) describes that file. You
   need tyto v0.6.0 or newer.
2. **Get the packages** from a [release](https://github.com/sineferro/owlet/releases). If there is none yet, or you want your own
   build, run `make packages` in a clone of this repository. It needs Docker or nerdctl, and puts them into `local/packages`.
3. **Install both** in the guest:

   ```
   apt-get install ./owlet_VERSION_amd64.deb ./owlet-nvml_VERSION_amd64.deb   # Debian, Ubuntu
   dnf install ./owlet-VERSION.x86_64.rpm ./owlet-nvml-VERSION.x86_64.rpm     # RHEL and its rebuilds
   ```
4. **Describe your GPUs** in [the GPU file](gpus.md#your-gpu-file), `/etc/owlet/gpus.yaml`, then run
   `systemctl restart owlet-mokka`.

## Beside a driver

**`owlet-nvml` is for machines without NVIDIA's driver.** If there is a driver, or another library in its place, the package
refuses to install and the driver stays:

| | A driver is already installed | A driver is installed later |
| --- | --- | --- |
| deb | The package's script refuses, with both `apt-get` and `dpkg` | `dpkg` refuses a driver package that contains `libnvidia-ml.so.1` as a file, such as Ubuntu's. **Debian's own package replaces the link** through `update-alternatives`, and programs then use the driver's library: purge `owlet-nvml` |
| rpm | The packages conflict, so `dnf` and `rpm` refuse. The script also refuses a driver that was not installed as a package | `dnf` and `rpm` refuse, unless the driver is not a package |

## With cloud-init, or on another distribution

**With cloud-init**, any image that supports it works. There is [an example for Debian and
Ubuntu](../../examples/user-data.debian.yaml), and [one for RHEL](../../examples/user-data.rhel.yaml). They download the packages
and your GPU file from a server of yours.

**On another distribution**, unpack the `tar.gz` files at the root of the file system. They contain the same files as the deb.
Move the library from `usr/lib/x86_64-linux-gnu` to a directory that your loader searches, then run `ldconfig`,
`systemctl daemon-reload` and `systemctl start owlet`.

## A vendor's programs

**No package contains or needs a vendor's binary.** You bring programs such as `nvidia-smi` yourself, under their own license.
Read it first: it may allow the program only with the vendor's own hardware. The packages that contain `nvidia-smi` depend on
the driver's library, which conflicts with `owlet-nvml`, so copy only the program.

## The units

- **`owlet.service`** runs `owlet follow`. It starts at boot, and also when the port appears later or comes back. Without the port
  systemd skips it, which does not count as a failure: immediately if the guest has no virtio-serial controller, otherwise after
  `owlet wait` has waited five seconds. It is ready when the state file is written. The boot does not wait for it.
- **`owlet-mokka.service`** runs `owlet mokka`. `owlet.service` starts it when there is a state and `/etc/owlet/gpus.yaml` exists.
  An example of that file is in `/usr/share/owlet/gpus.example.yaml`. The unit is ready when both of Mokka's files are written.
  After you add or change your file, run `systemctl restart owlet-mokka`.

The package also has `owlet-inventory.service` and its timer. They are off, and belong to [the inventory](inventory.md).

## A program that uses GPUs

**Start it after the units.** Put this in its unit, or in a drop-in if you did not write the unit:

```
[Unit]
After=owlet-mokka.service
```

If the service is skipped, missing or has failed, the program starts anyway. If the port exists but the simulator says nothing,
the program waits up to 30 seconds, then starts and sees no GPU. `systemctl start` and the installation of the package wait as
long.

**This order does not help if the port appears more than five seconds late**, or after the boot. Owlet then starts after your
program, which sees no GPU until you restart it. Wait until `owlet-mokka` is active, then `systemctl restart` the program.

## When something fails

Look at both units and their log:

```
systemctl status owlet owlet-mokka
journalctl -u owlet -u owlet-mokka
```

| What you see | What it means |
| --- | --- |
| `owlet` is `inactive (dead)` | There is no port. Check that tyto has `state-port` turned on for this guest |
| `owlet` says `activating (start)` | The simulator has not sent a state yet |
| `owlet-mokka` is `inactive (dead)` | `/etc/owlet/gpus.yaml` or the state file does not exist |
| Either says `activating (auto-restart)` | It failed, and the log says why. systemd tries again every 10 seconds, so it recovers by itself once the cause is gone. `systemctl --failed` does not list it |
| Both are active, but a program sees no GPU | The program started first. Restart it |
| A value stays "not supported", or a link stays down | The simulator does not send its key. The key in your GPU file may be misspelt: compare it with those in `/run/owlet/state.json`. The log of `owlet-mokka` names the ones that are clearly wrong |

## Turn it off, and remove it

**To turn owlet off**, run `systemctl mask --now owlet owlet-mokka`. `systemctl disable` has no effect, and after a plain `stop`
the next boot starts it again. A package upgrade restarts the units that are running, and leaves alone those that you stopped.

Removing the package deletes `/run/owlet`. It keeps the files that you put into `/etc/owlet`, and [the
inventories](inventory.md#every-week) in `/var/lib/owlet/inventory`. A purge of the deb deletes the inventories too.

`owlet` and `owlet-mokka` run as root, but without capabilities and with a read-only file system, except for their own directory
in `/run`. [Security](../security.md#what-the-units-may-do) has the details.
