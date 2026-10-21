#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail
example_dir=$(cd -- "$(dirname -- "$0")/../.." && pwd)
fixture=$(mktemp -d)
trap 'rm -rf -- "$fixture"' EXIT
mkdir "$fixture/apparmor"
printf '%s\n' 'include if exists <local/bgpd>' > "$fixture/apparmor/bgpd"
printf '%s\n' '#include <local/usr.sbin.rsyslogd>' > "$fixture/apparmor/usr.sbin.rsyslogd"
sh "$example_dir/build/configure-hbn-apparmor.sh" "$fixture/apparmor"
sh "$example_dir/build/configure-hbn-apparmor.sh" "$fixture/apparmor"
[[ $(grep -Fc 'signal (receive) peer=unconfined,' "$fixture/apparmor/local/bgpd") == 1 ]]
[[ $(grep -Fc 'signal (receive) peer=runc,' "$fixture/apparmor/local/bgpd") == 1 ]]
[[ $(grep -Fc '/{usr/,}sbin/rotate_now rix,' "$fixture/apparmor/local/usr.sbin.rsyslogd") == 1 ]]
[[ $(grep -Fc 'signal (receive) peer=runc,' "$fixture/apparmor/local/usr.sbin.rsyslogd") == 1 ]]
[[ $(grep -Fc '/var/lib/logrotate/** rwk,' "$fixture/apparmor/local/usr.sbin.rsyslogd") == 1 ]]
printf '%s\n' 'unexpected profile' > "$fixture/apparmor/staticd"
if sh "$example_dir/build/configure-hbn-apparmor.sh" "$fixture/apparmor" >/dev/null 2>&1; then
  echo 'missing local AppArmor include was accepted' >&2
  exit 1
fi

