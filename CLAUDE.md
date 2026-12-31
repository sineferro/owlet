# owlet

Owlet is an agent for the guest of a simulated machine: it has a tyto guest show the machine that it stands for. Apart from that,
`owlet inventory` saves what any server lists about its hardware. Module `github.com/sineferro/owlet`, Go 1.27, for Linux. Windows
is out of scope and settled: no Windows code paths, shims, CI, install notes or review findings.

Read `docs/concepts.md` first, then `docs/architecture.md` and the package comment of the package you are changing.
`CONTRIBUTING.md` is the human version of the rules below. Rules for this machine alone, if any, are in `CLAUDE.local.md`
(git-ignored); read it too when it exists.

## What must hold

- **One fact has one owner.** The machine is tyto's, and owlet only shows it. It never makes up a value: what has no counterpart
  is listed.
- **The core knows no vendor.** What a vendor calls things stays in a view of its own, as `internal/mokka`, and out of
  `internal/state`.
- **Products are data.** What one has (its GPUs, links, limits, names) is in a file, as the GPU file.
- **A real machine is safe from it.** Without the port, which no real machine has, the units of the package do nothing. The
  timer of the inventory is off until its user enables it.
- **An inventory is raw data.** No message quotes it, only its owner can read it, and nothing sends it. No test runs the real
  tools.
- **Layers.** Imports go down only, and `layers_test.go` holds them to it. A new package gets its place there first.
  `docs/architecture.md` has the layers and what each may do.
- **libhootl has what is shared.** The frame of the command line, the YAML reader, the check of `docs/reference`, the lock on a
  directory, files that are replaced as a whole and the running of a tool are
  [libhootl](https://github.com/sineferro/libhootl)'s. A change to one of them is made there, not copied here.

## Data and licences (hard rules)

- No vendor's binary in the repository, a package, an image or a test, and none run in a test. Users bring their own.
- Code that is taken from Mokka (Apache-2.0) keeps its header, changes to it are marked, and `NOTICE` names it.
- Data of real units never enters this repository, its issues or its tests. Describe a value by where it is, its kind and its
  length.
- Agents push or change a remote only when the user asks.

## Verify by exit code

Judge every check by its exit code under `set -euo pipefail`. Never grep output for "PASS" or "ok".

```
make check          # all that CI runs but the next two and the checks with other projects, and says so at its end
make test-mokka     # after a change to internal/mokka or third-party/mokka
make test-packages  # after a change to packaging, with docker or nerdctl
```

- Fuzz only the targets whose code changed: `go test -run '^$' -fuzz '^FuzzReadPort$' ./internal/state`.
- A flaky test is a bug. Fix it, and prove the fix with `-count=500` on that test alone (`-run`).
- Report exit codes, not "green", and say which checks were not run. Whoever merges reruns them.

## Code standards

- Tight code: no slop, no API without a caller, no knob nothing sets.
- Standard library first, then the de facto library for the job. A new module gets its line in `scripts/release-modules.txt`.
- Only `internal/command` reads the clock, the machine's, and its tests drive it by `testing/synctest`. The linter keeps it out
  of the rest, and random numbers out of all.
- The simulator may malfunction: what it sends is held to a limit, and `docs/bounds.md` lists each. A new one gets its line.
- Exit codes are those of tyto: 0 to 5 mean the same in every command, and a command's own begin at 10. Each is in the command's
  help.
- `docs/reference` is generated, but for the glossary: a member or an option says what it is where it is defined, and
  `make reference` writes it.
- Comments are rare and say why, never how. Plain ASCII in code, comments and docs unless the character is test data. Lines at
  most 130 columns (tab width 4). Every Go file and script starts with the line
  `SPDX-License-Identifier: Apache-2.0`.
- The root holds `main.go` and the tests of the whole tree, and no other Go file.

## Test standards

- Every behaviour has a test that fails when it breaks. No near-duplicates, and none that passes on a stub's zero values.
- The tests of `x.go` are in `x_test.go`, or `x_<aspect>_test.go`.
- Tests wait on events, never on time.

## Commits

- The repository is self-contained. Code, comments, docs, file names and commit messages never cite outside documents, decision
  numbers, planning phases or PR numbers. Write the reason itself.
- Stage explicit paths. Never `git add -A`, `git add .` or `commit -a`.
- One change per commit, its message saying what changed and why.

## Working with agents

- An agent works in its own scratch copy, never in this repository.
- Stop only the processes you started, by PID. Never `pkill` or `killall`.
- Brief an agent fully: it knows only its prompt. Give it these rules and the checks it must pass, and rerun its checks by exit
  code.
