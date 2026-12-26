<!-- Generated from the code by make reference. Do not edit. -->

# A line of the machine's state

What the port carries, as [the guide](../data-path.md#the-port) says. The format is 1.

| Key | Value | What |
| --- | --- | --- |
| `format` | number | The number of the format, in every line. Owlet refuses any number but this one. |
| `all` | object | The whole state: a text for each key. It replaces everything sent before. |
| `set` | object | The keys that changed since the line before, in a line without `all`. A key that is gone has null. |
