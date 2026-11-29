#!/bin/sh
# Copyright (C) 2026 JDB-NET Limited
# SPDX-License-Identifier: GPL-3.0-or-later

set -eu

config="/etc/reframe/config.yaml"
prev=""
for arg in "$@"; do
  if [ "$prev" = "--config" ]; then
    config="$arg"
  fi
  prev="$arg"
done

uid="${PUID:-}"
gid="${PGID:-}"
if [ -z "$uid" ] && [ -f "$config" ]; then
  uid=$(sed -n 's/^puid:[[:space:]]*//p' "$config" | head -n 1 | tr -d '"')
fi
if [ -z "$gid" ] && [ -f "$config" ]; then
  gid=$(sed -n 's/^pgid:[[:space:]]*//p' "$config" | head -n 1 | tr -d '"')
fi
uid=${uid:-1000}
gid=${gid:-1000}

if getent group "$gid" >/dev/null 2>&1; then
  group_name=$(getent group "$gid" | cut -d: -f1)
else
  groupadd -g "$gid" reframe
  group_name=reframe
fi

if getent passwd "$uid" >/dev/null 2>&1; then
  user_name=$(getent passwd "$uid" | cut -d: -f1)
else
  useradd -u "$uid" -g "$group_name" -M -s /usr/sbin/nologin reframe
  user_name=reframe
fi

mkdir -p /data
chown -R "$user_name:$group_name" /data
exec gosu "$user_name" /usr/bin/reframe "$@"
