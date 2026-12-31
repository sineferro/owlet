# Security

## Reporting

Report a vulnerability privately, through GitHub's private vulnerability reporting: "Report a vulnerability" on the
repository's Security tab. Please do not open a public issue for one.

## Supported versions

Only the latest release is supported. A fix goes into the next release.

## Scope

owlet runs as root in a virtual machine that is used for testing, and trusts the simulator that runs the machine. A real server
does not have the port through which the state arrives, so the package's units do nothing there, unless you turn on the timer of
`owlet inventory`. [The security
page](docs/security.md) says what is protected, and how.

These are vulnerabilities:

- Another user of the machine can gain privileges, or change what programs see, through owlet, its units or its packages.
- A malfunctioning simulator can hang owlet or exhaust its memory.
- The units change anything on a machine without the port, other than creating the empty directory `/run/owlet`, and
  `/var/lib/owlet` if you use the inventory's unit.
- Another user can read an inventory, or a message of owlet holds a part of one.

This is not one:

- The simulator reports something untrue about the machine. That is what it is for.

The library in `owlet-nvml` is [Mokka](https://github.com/NVIDIA/k8s-test-infra) with [patches](third-party/mokka). Report a
vulnerability that also exists without them to that project.
