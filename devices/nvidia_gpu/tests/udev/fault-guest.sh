#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
#
# The guest half of the fault-injection case in test.sh. Run as root in the
# directory test.sh unpacks, with the stub driver loaded.
#
#   fault-guest.sh start GPU
#       Finds each GPU's PCI device from the stub's gpu_index attribute,
#       requires every GPU to be ok and starts recording kernel PCI uevents.
#       Prints the number of change uevents recorded for GPU so far.
#   fault-guest.sh expect PHASE HEALTH SEEN
#       Waits until more than SEEN change uevents have been recorded for the
#       GPU given to start and its health reads HEALTH. Then requires the
#       other GPUs to be ok and to have no change uevent at all. Prints the
#       number of change uevents now recorded for the GPU, the next SEEN.
#   fault-guest.sh stop
#       Stops recording.
#
# selftest.sh runs this against a stand-in sysfs tree and udevadm by setting
# FAULT_GUEST_SYSFS, FAULT_GUEST_PATIENCE and FAULT_GUEST_SETTLE.
set -euo pipefail
work=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=devices/nvidia_gpu/tests/udev/uevents.sh
source "$work/uevents.sh"
events=$work/uevents
gpus=4
sysfs=${FAULT_GUEST_SYSFS:-/sys}
# How long to wait for a uevent and a health value, in half seconds.
patience=${FAULT_GUEST_PATIENCE:-60}
# How long to let a uevent for another GPU arrive before requiring that there
# is none, in seconds. The stub driver polls every half second.
settle=${FAULT_GUEST_SETTLE:-1}

# The PCI device path of the GPU with the given index, as uevents name it.
devpath() { cat "$work/devpath-$1"; }
health() { cat "$sysfs$(devpath "$1")/health"; }

stop() {
    if [[ -f $work/monitor.pid ]]; then
        kill "$(cat "$work/monitor.pid")" 2>/dev/null || true
        rm -f "$work/monitor.pid"
    fi
}

start() {
    local gpu=$1 index path
    stop
    rm -f "$work"/devpath-*
    for path in "$sysfs"/bus/pci/drivers/nvidia/*:*; do
        index=$(cat "$path/gpu_index")
        path=$(realpath "$path")
        printf '%s\n' "${path#"$(realpath "$sysfs")"}" >"$work/devpath-$index"
    done
    for ((index = 0; index < gpus; index++)); do
        if [[ ! -s $work/devpath-$index ]]; then
            printf 'start: no PCI device bound to the stub driver has gpu_index %s\n' "$index" >&2
            return 1
        fi
        if [[ $(health "$index") != ok ]]; then
            printf 'start: GPU %s health is %s before any fault, expected ok\n' "$index" "$(health "$index")" >&2
            return 1
        fi
    done
    : >"$events"
    setsid stdbuf -oL udevadm monitor --kernel --subsystem-match=pci >"$events" 2>&1 </dev/null &
    echo $! >"$work/monitor.pid"
    # The monitor prints its banner once it is listening.
    for ((i = 0; i < patience; i++)); do
        if grep -q '^KERNEL - ' "$events"; then
            printf 'GPU %s is %s\n' "$gpu" "$(devpath "$gpu")" >&2
            printf '%s\n' "$gpu" >"$work/gpu"
            count_changes "$events" "$(devpath "$gpu")"
            return 0
        fi
        sleep 0.5
    done
    printf 'start: udevadm monitor did not start listening\n' >&2
    cat "$events" >&2
    return 1
}

expect() {
    local phase=$1 want=$2 seen=$3 gpu index count got others
    gpu=$(cat "$work/gpu")
    for ((i = 0; i < patience; i++)); do
        count=$(count_changes "$events" "$(devpath "$gpu")")
        got=$(health "$gpu")
        if ((count > seen)) && [[ $got == "$want" ]]; then
            break
        fi
        sleep 0.5
    done
    if ((count <= seen)); then
        printf '%s: no new change uevent for GPU %s (%s): %s recorded, %s of them before this phase; its health is %s\n' \
            "$phase" "$gpu" "$(devpath "$gpu")" "$count" "$seen" "$got" >&2
        cat "$events" >&2
        return 1
    fi
    if [[ $got != "$want" ]]; then
        printf '%s: GPU %s health is %s, expected %s (a new change uevent did arrive)\n' "$phase" "$gpu" "$got" "$want" >&2
        return 1
    fi
    sleep "$settle"
    for ((index = 0; index < gpus; index++)); do
        if ((index == gpu)); then
            continue
        fi
        if [[ $(health "$index") != ok ]]; then
            printf '%s: GPU %s health is %s, expected ok: only GPU %s has a fault\n' "$phase" "$index" "$(health "$index")" "$gpu" >&2
            return 1
        fi
        others=$(count_changes "$events" "$(devpath "$index")")
        if ((others != 0)); then
            printf '%s: %s change uevents for GPU %s (%s), expected none: only GPU %s has a fault\n' \
                "$phase" "$others" "$index" "$(devpath "$index")" "$gpu" >&2
            cat "$events" >&2
            return 1
        fi
    done
    # Count again: a uevent that arrived during the settle belongs to this phase, not to the next one.
    count=$(count_changes "$events" "$(devpath "$gpu")")
    printf '%s\n' "$count"
}

case ${1-} in
start) start "${2:?usage: fault-guest.sh start GPU}" ;;
expect) expect "${2:?usage: fault-guest.sh expect PHASE HEALTH SEEN}" "${3:?}" "${4:?}" ;;
stop) stop ;;
*)
    echo "usage: fault-guest.sh start GPU | expect PHASE HEALTH SEEN | stop" >&2
    exit 2
    ;;
esac
