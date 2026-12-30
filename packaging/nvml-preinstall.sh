#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# Refuses to install beside a driver, whether or not that came from a package. The rpm also conflicts with driver packages.
case "$1" in install | 1) ;; *) exit 0 ;; esac
for f in /proc/driver/nvidia/version /usr/lib/*-linux-gnu/libnvidia-ml.so.1 /usr/lib64/libnvidia-ml.so.1; do
  if [ -e "$f" ]; then
    echo "owlet-nvml: this machine has NVIDIA's driver, or a library in its place: $f" >&2
    exit 1
  fi
done
