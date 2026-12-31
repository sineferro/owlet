<!-- Generated from the code by make reference. Do not edit. -->

# Exit codes

A command's exit code says how its run ended. Codes 0 to 5 mean the same for every command: 0 success, 1 findings in what
the run examined, 2 a usage error, a wrong file or address among them, 3 what the command asks unreachable, 4 a refusal on a
safety rule, 5 an internal error. 130 is a command that a signal ended. Codes from 10 are each command's own. A command's
`--help` lists the same codes.

## `owlet completion`

| Code | Meaning |
| ---- | ------- |
| 0 | done |
| 2 | usage error: a bad flag or argument |
| 5 | internal error |

## `owlet completion bash`

| Code | Meaning |
| ---- | ------- |
| 0 | done |
| 2 | usage error: a bad flag or argument |
| 5 | internal error |

## `owlet completion fish`

| Code | Meaning |
| ---- | ------- |
| 0 | done |
| 2 | usage error: a bad flag or argument |
| 5 | internal error |

## `owlet completion zsh`

| Code | Meaning |
| ---- | ------- |
| 0 | done |
| 2 | usage error: a bad flag or argument |
| 5 | internal error |

## `owlet follow`

| Code | Meaning |
| ---- | ------- |
| 0 | stopped by a signal |
| 2 | usage error: a bad flag, or a port or file that is missing or cannot be used |
| 5 | internal error |
| 10 | the simulator uses a different state format |

## `owlet inventory`

| Code | Meaning |
| ---- | ------- |
| 0 | all four files are there |
| 2 | usage error: a bad flag, not root, or a directory that is a link or cannot be written |
| 4 | the directory has something in it (with --rotate, something else than an inventory), or another run is at work beside it |
| 5 | internal error |
| 10 | the directory is there, but a file is missing or may lack something |
| 11 | no tool gave anything, or a signal stopped the run: the directory was not written |

## `owlet mokka`

| Code | Meaning |
| ---- | ------- |
| 0 | stopped by a signal |
| 2 | usage error: a bad flag, or a file or directory that is missing or cannot be used |
| 5 | internal error |
| 10 | the state cannot be read, or a UUID, PCI address or fabric GUID in it is invalid or used twice |

## `owlet version`

| Code | Meaning |
| ---- | ------- |
| 0 | done |
| 2 | usage error: a bad flag or argument |
| 5 | internal error |

## `owlet wait`

| Code | Meaning |
| ---- | ------- |
| 0 | the port exists |
| 1 | there is no port |
| 2 | usage error: a bad flag, or a port path that cannot be checked |
| 5 | internal error |
