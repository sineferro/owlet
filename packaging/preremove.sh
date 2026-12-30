#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# A deb passes a word, and an rpm the number of versions that remain. An upgrade stops nothing.
case "$1" in remove | 0) ;; *) exit 0 ;; esac
# Otherwise the link that the user's enable made would stay.
[ ! -L /etc/systemd/system/timers.target.wants/owlet-inventory.timer ] || systemctl --no-reload disable owlet-inventory.timer
[ -d /run/systemd/system ] || exit 0
systemctl stop owlet-inventory.timer owlet-inventory.service owlet-mokka.service owlet.service
