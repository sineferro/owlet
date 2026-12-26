# Builds the program, Mokka's library and what the tests need. The library is built on an old Ubuntu: a library that is linked
# against its glibc, 2.31, also runs with the newer ones of all supported distributions. The image includes the arm64 compiler, so
# nothing is emulated.
FROM ubuntu:20.04@sha256:8feb4d8ca5354def3d8fce243717141ce31e2c428701f6682bd2fafe15388214 AS base
# The versions are not pinned: the archive keeps only the newest of each, so a pinned one disappears with the next update.
RUN apt-get update && apt-get install -y --no-install-recommends \
  binutils ca-certificates gcc gcc-aarch64-linux-gnu git libc6-dev libc6-dev-arm64-cross make patch
ADD --checksum=sha256:7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840 \
  https://go.dev/dl/go1.27.4.linux-amd64.tar.gz /tmp/go.tar.gz
RUN tar -C /usr/local -xf /tmp/go.tar.gz && rm /tmp/go.tar.gz
ENV PATH=/usr/local/go/bin:/usr/bin:/bin CGO_ENABLED=1 GOFLAGS=-trimpath CGO_CFLAGS="-O2 -g -Wno-deprecated-declarations"
WORKDIR /owlet
COPY go.mod go.sum NOTICE ./
COPY internal internal
COPY scripts scripts
COPY third_party third_party

FROM base AS build-library
ARG ARCH TRIPLET
RUN GOARCH=$ARCH CC=$TRIPLET-gcc scripts/build-mokka.sh /out
# The newest version of glibc that the library asks for. The packages then depend on it.
RUN $TRIPLET-objdump -T /out/libnvidia-ml.so.1 | grep -o 'GLIBC_[0-9.]*' | cut -d_ -f2 | sort -uV | tail -n 1 > /out/glibc

FROM base AS build-owlet
ARG ARCH
# Copy the whole repository, because the version comes from git.
COPY . .
RUN CGO_ENABLED=0 GOARCH=$ARCH go build -o /out/owlet \
  -ldflags "-X github.com/sineferro/owlet/internal/program.stamped=$(scripts/version.sh)" . \
  && scripts/licenses.sh . > /out/owlet.licenses

FROM scratch AS built
COPY --from=build-library /out /
COPY --from=build-owlet /out /

FROM base AS build-reader
RUN go test -c -o /out/nvml-reader ./internal/mokka

FROM scratch AS reader
COPY --from=build-reader /out /

# The tests of the units run in this image.
FROM debian:13@sha256:db311a288aef4e4e0a3c2c1de9a948150774c7a16ac449fc117c899faff8902c AS systemd
RUN apt-get update && apt-get install -y --no-install-recommends kmod systemd udev
# It is not privileged, so it does not touch the devices and settings of your computer. It owns only its own control groups.
CMD ["sh", "-c", "mount -t cgroup2 none /sys/fs/cgroup && exec /usr/lib/systemd/systemd --unit=basic.target"]
