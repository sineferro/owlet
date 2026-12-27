# Architecture

This page shows how the code is organized. [Concepts](concepts.md) explains the pieces, [the data path](data-path.md) how the
state moves, and [implementation notes](implementation-notes.md) how the trickier mechanisms work.

## Two processes

`owlet follow` and `owlet mokka` run as separate processes, each in its own systemd unit. They share nothing but the state file,
so a view that you write yourself works in exactly the same way as `owlet mokka`. `owlet wait` is only used at boot:
`owlet.service` runs it to find out whether there is a port, and is skipped if there is none.

```
main.go
   |
internal/command       follow, mokka, wait and inventory; the port and the clock
   |          \
   |        internal/mokka     turns the state file into Mokka's two files, as the GPU file says
   |          /
internal/state         a line of the port, the machine in memory, the state file
```

`internal/inventory` stands apart: it runs the tools of `owlet inventory` and saves what they print, and uses neither the port nor
the state.

Three more packages stand beside these: `internal/program` is a command-line framework that owlet shares with other programs,
`internal/yamlfile` reads configuration files, and `internal/reference` contains the tests that keep `docs/reference` in step with
the code.

## Layers

A package may import only packages in the layers below it, and `layers_test.go` enforces this. Add a new package to its table
first.

1. `internal/state` is the core. It handles the state in memory and in its file, and knows nothing about vendors.
2. Views, such as `internal/mokka`, turn the state file into something that programs can read. They do not know about each other
   and do not open the port.
3. `internal/inventory` imports nothing from this module. It is the only package that starts other programs. `internal/command`
   gives it their time limit.
4. `internal/program` handles exit codes, help, version, shell completion and the reference pages. `internal/yamlfile` reads
   configuration files. These two and `internal/reference` import nothing from this module. They are copies of packages in other
   projects, which are named in each copy, and a fix has to be made in all of them.
5. `internal/command` opens the port and starts the views. It is the only package that reads the clock, with one exception:
   `internal/program` lets a second signal end the program from one second after the first. No package uses the network.
6. The root has `main.go` and the tests that cover the whole repository.

All packages are internal, so no other module can import them.

## The port

`state.ReadPort` reads the port from one opening until it ends. `keep`, in `internal/command/follow.go`, runs it in a loop: it
opens the port again whenever it ends or a line cannot be read, because tyto sends the whole state at each opening.

## Beside the Go code

- `packaging/` contains the systemd units, the udev rule, the package descriptions and scripts, and the `Dockerfile` that builds
  the files for the packages. The tests in `packaging/test/` run in containers of the supported distributions.
- `third_party/mokka/` contains the patches to Mokka's library. The library itself is not in the repository:
  `scripts/build-mokka.sh` builds it.
- `examples/` contains cloud-init files.
