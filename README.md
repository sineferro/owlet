# owlet

<img src="docs/owlet.svg" alt="" width="150" align="right">

[![ci][ci badge]][ci] [![integration][integration badge]][integration]
[![Belfry Nightly][nightly badge]][nightly] [![release][release badge]][releases]

[ci badge]: https://github.com/sineferro/owlet/actions/workflows/ci.yml/badge.svg?branch=main
[ci]: https://github.com/sineferro/owlet/actions/workflows/ci.yml?query=branch%3Amain
[integration badge]: https://github.com/sineferro/owlet/actions/workflows/integration.yml/badge.svg?branch=main
[integration]: https://github.com/sineferro/owlet/actions/workflows/integration.yml?query=branch%3Amain
[nightly badge]: https://github.com/sineferro/belfry/actions/workflows/nightly.yml/badge.svg?branch=main
[nightly]: https://github.com/sineferro/belfry/actions/workflows/nightly.yml?query=branch%3Amain
[release badge]: https://img.shields.io/github/v/release/sineferro/owlet
[releases]: https://github.com/sineferro/owlet/releases

Owlet is the host agent of a simulated server. It runs in the server's virtual machine, reads the live state of the machine from
the simulator, and keeps it in a file that any program can read. Its first use is GPUs: it shows them to any program that uses
NVIDIA's NVML library.

[tyto](https://github.com/sineferro/tyto) simulates a server: its management controller (BMC), and a virtual machine that runs the
server's own operating system, the guest. The simulated server has parts, such as GPUs, with temperatures, links and faults, but
programs in the guest cannot see them by themselves. Owlet brings that state into the guest.

**Use it** to test software that runs on GPU servers and reads their state, such as a monitoring agent, when you have no such
server.

**It is young.** Owlet needs tyto v0.6.0 or newer, with the setting `state-port` turned on: that gives the guest [the
port](docs/data-path.md#the-port) that owlet reads. [Not everything about a GPU](docs/guides/gpus.md#what-tyto-sends-of-a-gpu)
gets through yet, and its UUID, part number and PCI address need tyto v0.11.0.

**There are two packages.** `owlet` does nothing by itself on a real server, because the port is not there. `owlet-nvml` installs
a library in the place of NVIDIA's `libnvidia-ml.so.1`, so it is only for machines without NVIDIA's driver, and refuses to install
beside one. Neither contains vendor binaries: you bring programs such as `nvidia-smi` yourself.

## Where this fits

- **Below it** is [tyto](https://github.com/sineferro/tyto), which simulates one server and owns its state. Without tyto you can
  only [try owlet](docs/guides/try.md) on a state that you write yourself.
- **Above it** is [parliament](https://github.com/sineferro/parliament), which runs many tytos as one site with shared power,
  cooling and cables. Owlet does not need it.
- **Beside it** is [cuckoo](https://github.com/sineferro/cuckoo), a simulated network card for the same guest.
  [belfry](https://github.com/sineferro/belfry) has [a lab](https://github.com/sineferro/belfry/tree/main/labs/tinkerbell) that
  uses owlet.

## Start here

1. **[Try it](docs/guides/try.md)** on any Linux computer, without a GPU or a virtual machine.
2. **[Install it in a guest](docs/guides/install.md)** from the deb, the rpm or with cloud-init.
3. **[Describe your GPUs](docs/guides/gpus.md)**, and see what programs then report.

[Concepts](docs/concepts.md) explains the pieces.

## The commands

```
owlet follow     read the server's state from the port, and keep a file up to date with it
owlet mokka      turn that file into the files of Mokka, NVIDIA's mock of NVML
owlet wait       wait for the port when the guest starts, and fail if there is none
owlet inventory  save what any server's operating system lists about its hardware, for roost to sanitize
owlet version    print the version of this build
```

In a guest, the package's systemd units run the first three for you. `owlet inventory` is separate from them and also for real
servers: it runs only when you call it, or turn on its timer. [Its guide](docs/guides/inventory.md) says more. Your own programs
can read the state file too, in any language: see [the file](docs/data-path.md#the-file).

## Read

- Concepts: [what owlet is](docs/concepts.md), [how the state moves](docs/data-path.md), [how owlet is put
  together](docs/architecture.md), [security](docs/security.md), [bounds](docs/bounds.md),
  [design decisions](docs/design-decisions.md), [implementation notes](docs/implementation-notes.md).
- Guides: [try it](docs/guides/try.md), [install it in a guest](docs/guides/install.md),
  [describe your GPUs](docs/guides/gpus.md), [save an inventory of a server](docs/guides/inventory.md).
- References: [commands](docs/reference/cli.md), [exit codes](docs/reference/exit-codes.md),
  [the GPU file](docs/reference/gpus-file.md),
  [a line of the state](docs/reference/state-format.md), [glossary](docs/reference/glossary.md).
- Contributing: [CONTRIBUTING.md](CONTRIBUTING.md), [how owlet is laid out and tested](docs/development.md).

## Build and test

You need Linux and Go 1.27. The tests also need a C compiler.

```
make build       # the program, ./owlet
make test        # the tests
make check       # all that CI runs, but for what needs a container, Mokka's library or another project
make packages    # deb, rpm and tar.gz, with Docker or nerdctl
```

## License

Licensed under Apache-2.0 (`LICENSE`). The patches in `third-party/mokka` contain lines of Mokka's source, which has the same
license. `NOTICE` names it.

Owlet is not affiliated with NVIDIA or endorsed by it. NVIDIA and the names of its products are trademarks of
NVIDIA Corporation.
