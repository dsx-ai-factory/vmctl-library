#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
#
# Restart the BMC's DHCP-addressed interfaces after a BMC factory reset.
#
# A BMC restarts when it is reset to factory defaults: its interfaces go away and
# its DHCP clients start again without a lease. bmc-mock's libvirt backend
# restores only the BMC's own state, so this guest would keep its leases and send
# nothing until an ordinary renewal. With BMC_FACTORY_RESET_NETWORK=true this
# service watches the factory reset count that bmc-mock saves with its accounts.
# When the count rises, every interface that holds a DHCPv4 lease is taken down,
# loses its leased addresses, comes back up and gets a new DHCP client, so its
# next DHCP message is a new request and never a renewal. Static addresses, and
# interfaces without a lease, are left alone. Each reset is appended to
# events.log. An interface that is down for a reset is listed in the pending
# file until it is back up; a stop during that time, and the next start, bring
# it up again.
#
# usage: vm-bmc-reset-network [PASSES]   (PASSES bounds the reads; for checks)
set -eu

. /etc/vm/bmc-defaults
. /etc/vm/environment

case ${BMC_FACTORY_RESET_NETWORK:-false} in
  true) ;;
  false) exit 0 ;;
  *) echo "invalid BMC_FACTORY_RESET_NETWORK" >&2; exit 2 ;;
esac
# Seconds the interfaces stay up after a reset is seen, so its own HTTP exchange
# can finish, and seconds they stay down, standing in for the BMC's restart.
grace=${BMC_FACTORY_RESET_NETWORK_GRACE:-3}
outage=${BMC_FACTORY_RESET_NETWORK_OUTAGE:-5}
passes=${1:-0}
for numeric in "$grace" "$outage" "$passes"; do
  case "$numeric" in *[!0-9]*|'') echo "invalid numeric BMC reset network configuration" >&2; exit 2 ;; esac
done

state=/var/lib/vm-bmc-mock/accounts.json
record=/var/lib/vm-bmc-reset-network
install -d -m 0700 "$record"

now() { date -u +%Y-%m-%dT%H:%M:%SZ; }

# The saved factory reset count: empty while there is no readable state, 0 for a
# state saved before any reset. Nothing else is read from the file, which also
# holds the BMC's accounts.
generation() {
  [ -r "$state" ] || return 0
  count=$(tr -d '\n' <"$state" |
    sed -n 's/.*"factory_reset_generation"[[:space:]]*:[[:space:]]*\([0-9][0-9]*\).*/\1/p')
  printf '%s\n' "${count:-0}"
}

# Interfaces that hold a DHCPv4 lease, and one interface's leased addresses.
leased() { ip -4 -o address show scope global dynamic | awk '{print $2}' | sort -u; }
leases() { ip -4 -o address show dev "$1" scope global dynamic | awk '{print $4}' | tr '\n' ',' | sed 's/,$//'; }

event() { printf '%s\n' "$*" >>"$record/events.log"; }

# Bring an interface up with a new DHCP client, with no lease to renew or to ask
# for again. Prints what failed, if anything.
bring_up() {
  failed=
  ip link set dev "$1" up >&2 || failed=link-up
  networkctl reconfigure "$1" >&2 || failed=${failed:+$failed,}dhcp-client
  printf '%s' "$failed"
}

# Finish the restart of every interface a stopped run left down.
restore() {
  [ -s "$record/pending" ] || return 0
  while read -r interface; do
    [ -n "$interface" ] || continue
    failed=$(bring_up "$interface")
    echo "$interface was left down by an interrupted restart; brought up${failed:+, but failed: $failed}"
    event "seen=$(now) interface=$interface action=${failed:+failed-}restore${failed:+ reason=$failed}"
  done <"$record/pending"
  rm -f "$record/pending"
}

restart() {
  reset=$1
  seen=$(now)
  interfaces=$(leased)
  if [ -z "$interfaces" ]; then
    echo "factory reset $reset: no interface holds a DHCP lease; network left as is"
    event "generation=$reset seen=$seen action=none reason=no-dhcp-lease"
    return 0
  fi
  sleep "$grace"
  for interface in $interfaces; do
    before=$(leases "$interface")
    printf '%s\n' "$interface" >"$record/pending"
    if ! ip link set dev "$interface" down; then
      rm -f "$record/pending"
      echo "factory reset $reset: could not take $interface down; left as is" >&2
      event "generation=$reset seen=$seen interface=$interface action=failed reason=link-down before=${before:-none}"
      continue
    fi
    down=$(now)
    # Only the leased addresses: a static address on the same interface stays.
    ip -4 address flush dev "$interface" scope global dynamic || true
    sleep "$outage"
    failed=$(bring_up "$interface")
    rm -f "$record/pending"
    up=$(now)
    after=$(leases "$interface")
    if [ -n "$failed" ]; then
      echo "factory reset $reset: $interface went down $down and was not restarted cleanly: $failed" >&2
      event "generation=$reset seen=$seen interface=$interface action=failed reason=$failed before=${before:-none} down=$down"
      continue
    fi
    echo "factory reset $reset: $interface down $down, up $up, DHCP restarted without a lease"
    event "generation=$reset seen=$seen interface=$interface action=dhcp-restart before=${before:-none} down=$down up=$up after-restart=${after:-none}"
  done
}

trap 'restore; exit 0' TERM INT
restore
read_count=0
while :; do
  current=$(generation)
  if [ ! -s "$record/generation" ]; then
    # Resets from before this service first ran are not replayed. A BMC with no
    # saved state yet has never been reset, so its count starts at 0: a reset
    # that arrives before the next read is then still seen.
    printf '%s\n' "${current:-0}" >"$record/generation"
    echo "watching the saved factory reset count from ${current:-0}"
  elif [ -n "$current" ]; then
    known=$(cat "$record/generation")
    case "$known" in *[!0-9]*|'') known=$current ;; esac
    if [ "$current" -ne "$known" ]; then
      # Recorded before the restart: an interrupted one is finished by restore,
      # not repeated. A lower count means the BMC's state was replaced.
      printf '%s\n' "$current" >"$record/generation"
      [ "$current" -lt "$known" ] || restart "$current"
    fi
  fi
  read_count=$((read_count + 1))
  [ "$passes" -eq 0 ] || [ "$read_count" -lt "$passes" ] || break
  sleep 2
done
