# Development

This page is for people who want to change owlet: how the code is laid out, tested and released. [Architecture](architecture.md)
describes the layers, and [CONTRIBUTING.md](../CONTRIBUTING.md) lists what a change needs to be merged.

You need Linux, Go 1.27, `make` and a C compiler, but no GPU. The program does not use cgo. The tests of `internal/mokka` do,
because of the NVML client.

## Packages

| Package | What it does |
| --- | --- |
| `internal/command` | The commands and the port |
| `internal/inventory` | Runs the tools of `owlet inventory`, and saves what they print |
| `internal/mokka` | Reads the GPU file, and turns a state into Mokka's files |
| `internal/state` | Reads the lines of the port, and writes and watches the state file |

## Make targets

`make help` lists all targets. `make check` runs what CI does, but for what needs a container, Mokka's library or another project,
and names that at its end: build, lint, SPDX headers, both architectures, tests, the race detector, the programs of a release, and
the file modes in the packages. It runs every test again, and `make check -j2` runs two parts at a time. These targets need more:

| Target | What it does | Needs |
| --- | --- | --- |
| `make test-mokka` | Builds the patched library, and checks what a running program sees when the GPUs change. Run it after a change to `internal/mokka` or `third-party/mokka` | `patch`, a C compiler |
| `make test-packages` | Builds the packages, installs, upgrades and removes them in containers of six distributions, and tests the units in a container that runs systemd. Run it after a change to `packaging`. `IMAGES=debian:13` limits it to one distribution | Docker or nerdctl, on amd64 |

## Tests

- The tests of `x.go` are in `x_test.go`. The tests that cover the whole repository are at the root: `layers_test.go`,
  `docs_test.go` and `release_test.go`.
- **Time** is simulated with `testing/synctest`. Nothing in such a test may wait for the kernel, so these tests use a port of
  their own instead of a real one.
- **The tools of an inventory** are stand-ins, scripts that a test writes. No test runs the real ones. A test process with
  `OWLET_TEST_INVENTORY` set takes an inventory, so that a test can kill it. With `OWLET_TEST_SMALL_FILES` too, its files cannot
  grow beyond 4 KiB, as on a full disk.
- **NVML** is loaded in a separate process, which is the same test program: `OWLET_TEST_NVML_READER` tells it to read the GPUs,
  and `OWLET_MOKKA_LIBRARY` names the library. Without the library, `TestLibrary` is skipped. The package tests use this program
  too.
- `OWLET_GPUS` names a GPU file for `TestGPUs`. `make test-mokka GPUS=FILE` sets it.
- `FuzzReadPort`, `FuzzFiles` and `FuzzDecoder` run their seeds as ordinary tests. `make fuzz` fuzzes each for `FUZZTIME`, 30
  seconds by default.

## Generated files

`make reference` writes `docs/reference` from the code: the help and exit codes of the commands, and the comments on the fields of
the file formats. Only the glossary is written by hand. `TestReference`, in three packages, fails if a page is out of date. Read
the diff before you commit it.

## Version

`scripts/version.sh` prints the version: the first seven characters of the commit, preceded by the tag if the commit has one, and
followed by `-dirty` if there are uncommitted changes. The build passes it to the linker, which sets `stamped` in
the package `main`. In an archive made by git there is no repository to ask, so the script reads
`scripts/archived.txt`, which git fills in. The script is that of
[libhootl](https://github.com/sineferro/libhootl/blob/main/docs/guides/release.md), in the version that `go.mod` names.

## CI and releases

`ci.yml` runs on every pull request, on every push to `main` and by hand. Its last job, `ci`, passes only if all others do, and is
the one that branch protection requires. The name of each other begins with its group: `lint` runs no program of the project,
`unit` has the Go tests, and `functional` runs what is built:

- `lint`: `make lint cross`
- `unit`: `make test race test-modes`
- `functional / e2e, release`: `make dist test-packages test-mokka`

A release starts when you push a tag, `vX.Y.Z`. `release.yml` does not run the tests again. Instead it refuses to continue unless
the tagged commit is on `main` and has passed `ci` there. It then builds the programs and the packages from
source, and puts them on a draft release, together with an SBOM for each program, the licenses of everything in it, and the
checksums. You publish the draft by hand. If a run fails, you can run it again: it replaces its own draft. Use a tag such as
`vX.Y.Z-rc.1` to rehearse a release.

If the tag is moved while `release.yml` runs, it does not create a draft. Do not move a tag after that either: the draft contains
the files of the commit that was tagged before.

`go tool release check`, a tool of libhootl, checks each program before it is released. A program has to link exactly the modules
that are listed in `scripts/release-modules.txt`, so add a new dependency there, and remove one that is gone. `TestReleaseBinary`
fails otherwise.

## Other projects

`integration.yml` checks a change against the latest releases of the projects that owlet works with. It runs on every pull
request, at each push to `main` and by hand. It is advice: a change may need the other project to change too, so branch
protection does not require it and a release does not wait for it. If it fails, it shows what the next release of the other
project must change. You can run its scripts with any source of that project, such as a clone next to this one:

| Script | What it does |
| --- | --- |
| `scripts/check-tyto.sh ../tyto` | Boots a small guest in tyto, and checks that the values of the machine and the removal of a part reach the state file and Mokka's files. The script's header lists what it needs |
| `scripts/check-roost.sh ../roost` | Has roost sanitize an inventory of invented hardware, and checks that it takes every file and leaves no identifier. It also runs with roost's main branch |

## Updating Mokka

`go.mod` names the commit of Mokka that the library is built from. The patches are for that commit, and `scripts/build-mokka.sh`
accepts them only if every line matches. After an update, run `make test-mokka` and `make test-packages`.
