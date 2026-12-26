---
name: dev-workflow
description: Use when changing owlet's Go code, tests, generated references, packages or units, or the patches to Mokka.
---

# Make a change in owlet

`CLAUDE.md` holds the rules and the checks. This is the order to work in, and where a change reaches.

## Work in this order

1. Read the package comment of the package you change, and its place in `docs/architecture.md`.
2. Write the tests and see each fail on an assertion, not on the build.
3. Implement until they pass.
4. Run `make reference` if the change moves an option, an exit code or a member of a file. Read the difference.
5. Run the checks of `CLAUDE.md`.

## Where a change reaches

- A new package or import: the table in `layers_test.go` first.
- An option or an exit code of a command: `internal/command`, then `make reference`. The units in `packaging/` call the commands.
- A line of the port: `internal/state/state.go`, `docs/data-path.md`, and tyto, which writes it.
- What a GPU shows: `internal/mokka`, the table in `docs/guides/gpus.md`, and `make test-mokka`.
- A key of the GPU file: `internal/mokka/gpus.go`, the example `internal/mokka/testdata/gpus.yaml`, which the package has too,
  then `make reference`.
- A limit or a time: `docs/bounds.md`. What a unit may do: `docs/security.md`.
- A unit, a script or a file of a package: `packaging/`, the lists `packaging/test/deb.txt` and `packaging/test/rpm.txt`,
  `docs/guides/install.md`, and `make test-packages`.
- A dependency: `scripts/release-modules.txt`, and `NOTICE` if code was taken.
- `internal/program`, `internal/yamlfile`, `internal/reference`, or the waiting in `internal/command/port.go`: these are copies,
  and their comments say whose twin they are. Say in the pull request that the twin has to change too. `make copies` compares
  them.

## Patches to Mokka

Each patch in `third_party/mokka` is on top of the ones before it, at the commit that `go.mod` names, and has to fit without fuzz.
Its head says what it is for, its origin and its licence. A changed file says so in its own header. `make test-mokka` runs the
patches' own tests too.

## Traps

- In a `testing/synctest` test nothing may wait for the kernel, or time does not move: use a port as the one of
  `internal/command/follow_test.go`.
- Keep `TMPDIR` short: some tests open a unix socket under it.
- `TestLibrary` is skipped where no library is named, so `make check` says nothing of what a program sees.
- A flake is fixed, not rerun. Prove the fix with `-count=500 -run '^TestName$'`.
