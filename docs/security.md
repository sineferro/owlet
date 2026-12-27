# Security

Owlet runs as root in a virtual machine that is used for testing, next to programs that its user installs. This page says what it
protects, and against whom. To report a vulnerability, see [SECURITY.md](../SECURITY.md).

## What is protected

| Asset | Why it matters |
| --- | --- |
| Root privileges in the virtual machine | Owlet has them, although its units give up most of them |
| Serial numbers of a server, in [an inventory](guides/inventory.md) | They identify the server and its owner |
| What programs see | They take the files in `/run/owlet` as the truth about the machine's GPUs |
| A real server on which the package was installed by mistake | The package `owlet` must not change it |

## Threat model

- **The simulator is trusted, but may malfunction.** Owlet shows what it says, true or not, because that is its purpose. The
  simulator may also send garbage, incomplete lines or nothing at all. Owlet limits [the size of a line and of the whole
  state](bounds.md#what-the-simulator-sends), and reports what it cannot read.
- **The administrator of the machine is trusted**, and so are the files that they put into `/etc/owlet`. These are still checked
  strictly: an unknown key is an error.
- **Other users of the machine are not trusted.** They can read the state, but must not be able to change it or to gain privileges
  through owlet.

## On a real server

**The package `owlet` does nothing there by itself.** Without the port, systemd skips `owlet.service` and no state is written.
`owlet-mokka.service` runs only if there is a state. `owlet wait` looks for the port and for a virtio-serial controller on the PCI
bus, and only reads. All that remains is the empty directory `/run/owlet`, which is in memory and disappears at the next boot or
when the package is removed. [The inventory](#the-inventory) is off until you turn it on.

**The package `owlet-nvml` does change a machine**: it installs a library in the place of NVIDIA's. It refuses to install if it
finds a driver, either loaded or as a library in the distribution's usual place. The rpm also declares a conflict. [The
guide](guides/install.md#beside-a-driver) says what happens if a driver is installed later.

## What the units may do

`owlet.service` and `owlet-mokka.service` run as root, because root owns the port and the directory. They have far fewer
privileges than root normally has:

- They have no capabilities and cannot gain any (`NoNewPrivileges`).
- The file system is read-only for them, except for their own directory in `/run`. They cannot see home directories, and have a
  private `/tmp`.
- `owlet.service` can read character devices, but cannot write to them or open disks. `owlet-mokka.service` cannot use any of the
  machine's devices.
- They have no network access.
- They cannot create namespaces, load kernel modules or change kernel settings, and can use only the system calls that an ordinary
  service needs.

Every user can read the files that the units write (mode 0644), but only root can change them. They describe the simulated
machine.

## The inventory

`owlet inventory` is the one part that is meant for real servers too. Its output is raw data of the server.

- **It is off.** Nothing runs it but you, or the timer of the package if you enable it.
- **It stays on the server.** Owlet sends it nowhere. It writes to the directory that you name, and beside it to a hidden work
  directory, `.NAME.unfinished-NUMBER`, and with `--rotate` to `DIR.previous`.
- **Only root can read it.** The directory has mode 0700 and the files 0600 from the moment that they are made, whatever the
  umask. If a parent directory belongs to another user, that user can still rename or remove the result.
- **No message holds its contents.** Owlet discards what a tool prints on stderr, and says only which tool failed, and how. Of
  `dmidecode` and `lshw` it also says whether they wrote there at all.
- **It runs four programs as root**, without a shell and with an environment of its own. It looks for them only in `/usr/sbin`,
  `/usr/bin`, `/sbin` and `/bin`, not in your `PATH`. Each has [a limit on its time and
  output](bounds.md#the-tools-of-an-inventory).
- **The result of a killed run never has the final name.** It keeps its hidden name until the next run removes it.
- **Removing the package keeps the inventories.** [The guide](guides/inventory.md#every-week) says how to delete them.

`owlet-inventory.service` keeps two of root's capabilities: `CAP_SYS_ADMIN`, without which the kernel hides most registers of PCI
devices, and `CAP_SYS_RAWIO` for `/dev/mem`. It can read devices and write to none, except for the generic SCSI devices, which
`lshw` opens for writing too when it asks disks for their names. The file system is read-only for it, except for
`/var/lib/owlet/inventory`. It sees the network interfaces, but cannot send or receive IP packets.

To share an inventory, [sanitize it with roost](guides/inventory.md#take-one) first.

## Vendor programs and the library

- **No package contains or downloads a vendor's binary.** You bring programs such as `nvidia-smi` yourself, under their own
  license.
- **The library runs inside the program that loads it**, with that program's privileges. The one in `owlet-nvml` is
  [Mokka](https://github.com/NVIDIA/k8s-test-infra), built from source at the commit named in `go.mod`, whose checksum is in
  `go.sum`, with the patches in [third_party/mokka](../third_party/mokka).
- **It reads its files from `/run/owlet/mokka`**, unless the program's own environment says otherwise: `MOCK_NVML_CONFIG` and
  `MOCK_NVML_OVERRIDES` name other files, `MOCK_TOPOLOGY_CONFIG` adds one, and `MOCK_NVML_NUM_DEVICES` creates GPUs when there is
  no config. This affects only that program.
- **It writes no files.** It refuses a GPU reset or a new power limit, even for root.

## Errors and logs

An error message names a file, a key or a GPU, and says what is wrong with it. If two GPUs have the same identity, the message
includes it. That identity belongs to the simulated machine, not to a real one.
