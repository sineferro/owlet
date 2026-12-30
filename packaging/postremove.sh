#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# On removal, a deb passes a word and an rpm passes 0. An upgrade keeps /run/owlet, which is how postinstall recognizes one.
# Nobody can take an old inventory again, so only the purge of a deb deletes them. An rpm has no such step.
case "$1" in
  remove | 0) rm -rf /run/owlet ;;
  purge)
    rm -rf /var/lib/owlet/inventory
    rmdir /var/lib/owlet 2> /dev/null # fails if the administrator has something there
    ;;
esac
[ ! -d /run/systemd/system ] || systemctl daemon-reload
