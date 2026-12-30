# Bounds

Owlet reads input from a simulator that may malfunction, from files that the administrator of the machine wrote, and from the
tools of an inventory. This page lists the limits on that input, and how long owlet waits. Where a limit is a constant, the table
names it as `package.name`, from the package of that name under `internal/`. [Security](security.md#threat-model) describes the
threat model.

## What the simulator sends

| What | Limit | Constant | Beyond it |
| --- | --- | --- | --- |
| A line | 16 MiB. This is owlet's own limit: the format has none | `state.maxLine` | Owlet opens the port again and gets a new whole state |
| All keys and values together | 16 MiB too, because a single line has to hold a whole state | `state.maxLine` | The same |
| The format number | 1 | `state.format` | The program exits with code 10 |

## Time

| What | Limit | Constant | Beyond it |
| --- | --- | --- | --- |
| How long `owlet wait` waits for the port | 5 s, or not at all without a virtio-serial controller | `command.portWait` | It exits with code 1, and systemd skips `owlet.service` |
| The time between two checks for the port, and before opening it again | 100 ms | `command.portTick` | |
| The time before the same port error is logged again | 1 minute | `command.portQuiet` | Repeats before that are not logged |
| A clean-up after a signal | 1 s. After that, another signal ends the program at once | | |
| Runs of `owlet inventory` in one parent directory at a time, by libhootl's lock | 1 | | Another exits at once with code 4 |

`owlet follow` does not wait for a missing port: it exits with code 2. There is no limit on how long a port may stay silent,
because that means that [nothing has changed](data-path.md#the-port).

[The units](guides/install.md#the-units) have limits of their own: a start may take 30 seconds, and a failed unit is restarted
after 10 seconds, without end.

## The tools of an inventory

| What | Limit | Constant | Beyond it |
| --- | --- | --- | --- |
| The output of `dmidecode`, `lspci` or `lshw` | 16 MiB, the most that roost reads | `inventory.maxOutput` | Owlet ends the tool and saves nothing of it |
| The list of `/sys/devices` | 256 MiB, also from roost | `inventory.maxDevices` | The same |
| How long a tool may take | 5 minutes | `command.toolTime` | The same |

A tool that waits for a broken device may not end when it is told to. Owlet does not wait for it. What `dmidecode` or `lshw`
writes on stderr has no limit but the time, because owlet keeps nothing of it.

## What NVML can show

| What | Limit | Constant | Beyond it |
| --- | --- | --- | --- |
| The GPU file | 1 MiB | `mokka.maxBytes` | Owlet refuses it |
| GPUs of a machine | 1 to 8. Mokka's library silently ignores any more | `mokka.maxGPUs` | Owlet refuses the GPU file |
| NVLinks of a GPU | 18 | `mokka.maxLinks` | Owlet refuses the GPU file |
| The same, if the file names driver 615 or newer | 36 | `mokka.maxLinksWide` | The same |
| A serial number | 29 characters | `mokka.serialRoom` | It is shown as unknown, with a line on stderr |
| A part number | 79 characters | `mokka.partNumberRoom` | The same |
| A chassis serial | 15 characters | `mokka.chassisSerialRoom` | The same |
| Slot, tray index, module | 0 to 255 | | The same |
| A temperature, the lanes of a link | 0 to 2147483647 | | The same |
| A power | The same, in mW | | The same |

The constants for text are one more than the limit, because a string in C ends with a null byte.

## Files

Owlet reads the whole state file, however large it is. In their usual places, only root can write to this file and to the GPU
file.
