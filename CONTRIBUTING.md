# Contributing to owlet

Thanks for helping. Start with [the concepts page](docs/concepts.md), then read the comment of the package that you want to
change. This page says what a change needs to be merged.

You need Linux, Go 1.27, `make` and a C compiler, and no GPU.

## Keep real data out

Captures of real machines hold names, addresses, serials and secrets. Don't put any into the code, the tests or the docs,
and don't attach it to an issue or a pull request. If you have to mention a value, describe
it by its location, type and length, and never quote it.

## What owlet expects of a change

A pull request is complete: it includes the tests for what it changes, and CI passes. How you write them is up to you.
[`CLAUDE.md`](CLAUDE.md) says what we ask of AI coding agents; take what helps. These rules apply
to every change:

- **owlet makes nothing up.** It shows what the simulator says. If something has no counterpart in NVML, the docs
  say so.
- **Its units do nothing on a real server**, because a real server does not have the port. The timer of `owlet inventory` is
  the exception, and is off until its user enables it.
- **Products differ in data, not code.** What a product has belongs in a file, [the GPU file](docs/reference/gpus-file.md). A
  vendor's own terms belong in a view, such as `internal/mokka`.
- **No vendor's binary** belongs in the repository, a package or a test, and no test may run one.
- **Mokka.** A change to its library is a patch in `third-party/mokka`. Code that you take from Mokka keeps its
  license header.
- **Layers.** `layers_test.go` says what each package may import, and fails for a package that it does not list, so add a new one
  there first. [Architecture](docs/architecture.md) describes the layers.
- **Limits.** Everything that the simulator sends has a limit. List each one in [bounds](docs/bounds.md).
- **Dependencies.** List every module that the program links in `scripts/release-modules.txt`.
- **Time.** Only `internal/command` reads the clock, and its tests drive that with `testing/synctest`. The one exception is
  `internal/inventory`, which hands the machine's clock to the lock that it waits for. Tests wait on events, never on time.
- **Form.** Plain ASCII, lines of at most 130 columns, and every Go file and script starts with the line
  `SPDX-License-Identifier: Apache-2.0`. `make reference` generates `docs/reference` from the code, except for the glossary.

## Checks

```
make check          # build, lint, SPDX headers, arm64, tests, race, the programs of a release, file modes in the packages
make test-mokka     # after a change to internal/mokka or third-party/mokka
make test-packages  # after a change to packaging, with docker or nerdctl
```

CI runs all three on a pull request. Its workflows run make targets, but for setup, a release, and the checks with other projects,
which are `scripts/check-roost.sh` and `scripts/check-tyto.sh`. `make help` lists all targets, and
[the development page](docs/development.md) says what each needs.

## Commits and pull requests

- Commit messages say what changed and why.
- Keep the repository self-contained: code, comments, docs and commit messages explain themselves rather than pointing at an
  outside document, ticket or planning note.
- Your contribution is licensed under Apache-2.0, like the rest of the repository.
