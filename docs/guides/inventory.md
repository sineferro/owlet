# Save an inventory of a server

`owlet inventory` saves what a server's operating system lists about its hardware, for [roost](https://github.com/sineferro/roost)
to sanitize. It has nothing to do with the rest of owlet: it works on any Linux server, and needs no simulator, no port and no
Mokka. It runs only when you call it, or when you turn on [its timer](#every-week).

**The result is raw.** It holds serial numbers, MAC addresses and host names. Only root can read it. It stays on the server:
owlet sends nothing anywhere.

## Take one

Install the package `owlet`, which recommends the tools: `dmidecode`, `lshw`, and `pciutils` for `lspci`. Or copy the program
alone, because it is one static file. Then run it as root:

```
$ sudo owlet inventory --out web1
web1 holds serial numbers. Before you share it: roost capture sanitize --in web1 --out NEW-DIR
```

| File | The output of |
| --- | --- |
| `dmidecode` | `dmidecode` |
| `lspci-vvv` | `lspci -D -nn -vvv` |
| `lshw.json` | `lshw -json` |
| `sys-devices` | `find /sys/devices` |

These are the names that roost looks for. Its guide says [what it replaces, and what to read
yourself](https://github.com/sineferro/roost/blob/main/docs/guides/capture.md) before you share the result.

**It must run as root.** For another user, `lspci` and `lshw` leave out serial numbers and registers, and still report success.
The result would look whole, so owlet refuses.

**A directory with something in it is left as it is**, and owlet exits with code 4. With `--rotate`, owlet replaces an earlier
inventory, and keeps that one as `web1.previous`. It still refuses a directory that holds anything else.

## When something is missing

A tool that is not installed, fails, prints [too much](../bounds.md#the-tools-of-an-inventory) or does not end in time does not
stop the others. Owlet then exits with code 10, and names it on stderr and in the file `missing.txt`:

```
owlet: no dmidecode: dmidecode is not in /usr/sbin, /usr/bin, /sbin, /bin
web1 holds serial numbers. Before you share it: roost capture sanitize --in web1 --out NEW-DIR
owlet inventory: incomplete: 1 of 4 listings are missing or may lack something
```

- **There is no file for a tool that failed**, because a part of its output could pass for all of it. Owlet does not repeat what
  the tool said, because that may hold a serial number. Run the tool yourself to see it.
- **`sys-devices` is the exception.** `find` reports a failure if a device disappears while it looks, so owlet keeps the list, and
  says that it may lack something.
- `roost capture sanitize` ignores `missing.txt`.

If no tool gives anything, owlet exits with code 11 and there is no directory. The directory appears only when all tools have
ended. A run that is killed leaves `.web1.unfinished-NUMBER` beside it, which is raw data too. The next run for the same directory
removes it.

## Every week

The package has a timer, which is off. To turn it on:

```
systemctl enable --now owlet-inventory.timer
```

It starts `owlet-inventory.service` once a week. For an inventory at once, run `systemctl start owlet-inventory`. The newest is in
`/var/lib/owlet/inventory/latest`, and the one before in `/var/lib/owlet/inventory/latest.previous`. There are never more.

- A missing tool does not make the unit fail. `journalctl -u owlet-inventory` names it.
- The unit has [fewer privileges than root](../security.md#the-inventory). In `lshw.json` you therefore see some file systems
  mounted in more places, or read-only.
- An upgrade of the package leaves the timer as you set it. **Removing the package turns it off and deletes
  `/var/lib/owlet`**, with both inventories.
