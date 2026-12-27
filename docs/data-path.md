# The data path

This page follows the state of a machine from the simulator to a program in the virtual machine. [Concepts](concepts.md) explains
the pieces, and [bounds](bounds.md) lists the limits.

```
tyto --- port ---> owlet follow ---> /run/owlet/state.json ---> views: owlet mokka, or one of your own
                                                                         |
                           a program <--- Mokka's library <--- config.yaml, overrides.yaml
```

Data flows one way. Nothing in the guest can change the machine through owlet.

## The port

Set `state-port: true` in the file that you give to `tyto serve --vm`, and the guest gets a virtio-serial port,
`/dev/virtio-ports/tyto.state`. tyto writes lines of JSON to it. The first line has the whole state. Each later line has only the
keys that changed, with their new values, or `null` for a key that is gone:

```
{"format":1,"all":{"gpu0-nvlink0.link-width":"4","q:gpu0.temp0":"40.7"}}
{"format":1,"set":{"f:gpu0.absent":"","q:gpu0.temp0":null}}
```

[The reference](reference/state-format.md) describes the fields. Owlet handles the lines as follows:

- **It starts at the first whole state** after it opens the port. tyto sends one at every opening. Anything before that may be
  left over from an earlier reader, so owlet skips it. A later whole state replaces everything.
- **It exits with code 10 if the format is not 1.** It ignores fields that it does not know, such as tyto's
  `unreadable`, but keeps keys that it does not know and writes them to the state file. The keys of `facts` go there too.
- **It reports a line that it cannot read** on stderr, then opens the port again to get a new whole state. The state file does not
  change until that arrives. A line is unreadable if it is not JSON, has no format, has a value that is neither a string nor
  `null`, or is longer than 16 MiB. There are two exceptions: owlet silently skips lines that are not JSON before the first whole
  state, and drops a line that is cut off because the port closed.
- **It ignores empty lines.**

**If the port is silent, owlet assumes that nothing has changed.** The format has no heartbeat, so owlet cannot tell a quiet
machine from a simulator that hangs. If the simulator exits, the virtual machine ends with it.

## The file

`/run/owlet/state.json` is one JSON object that maps each key to its value. Every value is a string, even a number:
`"q:gpu0.temp0":"40.7"`. A fault is present for as long as it lasts, usually with an empty string as its value, so check whether
the key exists.

Each change replaces the file as a whole, so a reader gets either the old state or the new one, never a mix. To follow it, watch
its directory rather than the file, because each change creates a new file.

If the simulator closes the port, the file stays as it was, and owlet keeps opening the port until it gets a whole state again.
tyto closes the port only when the virtual machine ends.

**The file will only ever contain tyto's keys**, so ignore those that you do not know. If its structure ever has to change, the
new format will get a new file name.

**To write your own view**, you need only this file, and none of owlet's code.

## Mokka's files

`owlet mokka` waits for the state file and reads it again at each change. From each state it writes two files to
`/run/owlet/mokka`:

- `overrides.yaml` says what is true of each GPU now: its temperature, power, throttling, failed links, failure and location.
- `config.yaml` says what each GPU is. It includes the block `mokka` of [the GPU file](reference/gpus-file.md) unchanged.

Both contain JSON, which is also valid YAML. Owlet does not rewrite a file whose content is the same. It writes `overrides.yaml`
first, so that a program which starts between the two sees no GPUs, rather than GPUs at 0 degrees with all their links up. If the
state has an invalid UUID, PCI address or fabric GUID, owlet exits and leaves both files as they were.

[The GPU guide](guides/gpus.md) says what programs then see.

## What remains when something ends

| What ends | What remains |
| --- | --- |
| The simulator's end of the port | The state file and Mokka's files, unchanged. Owlet opens the port again |
| `owlet follow` or `owlet mokka` | The same files. The units keep `/run/owlet` when they stop |
| The virtual machine | Nothing, because `/run` is in memory |
| The package `owlet`, when it is removed | `/etc/owlet`, but nothing in `/run/owlet` |
