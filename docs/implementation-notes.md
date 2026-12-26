# Implementation notes

These are the mechanisms that a contributor is most likely to trip over: what each guarantees, how it works, and what breaks if
you simplify it. [Architecture](architecture.md) shows the pieces, and [design decisions](design-decisions.md) gives the reasons
behind them.

## Opening the port again

**Guarantee.** After the port ends, or sends a line that cannot be read, the state file becomes correct again without a restart.

**How.** `keep` in `internal/command/follow.go` reads until the port ends, waits 100 ms and opens the port again. Every opening
starts with the whole state, so nothing carries over from the previous one.

**Trap.** If nobody has the other end of a virtio-serial port open, a read returns end-of-file at once instead of blocking.
Without the wait, the loop would use a whole CPU core.

## Where a reader starts

**Guarantee.** Owlet never applies changes to a whole state that it has not seen.

**How.** `state.ReadPort` skips lines until the first one with `all`, even lines that are not JSON, because they may be left over
from an earlier reader. The tail of a line is never valid JSON. So a line that is valid, but has no format or a value of the wrong
type, is an error even there, and so is a line that is too long. Another format is always an error, because waiting does not help.
After the first whole state, any unreadable line is an error.

**Trap.** `bufio.Scanner` also returns a last line that has no newline. If the port closed in the middle of a message, that is a
fragment, which may still be valid JSON. The split function in `ReadPort` drops it.

## Replacing files

**Guarantee.** A reader of the state file, `config.yaml` or `overrides.yaml` gets either the old version or the new one, never a
mix, and can tell that the file has changed.

**How.** `state.Replace` writes a new file next to the old one, gives it a later modification time, and renames it. It does not
sync, because the files are in memory and never outlive the machine.

**Trap.** Mokka's library detects a change by time and size. Two versions written within one tick of the kernel's clock have the
same time, and "36" is as long as "37". So `Replace` sets the time itself if the clock has not moved on.

**Trap.** The temporary file has a fixed name, so that the next run overwrites what a killed program left behind. That is why each
path can have only one writer.

## Watching the state file

**Guarantee.** A view always gets the newest state, although it may miss one in between.

**How.** `state.Watch` starts watching the directory before it reads the file for the first time, so it cannot miss a change
between the two. It reads the whole file after each event, and also when the kernel reports that it dropped events.

**Trap.** A watch on the file itself would keep following the old file after the rename. The directory also has to survive a
restart of `owlet follow`, which is why the units set `RuntimeDirectoryPreserve`. If the directory is removed, the program exits,
because there is nothing left to watch.

## Errors and unknown values

**Guarantee.** A bad value affects only that value, and one GPU is never mistaken for another.

**How.** `reading` in `internal/mokka/reading.go` keeps two lists for each GPU. `errs` holds invalid UUIDs, PCI addresses and
fabric GUIDs. Any of these rejects the whole state, and the files stay as they were. `amiss` holds values that are shown as
unknown. Each is logged on stderr when it starts, and not again while it lasts.

**Trap.** Owlet never sees Mokka's errors. Mokka prints them on the stderr of whichever program loaded the library, and shows no
GPUs or healthy ones. So owlet itself has to catch whatever Mokka would refuse, and every new field needs its own check.

## Mistakes in the GPU file

**Guarantee.** Owlet logs a wrong key or GPU name only when the state shows that it is wrong.

**How.** tyto leaves out whatever cannot be read, such as the temperature of a part without power, and whatever a platform does
not have, such as a serial number. A missing key is therefore not a mistake in itself. `mistakes` in `internal/mokka/files.go`
reports a key only if the state has another reading of the same GPU, and a name only if no key in the state contains it. `Keep`
logs both for the first state only.

**Trap.** The keys of the power state, the health and the identity are never reported, because a platform may not have them.

## Null and missing values

**Guarantee.** A repaired GPU is healthy again, and a GPU whose temperature is unknown shows none.

**How.** In `overrides.yaml`, null clears the previous value, so the fields of `override` in `internal/mokka/files.go` do not have
`omitempty`. `config.yaml` is read only once, so unknown values are simply omitted there.

**Trap.** With `omitempty` in an override, a program would keep seeing the last failure for as long as it runs. A GPU without
NVLinks needs an empty list, not a missing one: without a list, Mokka reports every link as up.

## Readiness

**Guarantee.** A service that is ordered after one of the units finds its files in place.

**How.** Both units have `Type=notify`. `owlet follow` notifies systemd after it has written the first state, and `owlet mokka`
after it has written both of its files.

**Trap.** A silent simulator therefore delays everything that is ordered after `owlet.service`, for up to the 30 seconds that a
start may take. [The boot itself does not wait](design-decisions.md#the-packages).

## The version of a build

**Guarantee.** A program reports the commit that it was built from, preceded by the tag if the commit has one.

**How.** `scripts/version.sh` asks git, or reads `scripts/archived.txt`, which git fills in when it creates an archive. The build
passes the result to the linker, which sets `stamped` in `internal/program`. Without it, the program reports the version that Go
recorded.

**Trap.** With `-trimpath`, Go does not record `-ldflags` in the program, and the linker silently ignores a variable name that
does not exist. So `scripts/check-release-binary.sh` looks for the version in the finished program.
