# GPUs, by Mokka

[Mokka](https://github.com/NVIDIA/k8s-test-infra) is NVIDIA's own mock of its library NVML. `owlet mokka` writes the files
that Mokka's library reads, so that programs which use NVML see the GPUs of the simulated server.

```
owlet mokka [--gpus /etc/owlet/gpus.yaml] [--state /run/owlet/state.json] [--dir /run/owlet/mokka]
```

It keeps two files up to date in Mokka's directory, which must exist when it starts:

- `config.yaml` says what each GPU is. A program reads it once, when it starts.
- `overrides.yaml` says where each GPU is and what is true of it now. A program rereads it at most once a second.

## A value that cannot be shown

If owlet cannot show a value, it reports that value as unknown and logs one line on stderr when that starts. This covers a
temperature, a power, the lanes of a link and the health, and also a number of a module, slot or tray that is not from 0 to 255,
or a text that NVML has no room for: more than 29 characters for a serial number, 79 for a part number, or 15 for a chassis serial
number.

A UUID, a PCI address or a fabric GUID is different, because programs tell GPUs apart by them. If one is malformed, or two GPUs
share one, owlet exits with an error that names it and leaves both files unchanged.

## Restarts and containers

**The files stay while owlet is stopped or restarts.** Without them, running programs would see healthy GPUs, and new ones would
see none until they are restarted. A reboot of the guest removes them, because they are in memory. After a reboot, a program that
is not [ordered after the unit](install.md#a-program-that-uses-gpus) may start before the files exist, and then sees no GPU.

**The library in `owlet-nvml` reads `/run/owlet/mokka`**, not `/etc/nvml-mock` as the original Mokka does. If you have files in
`/etc/nvml-mock`, owlet does not touch them. To use them, set `MOCK_NVML_CONFIG=/etc/nvml-mock/config.yaml` in the program's
environment. A container that uses the library needs the directory at the same path:
`--volume /run/owlet/mokka:/run/owlet/mokka:ro`.

**Programs cannot change the GPUs**, not even as root, because the simulator owns the state. The library refuses a GPU reset, a
new power limit and most other changes. A memory limit and a reset of the NVLink error counters report success, but do nothing.

## Your GPU file

`/etc/owlet/gpus.yaml` describes your GPUs: which key of the state holds which fact, the limits, and everything else that Mokka
should report. It must begin with these lines:

```
apiVersion: owlet/v0
kind: GPUs
```

**The format may still change while it is `v0`.** A release that changes it says so in its notes. The block `mokka` follows the
version of Mokka that the release is built with, so an update of Mokka may also change what that block accepts.

**To find the keys**, look at `/run/owlet/state.json` in the guest once `owlet` runs: it has every key that the simulator sends
now. The names come from the platform's `hardware.yaml`, the file that describes the simulated server's parts to tyto. [roost's
reference](https://github.com/sineferro/roost/blob/main/docs/reference/roost.md#hardwareyaml) documents it. When `owlet mokka`
starts, it logs a GPU name that the state never mentions, and the key of a temperature, power, module, slot, tray or link that is
missing although the state has other readings of that GPU. It cannot tell whether the other keys are wrong or the platform does
not have them, so compare those yourself.

[The reference](../reference/gpus-file.md) lists what the file may contain. [The
example](../../internal/mokka/testdata/gpus.yaml) describes a made-up tray with two GPUs.

The block `mokka` is in Mokka's own format, and owlet passes it on without knowing all of its fields. To check your file against
Mokka's code, run this in a clone of this repository, with Go and a C compiler. It finds misspelt fields and values of the wrong
type, but not every value that Mokka ignores:

```
make test-mokka GPUS=FILE
```

## What a program sees

| In the simulated server | In NVML |
| --- | --- |
| UUID, serial and part number, PCI address, module, fabric GUID, slot, tray index, chassis serial number | The same, as they were when the program started |
| Temperature, power | The same |
| A temperature above the GPU's maximum, or at its slowdown limit or above | The software thermal throttle flag; from the slowdown limit on, the hardware flag too |
| An NVLink without lanes | The link is down |
| A fault | A lost GPU with Xid 79, or uncorrectable memory errors with Xid 95. The GPU file says which |
| The GPU has no power, or is powering on or off | A lost GPU with Xid 79 |
| Health "critical" without such a fault | The memory error. **This is a stand-in**: DCGM reports it as a failure, but no BMC said that memory failed |

**Not shown at all**: health "warning", which NVML has no word for; throttling because of power; links between two GPUs of the
same server, because the file describes the same links for every GPU; and the Xid line in the kernel log, which DCGM also reads.

## What is not known

The state may lack a fact about a GPU. A program then sees this:

| Missing | In NVML |
| --- | --- |
| A temperature, a power, a serial number or a part number | "Not supported". The limits of that temperature or power are missing too, because Mokka keeps them together |
| The whole place: module, slot, tray, chassis serial number and fabric GUID | "Not supported" |
| Part of the place | 0, or an empty text for the chassis serial number |
| A link | The link exists, and is down |
| The UUID or the PCI address | One that Mokka makes up. Owlet logs this on stderr when it starts |

**The state must still identify a GPU while it is removed**, by its UUID, PCI address, serial and part number. tyto keeps the
serial number. A program reads these once, when it starts. If the UUID and PCI address are missing at that moment, the program
keeps the made-up ones for as long as it runs, even after the GPU returns. Owlet does not remember them for you.

- A made-up UUID is different in every program.
- A made-up PCI address follows from the GPU's index: 00:00.0 for the first, 01:00.0 for the second. If another GPU or a switch
  has that address, owlet exits with an error.

**Mokka also makes up values that owlet does not log.** Whatever your `mokka` block leaves out gets Mokka's own default, and a
program cannot tell. Set at least these, as the example does:

- `pci`: the PCI device and subsystem. The default is an A100.
- `compute_capability`: the default is CUDA 8.0.
- `bar1_memory`: the default is 256 MiB.
- `nvlink.defaults.duty_cycle`: the traffic on each NVLink that is up. The default is 5% of its rate since the guest started, and
  0 means the default too, so the example has a very small number.

Utilization, PCIe throughput and ECC error counts are 0.

## A GPU that is lost, and comes back

**A program can start on a lost GPU without noticing.** It still gets a handle and a UUID, and learns that the GPU is lost only
when it reads a value. After that NVML refuses the handle too.

**A GPU that comes back is healthy.** Its errors disappear from NVML within a second. DCGM keeps reporting a GPU that had a memory
error as failed. According to the source of version 4.8.0, it forgets an Xid 95 only when its engine stops; we have read that
code, but not tested it.

## What tyto sends of a GPU

The names are those of the parts and signals in the platform's `hardware.yaml`. For a part `gpu0`:

| Key | Value |
| --- | --- |
| `q:gpu0.serial` | The serial number, if the platform gives the part one. It stays while the part is removed |
| `q:gpu0.uuid`, `q:gpu0.part-number` | From tyto v0.11.0: the UUID and the part number, if the platform gives the part them |
| `q:gpu0.temp0` | A signal. The name after the dot can be anything, and the value is always a number: a temperature, a power in W, or a constant such as the module or the slot |
| `gpu0.power` | `on`, `off`, `powering-on` or `powering-off`, if the part is powered separately. It is not a number of watts |
| `gpu0.health` | `ok`, `warning` or `critical` |
| `gpu0-nvlink0.link-width` | The lanes of a link, 0 when it is down. Each NVLink must be a part of its own |
| `f:gpu0.absent` | The part is removed: `machine-remove` of the operator's API takes it off the bus |
| `f:gpu0.dark`, `.misseat`, `.fallback` | The part is dead after a flash, badly seated, or running its other firmware |

To show the UUID, the part number and the PCI address, name their keys in your GPU file as `uuid`, `partNumber` and
`pciAddress`. The example leaves them out. The key of the PCI address is `{gpu}.pci-address`. tyto sends it from v0.11.0 on,
if the platform's PCI layout has the part and no slot of the virtual machine does. It is the address in the machine that is
simulated, not in the guest.

**These do not get through yet:**

- The fabric GUID. tyto can send a GUID of a part, `q:gpu0.guid`, but nobody has checked that it is the one that NVML means.
- A memory error. Health "critical" is the only sign of one.

## Mokka's library

`make mokka` builds the library into `local/mokka`, from Mokka's source at the commit that `go.mod` names, with the patches in
[third-party/mokka](../../third-party/mokka). They change this:

- NVLinks can go down while a program runs, and the number of links includes those that are down.
- If `config.yaml` is missing or invalid, there are no GPUs. The original shows eight that do not exist.
- `config.yaml` is read from owlet's directory only, unless `MOCK_NVML_CONFIG` names another file, and `/config/topology.yaml` is
  not read at all.
- Programs cannot change the GPUs.

**Owlet needs the patched library**: the original rejects an `overrides.yaml` that mentions a link, and then ignores all of it.
`make test-mokka` builds the patched one and tests the rows of [the table above](#what-a-program-sees) with a program that keeps
running.
