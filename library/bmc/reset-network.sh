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
# loses its addresses, comes back up and gets a new DHCP client, so its next DHCP
# message is a new request and never a renewal. Interfaces with static addresses
# are left alone. Each reset is appended to events.log.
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

# Interfaces that hold a DHCPv4 lease, and one interface's global addresses.
leased() { ip -4 -o address show scope global dynamic | awk '{print $2}' | sort -u; }
addresses() { ip -4 -o address show dev "$1" scope global | awk '{print $4}' | tr '\n' ',' | sed 's/,$//'; }

restart() {
  reset=$1
  seen=$(now)
  interfaces=$(leased)
  if [ -z "$interfaces" ]; then
    echo "factory reset $reset: no interface holds a DHCP lease; network left as is"
    printf '%s\n' "generation=$reset seen=$seen action=none reason=no-dhcp-lease" >>"$record/events.log"
    return 0
  fi
  sleep "$grace"
  for interface in $interfaces; do
    before=$(addresses "$interface")
    if ! ip link set dev "$interface" down; then
      echo "factory reset $reset: could not take $interface down; left as is" >&2
      printf '%s\n' "generation=$reset seen=$seen interface=$interface action=failed before=${before:-none}" \
        >>"$record/events.log"
      continue
    fi
    down=$(now)
    ip -4 address flush dev "$interface" scope global || true
    sleep "$outage"
    ip link set dev "$interface" up || echo "factory reset $reset: could not bring $interface up" >&2
    # A new DHCP client, with no lease to renew or to ask for again.
    networkctl reconfigure "$interface" ||
      echo "factory reset $reset: could not restart DHCP on $interface" >&2
    up=$(now)
    after=$(addresses "$interface")
    echo "factory reset $reset: $interface down $down, up $up, DHCP restarted without a lease"
    printf '%s\n' "generation=$reset seen=$seen interface=$interface action=dhcp-restart before=${before:-none} down=$down up=$up after-restart=${after:-none}" \
      >>"$record/events.log"
  done
}

read_count=0
while :; do
  current=$(generation)
  if [ -n "$current" ]; then
    if [ ! -s "$record/generation" ]; then
      # Resets from before this service first ran are not replayed.
      printf '%s\n' "$current" >"$record/generation"
      echo "watching the saved factory reset count from $current"
    else
      known=$(cat "$record/generation")
      case "$known" in *[!0-9]*|'') known=$current ;; esac
      if [ "$current" -gt "$known" ]; then
        restart "$current"
      fi
      # A lower count means the BMC's state was replaced; follow it.
      [ "$current" -eq "$known" ] || printf '%s\n' "$current" >"$record/generation"
    fi
  fi
  read_count=$((read_count + 1))
  [ "$passes" -eq 0 ] || [ "$read_count" -lt "$passes" ] || break
  sleep 2
done
