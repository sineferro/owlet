module github.com/sineferro/owlet

go 1.27.0

toolchain go1.27.5

require (
	github.com/NVIDIA/go-nvml v0.13.5-1
	github.com/NVIDIA/k8s-test-infra v0.10.1-0.20261220111001-b48f03a8ca18
	github.com/fsnotify/fsnotify v1.10.1
	github.com/sineferro/libhootl v0.2.0
	github.com/spf13/cobra v1.10.2
	go.yaml.in/yaml/v3 v3.0.6
	sigs.k8s.io/yaml v1.6.0
)

require (
	github.com/google/uuid v1.6.0 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/spf13/pflag v1.1.0 // indirect
	github.com/yuin/goldmark v1.8.8 // indirect
	go.yaml.in/yaml/v2 v2.4.5 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

tool github.com/sineferro/libhootl/cmd/release
