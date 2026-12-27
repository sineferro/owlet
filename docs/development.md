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
| `internal/program` | A command-line framework that several projects share. A copy |
| `internal/yamlfile` | Reads configuration files, and explains what is wrong with one. A copy |
| `internal/reference` | For tests: keeps `docs/reference` in step with the code. A copy |

## Make targets

`make help` lists all targets. `make check` runs every check that needs neither a container nor Mokka's library: build, lint, SPDX
headers, both architectures, tests, the race detector, and the file modes in the packages. These targets need more:

| Target | What it does | Needs |
| --- | --- | --- |
| `make test-mokka` | Builds the patched library, and checks what a running program sees when the GPUs change. Run it after a change to `internal/mokka` or `third_party/mokka` | `patch`, a C compiler |
| `make copies` | Compares the three copied packages with those in cuckoo. Run it after a change to one of them | A clone of cuckoo in `../cuckoo`, or elsewhere with `TWIN=DIRECTORY` |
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
- `FuzzReadPort`, `FuzzFiles` and `FuzzRead` run their seeds as ordinary tests. `make fuzz` fuzzes each for `FUZZTIME`, 30
  seconds by default.

## Generated files

`make reference` writes `docs/reference` from the code: the help and exit codes of the commands, and the comments on the fields of
the file formats. Only the glossary is written by hand. `TestReference`, in three packages, fails if a page is out of date. Read
the diff before you commit it.

## Version

`scripts/version.sh` prints the version: the first seven characters of the commit, preceded by the tag if the commit has one, and
followed by `-dirty` if there are uncommitted changes. The build passes it to the linker, which sets `stamped` in
`internal/program`. In an archive made by git there is no repository to ask, so the script reads `scripts/archived.txt`, which git
fills in.

## CI and releases

CI lints every push. On every pull request and every push to `main` it also runs the tests (`unit.yml`), the race detector
(`race.yml`), the release build (`build.yml`), `make test-mokka` (`mokka.yml`) and `make test-packages`
(`packages.yml`). On a pull request the job `full suite` passes only if all of them do, including lint.

A release starts when you push a tag, `vX.Y.Z`. `release.yml` does not run the tests again. Instead it refuses to continue unless
the tagged commit is on `main` and has passed all of these workflows there. It then builds the programs and the packages from
source, and puts them on a draft release, together with an SBOM for each program, the licenses of everything in it, and the
checksums. You publish the draft by hand. If a run fails, you can run it again: it replaces its own draft. Use a tag such as
`vX.Y.Z-rc.1` to rehearse a release.

If the tag is moved while `release.yml` runs, it does not create a draft. Do not move a tag after that either: the draft contains
the files of the commit that was tagged before.

`scripts/check-release-binary.sh` checks each program before it is released. A program may only link the modules that are listed
in `scripts/release-modules.txt`, so add a new dependency there.

## Other projects

Three workflows check a change against the latest release of a project that owlet works with. They run on every pull request, on
every push to `main` and by hand. They are advice: a change may need the other project to change too, so `full suite` does not
include them and a release does not wait for them. If one fails, it shows what the next release of the other project must change.
You can run their scripts with any source of that project, such as a clone next to this one:

| Workflow | Script | What it does |
| --- | --- | --- |
| `tyto.yml` | `scripts/check-tyto.sh ../tyto` | Boots a small guest in tyto, and checks that the values of the machine and the removal of a part reach the state file and Mokka's files. The script's header lists what it needs |
| `cuckoo.yml` | `scripts/check-copies.sh ../cuckoo` | Compares the three copied packages |
| `roost.yml` | `scripts/check-roost.sh ../roost` | Has roost sanitize an inventory of invented hardware, and checks that it takes every file and leaves no identifier. It also runs with roost's main branch |

## Updating Mokka

`go.mod` names the commit of Mokka that the library is built from. The patches are for that commit, and `scripts/build-mokka.sh`
accepts them only if every line matches. After an update, run `make test-mokka` and `make test-packages`.
