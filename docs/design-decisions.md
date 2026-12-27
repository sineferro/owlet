# Design decisions

This page gives the reasons for choices that are not obvious from the code. [Concepts](concepts.md) explains the pieces, and
[implementation notes](implementation-notes.md) how the code upholds these choices.

## What owlet is for

**The guest and the BMC should describe the same machine.** If a simulated server's BMC reports eight GPUs and its guest has none,
you cannot use it to test GPU software. With owlet, a fault that you inject in the simulator shows up on both sides.

**The guest shows the machine itself, not the BMC's view of it.** A BMC can be out of date or have a fault of its own. On a real
server the operating system does not see that either, and software has to cope with the difference.

**The simulator owns the facts.** Owlet has no setting for a temperature or a fault. If it had, the simulator and owlet could
disagree, and nobody could say which was right.

**Owlet is a separate project that runs in the guest.** The simulator works from outside the virtual machine and changes nothing
in it. Software that is installed in the guest has to follow the distributions there, and needs its own packages and releases.

**It reuses an existing mock instead of writing its own.** Mokka is NVIDIA's own mock of NVML, and models it better than a second
one would. Owlet only keeps Mokka's files up to date.

**It reports what it does not know.** A mock that silently fills gaps misleads the software that is tested on it. [What is not
known](guides/gpus.md#what-is-not-known) has the list.

## Data and code

**A file describes the machine, and code decides how to show it.** The GPU file names the keys, the links and the limits. To
support another GPU server you write a file, and do not need a new release of owlet.

**The core passes on keys that it does not know.** The simulator defines the keys and may change them. When it does, only a view
and its configuration have to follow.

**Views are connected by a file, not by an API.** A view can be written in any language, restarted on its own, and tested without
a simulator, on a file written by hand. The cost is that each view reads the whole state at every change, but the state is small.

## Threat model

**The simulator may malfunction, but it is not an attacker.** That is why its input has [limits](bounds.md), and why owlet
recovers from a line that it cannot read. Owlet does not judge whether what the simulator says is true.

**A real server must stay safe.** Someone may install the package on one by mistake, or use the same disk image for real and
simulated servers. So the units start only if the port exists, and no real server has it.

## The state

**A separate command waits for the port.** The kernel finds a port some time after its controller, so the unit runs `owlet wait`
as a condition before `owlet follow`. systemd skips a unit whose condition fails, but restarts one whose program fails, and on a
machine without the port it would do so forever. When you run `owlet follow` yourself, a missing port is treated as a mistake.

**An unreadable line is reported at once**, because nobody knows when the next line will arrive. Owlet then opens the port again
and gets the whole state.

**Owlet skips what the port still holds for an earlier reader.** That can be the end of a line, or changes to a state that owlet
has not seen. A complete line that cannot be read is an error even there. Otherwise owlet would silently wait forever for a
simulator that never sends a valid state.

**The state file is replaced as a whole, with a later modification time.** A reader gets either the old state or the new one,
never a mix. Some readers detect a change only by time and size, and two files written in quick succession can have the same time.

## Mokka

**The GPU file starts with `apiVersion` and `kind`, and uses the same naming style as the simulator's files.** If you pass the
wrong kind of file, or one of another version, the error says so. Only the block `mokka` uses Mokka's own names, because owlet
passes it on unchanged.

**Owlet refuses whatever Mokka would refuse.** If Mokka cannot use a file, it only prints a line on stderr, and then shows no GPUs
or healthy ones.

**`overrides.yaml` is written before `config.yaml`.** A program that starts between the two then sees no GPUs, rather than GPUs at
0 degrees with all their links up.

**The files are in `/run`**, which is in memory, so nothing survives a reboot. Owlet leaves `/etc/nvml-mock` alone, because
someone may keep their own files there.

**Owlet defines its own types for Mokka's files.** Mokka's types depend on the NVML client, which needs cgo, and cannot express a
link that is down. The tests read owlet's output with Mokka's own code. Owlet reads the GPU file with the same YAML library as
Mokka, so that both understand it in the same way.

**The library is changed by patches.** The top of each patch says what it is for:

- **Links can go down while a program runs.** Without the patch, a program sees the links as they were when it loaded the library.
- **The number of links counts those that exist**, whether they are up or down. DCGM reads the number once and never looks at a
  link beyond it.
- **Without a `config.yaml` there are no GPUs.** The original shows eight made-up ones, which a program would take for the
  machine's.
- **`config.yaml` is read from one place only.** The original looks next to the library first.
- **Programs cannot change the GPUs**, for example by a reset or a power limit. That would overwrite the state of the machine.

**Health "critical" is shown as a memory error.** This is a stand-in, chosen because DCGM reports a memory error as a failure.

## The inventory

**It is separate from showing the machine.** `follow` and `mokka` write what the simulator says, for programs in a guest.
`inventory` only reads what the operating system says, on any server. It shares no file, port or unit with them, so neither can
break the other.

**It is off by default.** Its output holds the serial numbers of a real server. Nobody should have such files because they
installed a package, so the command runs only when called, and the package does not enable the timer.

**It saves the output of the usual tools, unread.** roost knows how to sanitize exactly these. A format of owlet's own would need
a second sanitizer. For the same reason owlet does not sanitize anything itself.

**It does not collect from many servers, send or compare.** You already have a way to run a command on a fleet and to copy files,
and it knows your keys and networks.

**Without root it refuses, rather than saving less.** `lspci` and `lshw` do not fail for another user, but silently leave things
out. Nobody could tell such a result from a whole one later.

**A tool that fails leaves no file, and a file says so.** Half a listing looks like a server with half the hardware.

**`dmidecode` and `lshw` are held to what they write on stderr, and `lspci` is not.** `dmidecode` says only there that a table
is broken, and still reports success. `lshw` has nothing to say there when it runs as root and without a terminal. `lspci` also
warns on healthy servers, so every inventory of one would be called incomplete.

**One lock covers a whole run and the parent directory.** Two inventories at once list the same server twice. The lock is on the
directory itself, so it leaves no file behind.

## The packages

**The package enables `owlet.service` itself.** It does nothing without a port, so there is no reason to make you enable it. The
timer of [the inventory](#the-inventory) is different, and stays off.

**Removing the package keeps the inventories.** The state is made again at any time, but an inventory of last week is not. The
cost is that raw data stays on a server without the program that made it. A deb has a second step for this, the purge, which
deletes them. An rpm has none, so [the guide](guides/inventory.md#every-week) gives the command.

**The boot does not wait for owlet.** Otherwise a silent simulator would hold it up. Only services that are ordered after owlet
wait.

**There is no container image.** Owlet needs the guest's port and has to start before the programs that use the GPUs, which a
systemd unit does. A container that uses the GPUs needs only the library and the directory `/run/owlet/mokka`.

**There is no tool that writes a cloud-init seed**, only examples, because your own user-data can take in the few lines.

**A failed unit is restarted forever**, because the simulator may be repaired later.

**The deb of `owlet-nvml` declares no conflict, and its script refuses to install instead.** With a conflict, `apt-get install -y`
would remove an existing driver to satisfy it. The rpm does declare a conflict.

**The library is built on an old Ubuntu release.** A library that is linked against an old glibc also runs with the newer ones of
all supported distributions. The program does not use cgo, so a single build of it runs everywhere.

## The code

**A test enforces the layers, not a linter setting.** A package that is missing from its table makes the test fail.

**`internal/program`, `internal/yamlfile` and `internal/reference` are copies.** They are too small to justify a dependency
between projects. The same goes for the few lines in `internal/command/port.go` that wait for a port and notify systemd, which
cuckoo also has.

**An update of Mokka gets a pull request of its own**, because the patches fit exactly one of its commits.
