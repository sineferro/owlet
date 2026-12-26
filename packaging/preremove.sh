#!/bin/sh
# A deb passes a word, and an rpm the number of versions that remain. An upgrade stops nothing.
case "$1" in remove | 0) ;; *) exit 0 ;; esac
[ -d /run/systemd/system ] || exit 0
systemctl stop owlet-mokka.service owlet.service
