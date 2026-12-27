# Glossary

The terms that owlet's docs, options and error messages use, in alphabetical order. This page is written by hand.

**Adapter.** Not used here. In flightpath it is a network card in a host, and in cuckoo the part of a card that a driver talks to.

**BMC.** The management controller of a server, which tyto simulates.

**DCGM.** NVIDIA's program for monitoring GPUs. It uses NVML.

**Fault.** Something that is wrong with a part of the machine. The state has a key for it for as long as it lasts.

**File, the.** `/run/owlet/state.json`, which holds the current state. See [the data path](../data-path.md#the-file).

**GPU file.** `/etc/owlet/gpus.yaml`, which says which key holds which fact about each GPU. See [its keys](gpus-file.md).

**Guest.** The virtual machine that runs the server's own operating system. Owlet runs in it.

**Host.** Not used here. In tyto and parliament it is the computer in a machine, which runs the guest's operating system. In
flightpath it is a computer on a network. These docs call the computer that runs QEMU just that.

**Inventory.** What a server's operating system lists about its hardware, as [`owlet inventory`](../guides/inventory.md) saves it.

**Key.** The name of a value in tyto's model of a machine, such as `q:gpu0.temp0`. See
[what tyto sends of a GPU](../guides/gpus.md#what-tyto-sends-of-a-gpu).

**Level.** Not used here. In roost and tyto it is the version of a controller's firmware, and in flightpath and parliament the
distance of a switch from the edge of its network.

**Machine.** The simulated server. In cuckoo it is the virtual machine.

**Mokka.** NVIDIA's mock of NVML, from [this repository](https://github.com/NVIDIA/k8s-test-infra).

**NVML.** NVIDIA's library `libnvidia-ml.so.1`, which programs use to query GPUs.

**Part.** A piece of the machine's hardware, such as `gpu0`, under the name that tyto gives it.

**Port.** The virtio-serial port `/dev/virtio-ports/tyto.state`. See [the data path](../data-path.md#the-port).

**State.** Everything that the simulator says about the machine at one moment, by key.

**Unit.** A systemd service, such as `owlet.service`. In cuckoo it is one card, in roost one real machine, and in parliament a
position in a rack.

**View.** A program that reads the file and presents part of the machine, such as `owlet mokka`.

**Whole state.** A line that contains the complete state. tyto sends one each time the port is opened.

**Xid.** The number of an error that NVIDIA's driver reports for a GPU.
