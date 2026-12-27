#!/bin/sh
# On removal, a deb passes a word and an rpm passes 0. An upgrade keeps the directory, which is how postinstall
# recognizes one.
case "$1" in remove | 0) rm -rf /run/owlet /var/lib/owlet ;; esac
[ ! -d /run/systemd/system ] || systemctl daemon-reload
