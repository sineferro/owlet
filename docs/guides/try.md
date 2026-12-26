# Try it without a virtual machine

You need Linux, Go 1.27, `make`, `patch` and a C compiler. You do not need a GPU, a virtual machine or any vendor's program. The
first build downloads Go modules, Mokka's source among them.

## Write a state yourself

`owlet mokka` reads the server's state from a file, and any file will do. In a clone of this repository, with `bash`:

```sh
mkdir -p run/mokka
make build mokka                          # ./owlet, and Mokka's library in local/mokka
go test -c -o run/nvml ./internal/mokka   # with the variables below, a program that asks NVML what it sees
nvml() {
  OWLET_TEST_NVML_READER=1 OWLET_MOKKA_LIBRARY=$PWD/local/mokka/libnvidia-ml.so.1 \
    MOCK_NVML_CONFIG=$PWD/run/mokka/config.yaml run/nvml < /dev/null
}

echo '{"q:gpu0.serial":"A-1","q:gpu0.temp0":"36.4","gpu0-nvlink0.link-width":"4"}' > run/state.json
./owlet mokka --gpus internal/mokka/testdata/gpus.yaml --state run/state.json --dir run/mokka & mokka=$!
sleep 1; nvml                             # GPU 0 is at 36 degrees, and its first link is up
```

`nvml` prints everything it sees as one line of JSON. This is the first GPU of it, laid out and shortened:

```
"Serial": "A-1",
"Temperature": "36",
"Power": "[ERROR_NOT_SUPPORTED]",
"Throttle": "0x0",
"Links": "1 0 ",
"MemoryError": false
```

`Links` has a 1 for each link that is up and a 0 for each that is down. `Throttle` is `0x0` while nothing slows the GPU down.
`[ERROR_NOT_SUPPORTED]` stands for a value that the state does not have.

You can ignore the compiler's warnings about deprecated functions: they come from NVIDIA's own header. `owlet mokka` prints on
stderr what the GPU file names but this short state does not have, and which values Mokka makes up. [The
example file](gpus.md#your-gpu-file) has two GPUs, and this state says nothing about the second, so its values are "not supported"
and its links are down.

Now change the state. Replace the file with a rename, because that is what owlet watches for:

```sh
echo '{"q:gpu0.serial":"A-1","q:gpu0.temp0":"91","gpu0.health":"critical"}' > run/new.json
mv run/new.json run/state.json
sleep 1; nvml                             # 91 degrees, throttling, no link, and a memory error
```

## Play the port yourself

In a guest, `owlet follow` keeps that file up to date from [the port](../data-path.md#the-port). Here a named pipe replaces the
port, and your shell plays the simulator. The shell keeps the pipe open, as the simulator keeps the port open:

```sh
mkfifo run/port && exec 3<> run/port
./owlet follow --port run/port --state run/state.json & follow=$!
echo '{"format":1,"all":{"q:gpu0.serial":"A-1","q:gpu0.temp0":"36.4"}}' >&3
sleep 1; cat run/state.json; nvml         # the whole state
echo '{"format":1,"set":{"q:gpu0.temp0":"71.2"}}' >&3
sleep 1; cat run/state.json; nvml         # the same GPU, now at 71 degrees
kill $follow $mokka; exec 3>&-; rm -r run
```

`./owlet` and `local/` are left over. Git ignores both.

Next: [install owlet in a guest](install.md).
