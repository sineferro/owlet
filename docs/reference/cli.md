<!-- Generated from the code by make reference. Do not edit. -->

# Command line

What each command says with `--help`.

## `owlet`

```text
Owlet is the host agent of a simulated server. It runs in the server's virtual machine, keeps the state of the machine in
a file that any program can read, and shows its GPUs to programs that use NVIDIA's NVML.

follow reads the server's state from the simulator's port and keeps a file up to date with it. mokka turns that file
into the files of Mokka's library, which stands in for NVIDIA's NVML. wait waits for the port when the machine starts.
In the machine, the units owlet.service and owlet-mokka.service run all three.

inventory has nothing to do with these: it saves what the operating system of any server lists about its hardware.

Usage:
  owlet [flags]
  owlet [command]

Available Commands:
  completion  Generate the autocompletion script for bash, zsh or fish
  follow      Keep a file up to date with the machine's state
  inventory   Save what the operating system lists about the hardware
  mokka       Show the machine's GPUs through NVIDIA's Mokka
  version     Print the version of this build
  wait        Wait for tyto's port, and fail if there is none

Flags:
  -h, --help[=true|false]      help for owlet
      --version[=true|false]   print the version of this build

Use "owlet [command] --help" for more information about a command.
```

## `owlet completion`

```text
Generate the autocompletion script for bash, zsh or fish.

Exit codes:
  0   done
  2   usage error: a bad flag or argument
  5   internal error

Usage:
  owlet completion [flags]
  owlet completion [command]

Available Commands:
  bash        Generate the autocompletion script for bash
  fish        Generate the autocompletion script for fish
  zsh         Generate the autocompletion script for zsh

Flags:
  -h, --help[=true|false]   help for completion

Use "owlet completion [command] --help" for more information about a command.
```

## `owlet completion bash`

```text
Generate the autocompletion script for bash.

Exit codes:
  0   done
  2   usage error: a bad flag or argument
  5   internal error

Usage:
  owlet completion bash [flags]

Flags:
  -h, --help[=true|false]   help for bash
```

## `owlet completion fish`

```text
Generate the autocompletion script for fish.

Exit codes:
  0   done
  2   usage error: a bad flag or argument
  5   internal error

Usage:
  owlet completion fish [flags]

Flags:
  -h, --help[=true|false]   help for fish
```

## `owlet completion zsh`

```text
Generate the autocompletion script for zsh.

Exit codes:
  0   done
  2   usage error: a bad flag or argument
  5   internal error

Usage:
  owlet completion zsh [flags]

Flags:
  -h, --help[=true|false]   help for zsh
```

## `owlet follow`

```text
Read the machine's state from tyto's port and keep a file up to date with it, until SIGINT, SIGTERM or SIGHUP.

The port must exist at the start: "owlet wait" waits for it. The file is one JSON object, and each change replaces it as
a whole. follow tells systemd that it is ready once it has written the file, which it does when the first whole state
arrives. Before that, it ignores what an earlier reader left in the port. While the simulator says nothing, the file
stays as it is.

When the port ends or sends a line that cannot be read, follow opens it again and gets the whole state anew. It logs a
bad line on stderr, and repeats the same message once a minute at most.

Exit codes:
  0   stopped by a signal
  2   usage error: a bad flag, or a port or file that is missing or cannot be used
  5   internal error
  10  the simulator uses a different state format

Usage:
  owlet follow [flags]

Flags:
  -h, --help[=true|false]   help for follow
      --port string         the port on which tyto sends the state (default "/dev/virtio-ports/tyto.state")
      --state string        the file to write the state to. Its directory must exist (default "/run/owlet/state.json")
```

## `owlet inventory`

```text
Save what this server's operating system lists about its hardware, in a new directory. It works on any server,
with or without a simulator, and sends nothing anywhere. It must run as root. Only one can run at a time for all
results in the same parent directory.

These are the files, and the commands whose output they hold:

  dmidecode     dmidecode
  lspci-vvv     lspci -D -nn -vvv
  lshw.json     lshw -json
  sys-devices   find /sys/devices

They hold serial numbers and addresses, and only root can read them. Before you share them, replace those with
"roost capture sanitize", which reads this directory.

A tool that is missing, fails, prints too much or takes longer than five minutes does not stop the others. inventory
says so on stderr and in the file missing.txt. It also does so if dmidecode or lshw writes on stderr, because its
listing may then lack something. The directory appears when all tools have ended. A run that is killed leaves only a directory
.NAME.unfinished-NUMBER beside it, which the next run for the same directory removes.

Exit codes:
  0   all four files are there
  2   usage error: a bad flag, not root, or a directory that is a link or cannot be written
  4   the directory has something in it (with --rotate, something else than an inventory), or another run is at work beside it
  5   internal error
  10  the directory is there, but a file is missing or may lack something
  11  no tool gave anything, or a signal stopped the run: the directory was not written

Usage:
  owlet inventory --out DIR [flags]

Flags:
  -h, --help[=true|false]     help for inventory
      --out string            the directory to write, which must be empty or not exist; required
      --rotate[=true|false]   replace an earlier inventory in that directory, and keep it as DIR.previous, but never in place of the last whole one
```

## `owlet mokka`

```text
Keep the files that Mokka's library reads up to date with the state file that "owlet follow" writes, until SIGINT,
SIGTERM or SIGHUP.

The files are config.yaml and overrides.yaml, and each change replaces a file as a whole. mokka reports a value that it
cannot show as unknown, and logs one line on stderr when that starts. It also logs when a GPU has no UUID or PCI address.
If a UUID, PCI address or fabric GUID is invalid or used twice, mokka exits and leaves both files unchanged.
It tells systemd that it is ready once it has written both.

The package has an example of the file that describes the GPUs, /usr/share/owlet/gpus.example.yaml.

Exit codes:
  0   stopped by a signal
  2   usage error: a bad flag, or a file or directory that is missing or cannot be used
  5   internal error
  10  the state cannot be read, or a UUID, PCI address or fabric GUID in it is invalid or used twice

Usage:
  owlet mokka [flags]

Flags:
      --dir string          the directory for Mokka's files, which must exist (default "/run/owlet/mokka")
      --gpus string         the file that describes the GPUs (default "/etc/owlet/gpus.yaml")
  -h, --help[=true|false]   help for mokka
      --state string        the file to read the state from. Its directory must exist (default "/run/owlet/state.json")
```

## `owlet version`

```text
Print the version of this build.

Exit codes:
  0   done
  2   usage error: a bad flag or argument
  5   internal error

Usage:
  owlet version [flags]

Flags:
  -h, --help[=true|false]   help for version
```

## `owlet wait`

```text
Wait until the port exists, for up to five seconds. The kernel finds a port some time after its controller, so
a program that starts at boot may be too early. If there is no virtio-serial controller on PCI, as on any real server,
wait fails at once.

Exit codes:
  0   the port exists
  1   there is no port
  2   usage error: a bad flag, or a port path that cannot be checked
  5   internal error

Usage:
  owlet wait [flags]

Flags:
  -h, --help[=true|false]   help for wait
      --port string         the port on which tyto sends the state (default "/dev/virtio-ports/tyto.state")
```
