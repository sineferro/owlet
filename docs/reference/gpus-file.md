<!-- Generated from the code by make reference. Do not edit. -->

# /etc/owlet/gpus.yaml

[The guide](../guides/gpus.md) explains how to use the file. A key that is not in this table is an error.

| Key | Value | What |
| --- | --- | --- |
| `apiVersion` | text | The version of the file's format: owlet/v0. Required. |
| `kind` | text | The kind of file: GPUs. Required. |
| `gpus` | list of text | The names of the GPUs in the state's keys, in the order in which NVML lists them. There can be 1 to 8. Required. |
| `keys` | object | Where the state has each fact about a GPU: {gpu} stands for its name. A key without {gpu} is a fact that all GPUs share. |
| `keys.uuid` | text | The key of the UUID. |
| `keys.serialNumber` | text | The key of the serial number. |
| `keys.partNumber` | text | The key of the part number. |
| `keys.pciAddress` | text | The key of the PCI address. |
| `keys.module` | text | The key of the GPU's module number. |
| `keys.fabricGUID` | text | The key of the GPU's GUID in the NVLink fabric. |
| `keys.slot` | text | The key of the tray's slot. |
| `keys.trayIndex` | text | The key of the tray's index. |
| `keys.chassisSerialNumber` | text | The key of the chassis' serial number. |
| `keys.temperature` | text | The key of the temperature in degrees C. |
| `keys.power` | text | The key of the power in W. |
| `keys.powerState` | text | The key of the power state: on, off, powering-on or powering-off. A GPU that is not on shows as lost. |
| `keys.health` | text | The key of the health: ok, warning or critical. |
| `faults` | object | For each key of a fault, what a GPU shows while the state has that key: `lost` or `memory-error`. |
| `links` | list | The NVLinks of each GPU, in the order of their numbers, starting at 0. There can be 18, or 36 with a driver from 615 on. |
| `links[].widthKey` | text | The key of the number of lanes that the link has now. At 0 the link is down. Required. |
| `links[].remoteDeviceType` | text | The kind of device at the other end, in Mokka's words, such as switch. |
| `links[].remotePCIAddress` | text | The PCI address of that device. |
| `mokka` | any value | Everything else about the GPUs, in the format of Mokka's config.yaml. Its version and system.driver_version are required. Facts that come from the state must not be here. |
