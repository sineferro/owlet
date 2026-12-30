#!/bin/sh
# SPDX-License-Identifier: Apache-2.0
#
# For both the deb and the rpm. While an image is being built, systemd is not running, and the units start at its first boot.
[ -d /run/systemd/system ] || exit 0
systemctl daemon-reload
set -- start
# After an upgrade, restart only what is running, because the administrator stopped the rest. Without this mode, restarting owlet
# would also start owlet-mokka.
[ ! -d /run/owlet ] || set -- --job-mode=ignore-requirements try-restart
systemctl "$@" owlet.service owlet-mokka.service ||
  echo "owlet: a unit did not start, see: systemctl status owlet owlet-mokka" >&2
exit 0
