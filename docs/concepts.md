# Concepts

[tyto](https://github.com/sineferro/tyto) simulates a server: its management controller (BMC), and a virtual machine that runs the
server's own operating system, the guest. The simulated server has parts, such as GPUs, but programs in the guest cannot see them
by themselves. Owlet is the agent in the guest: it reads the server's state from the simulator, and keeps it where any program can
read it. Views built on that show a kind of part in the way that programs expect. The one here shows GPUs, through NVML.

## The pieces

- **The machine** is the simulated server. tyto owns the facts about it, and owlet only shows them.
- **The state** is what the simulator tells the guest about the machine: text values under **keys** that tyto defines, such as
  `q:gpu0.temp0`. A **fault** has a key for as long as it lasts.
- **The port** is a virtio-serial device, `/dev/virtio-ports/tyto.state`, through which the guest reads the state. It reports the
  machine's true state, even when the BMC reports something else because it is out of date or has a fault of its own.
- **The file** `/run/owlet/state.json` holds the current state. `owlet follow` keeps it up to date.
- **A view** is any program that reads the file and presents part of the machine. You can write one in any language, without using
  owlet's code. `owlet mokka` is the only view here.
- **Mokka** is NVIDIA's mock of NVML, the library that programs use to query GPUs. The package `owlet-nvml` contains a [modified
  build](guides/gpus.md#mokkas-library) of it, which reads the files that `owlet mokka` writes.
- **The GPU file**, `/etc/owlet/gpus.yaml`, says which key holds which fact about each GPU, and describes everything else about
  the GPUs. You write it.

[The data path](data-path.md) describes the formats and the order of events, and [the glossary](reference/glossary.md) defines the
terms.

## Principles

- **The core knows no vendor.** It passes on values under tyto's keys. Only a view knows what a key means.
- **Products are data.** The GPU file says which GPUs a machine has, with their links and limits.
- **Owlet invents nothing.** What the state does not say is shown as unknown, or not at all. Mokka does fill in some values of its
  own: [the guide](guides/gpus.md#what-is-not-known) lists them, and owlet logs a line when it does so for a UUID or a PCI
  address.
- **Without the port, the units do nothing.** A real server has no such port, so `owlet.service` is skipped. It leaves only an
  empty directory, `/run/owlet`, until the next boot.
- **Data flows one way.** Nothing in the guest can change the machine through owlet.

## The inventory

`owlet inventory` is a separate use, for real servers too. It saves what the operating system lists about the hardware, so that
[roost](https://github.com/sineferro/roost) can sanitize it. It reads no state and shows nothing to programs. [Its
guide](guides/inventory.md) says how to use it.

## What owlet is not

- **It does not emulate a GPU.** Programs can only query the GPUs through NVML. They cannot run anything on them.
- **It does not claim to behave like a real GPU.** A program sees what the simulator says, translated by [this
  table](guides/gpus.md#what-a-program-sees).
- **It does not provide InfiniBand cards.** [cuckoo](https://github.com/sineferro/cuckoo) simulates those.

## Not done yet

- Owlet does not read [the PCI address](guides/gpus.md#what-tyto-sends-of-a-gpu) that tyto sends of a GPU.
- Owlet does not write an Xid to the kernel log, as a real driver does. After a restart it could not tell whether it had already
  written the line, and DCGM reads the log from its beginning.
- A view learns of a change only from the file. There is no socket to subscribe to.
- NVLink partitions and the health of the fabric are not shown, because they do not belong to a single machine.
