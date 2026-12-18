#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
#
# Checks the fault-injection case of test.sh without a guest:
#
#   1. count_changes against a sample of `udevadm monitor --kernel` output.
#   2. fault-guest.sh against a stand-in sysfs tree and a stand-in udevadm.
#
# The sample and the stand-ins are written by hand from udevadm's output
# format and the stub driver's sysfs attributes; nothing here is captured
# from a guest, and this does not replace running test.sh. Part 1 needs only
# bash and awk; part 2 also needs setsid, stdbuf and realpath, and is skipped
# without them.
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=devices/nvidia_gpu/tests/udev/uevents.sh
source "$fixture/uevents.sh"

sample=$(mktemp)
trap 'rm -f -- "$sample"' EXIT
gpu0=/devices/pci0000:00/0000:00:04.0
gpu1=/devices/pci0000:00/0000:00:05.0
gpu2=/devices/pci0000:00/0000:00:06.0

expect() {
    local got
    got=$(count_changes "$sample" "$2")
    if [[ $got != "$3" ]]; then
        printf '%s: count_changes = %s, expected %s\n' "$1" "$got" "$3" >&2
        exit 1
    fi
}

# An empty file, and the banner alone, hold no events.
expect "empty file" "$gpu1" 0
cat >"$sample" <<'SAMPLE'
monitor will print the received events for:
KERNEL - the kernel uevent

SAMPLE
expect "banner only" "$gpu1" 0

# Events that must not count for GPU 1: other actions on it, a change for
# another GPU, a change for a device below it, a change in another subsystem
# at the same path, and udev's own copy of a change.
cat >>"$sample" <<'SAMPLE'
KERNEL[101.100000] add      /devices/pci0000:00/0000:00:05.0 (pci)
KERNEL[101.200000] bind     /devices/pci0000:00/0000:00:05.0 (pci)
KERNEL[102.300000] change   /devices/pci0000:00/0000:00:04.0 (pci)
KERNEL[102.400000] change   /devices/pci0000:00/0000:00:05.0/0000:01:00.0 (pci)
KERNEL[102.500000] change   /devices/pci0000:00/0000:00:05.0 (net)
UDEV  [102.600000] change   /devices/pci0000:00/0000:00:05.0 (pci)
KERNEL[102.700000] change   /devices/pci0000:00/0000:00:15.0 (pci)
SAMPLE
expect "unrelated events" "$gpu1" 0
expect "the other GPU's own change" "$gpu0" 1
expect "a GPU without events" "$gpu2" 0

# The fault: one change for GPU 1.
cat >>"$sample" <<'SAMPLE'
KERNEL[110.000000] change   /devices/pci0000:00/0000:00:05.0 (pci)
SAMPLE
expect "after the fault" "$gpu1" 1
# An unrelated event between the phases must not look like the recovery.
cat >>"$sample" <<'SAMPLE'
KERNEL[111.000000] change   /devices/pci0000:00/0000:00:04.0 (pci)
SAMPLE
expect "an unrelated change after the fault" "$gpu1" 1
# The recovery: a second change for GPU 1.
cat >>"$sample" <<'SAMPLE'
KERNEL[120.000000] change   /devices/pci0000:00/0000:00:05.0 (pci)
SAMPLE
expect "after the recovery" "$gpu1" 2

# A platform PCI host, as an ARM64 guest has, and a line cut short mid-write.
cat >"$sample" <<'SAMPLE'
KERNEL[5.000001] change   /devices/platform/4010000000.pcie/pci0000:00/0000:00:02.0 (pci)
KERNEL[5.000002] change   /devices/platform/4010000000.pcie/pci0000:00/0000:00:02.0
KERNEL[5.0000
SAMPLE
expect "platform host and a partial line" /devices/platform/4010000000.pcie/pci0000:00/0000:00:02.0 1
echo "count_changes: ok"

for tool in setsid stdbuf realpath; do
    if ! command -v "$tool" >/dev/null; then
        echo "fault-guest.sh: skipped, $tool is not installed"
        exit 0
    fi
done

# A stand-in guest: four GPUs whose PCI order is not their index order, and a
# udevadm that prints the banner and then every line appended to a file.
guest=$(mktemp -d)
trap 'bash "$guest/work/fault-guest.sh" stop 2>/dev/null || true; rm -rf -- "$sample" "$guest"' EXIT
mkdir -p "$guest/work" "$guest/bin" "$guest/sys/bus/pci/drivers/nvidia"
cp "$fixture/fault-guest.sh" "$fixture/uevents.sh" "$guest/work/"
slot=(07 04 06 05)
for index in 0 1 2 3; do
    bdf=0000:00:${slot[index]}.0
    mkdir -p "$guest/sys/devices/pci0000:00/$bdf"
    echo "$index" >"$guest/sys/devices/pci0000:00/$bdf/gpu_index"
    echo ok >"$guest/sys/devices/pci0000:00/$bdf/health"
    ln -s "../../../../devices/pci0000:00/$bdf" "$guest/sys/bus/pci/drivers/nvidia/$bdf"
done
: >"$guest/kernel-events"
cat >"$guest/bin/udevadm" <<UDEVADM
#!/bin/sh
printf 'monitor will print the received events for:\nKERNEL - the kernel uevent\n\n'
exec tail -n +1 -f '$guest/kernel-events'
UDEVADM
chmod +x "$guest/bin/udevadm"

device_of() { echo "/devices/pci0000:00/0000:00:${slot[$1]}.0"; }
set_health() { echo "$2" >"$guest/sys$(device_of "$1")/health"; }
# uevent TIME ACTION GPU emits a kernel uevent and waits for the recorder,
# which must be running, to have written it.
uevent() {
    printf 'KERNEL[%s] %-8s %s (pci)\n' "$1" "$2" "$(device_of "$3")" >>"$guest/kernel-events"
    for _ in $(seq 40); do
        if grep -qF "KERNEL[$1]" "$guest/work/uevents"; then
            return 0
        fi
        sleep 0.25
    done
    echo "the stand-in udevadm did not record the uevent at $1" >&2
    exit 1
}
guest() {
    PATH=$guest/bin:$PATH FAULT_GUEST_SYSFS=$guest/sys FAULT_GUEST_PATIENCE=${patience:-20} FAULT_GUEST_SETTLE=${settle:-0} \
        bash "$guest/work/fault-guest.sh" "$@"
}
# passes NAME WANT-COUNT ARGS...: the step succeeds and prints the count.
passes() {
    local name=$1 want=$2 got
    shift 2
    if ! got=$(guest "$@" 2>"$guest/stderr" | tail -n 1) || [[ $got != "$want" ]]; then
        printf '%s: fault-guest.sh %s printed %s, expected %s\n' "$name" "$*" "$got" "$want" >&2
        cat "$guest/stderr" >&2
        exit 1
    fi
}
# fails NAME MESSAGE ARGS...: the step fails and says why.
fails() {
    local name=$1 message=$2
    shift 2
    if patience=3 guest "$@" >"$guest/stdout" 2>"$guest/stderr"; then
        printf '%s: fault-guest.sh %s succeeded, expected: %s\n' "$name" "$*" "$message" >&2
        exit 1
    fi
    if ! grep -qF -- "$message" "$guest/stderr"; then
        printf '%s: fault-guest.sh %s failed without saying: %s\n' "$name" "$*" "$message" >&2
        cat "$guest/stderr" >&2
        exit 1
    fi
}

# GPU 1 is found from gpu_index, not from PCI order.
passes "start" 0 start 1
if [[ $(cat "$guest/work/devpath-1") != "$(device_of 1)" || $(cat "$guest/work/devpath-0") != "$(device_of 0)" ]]; then
    echo "start: GPU device paths were not resolved from gpu_index" >&2
    exit 1
fi

# Phase 1. Nothing happened yet: neither the health alone nor an event for
# another action is a notification.
fails "no event, no health" "fault-set: no new change uevent for GPU 1 ($(device_of 1)): 0 recorded, 0 of them before this phase; its health is ok" expect fault-set failed 0
set_health 1 failed
uevent 200.000001 bind 1
fails "health without an event" "fault-set: no new change uevent for GPU 1" expect fault-set failed 0
# The event arrives while the guest half is waiting.
(sleep 1 && uevent 201.000001 change 1) &
passes "phase 1" 1 expect fault-set failed 0
wait

# Phase 2. The earlier event must not count again, with or without the
# health having recovered.
fails "stale event, stale health" "fault-cleared: no new change uevent for GPU 1 ($(device_of 1)): 1 recorded, 1 of them before this phase; its health is failed" expect fault-cleared ok 1
set_health 1 ok
fails "recovered without a notification" "fault-cleared: no new change uevent for GPU 1 ($(device_of 1)): 1 recorded, 1 of them before this phase; its health is ok" expect fault-cleared ok 1
# A new event but the wrong health.
set_health 1 failed
uevent 202.000001 change 1
fails "event without recovery" "fault-cleared: GPU 1 health is failed, expected ok" expect fault-cleared ok 1
set_health 1 ok
passes "phase 2" 2 expect fault-cleared ok 1
# A change that arrives during the settle belongs to the phase that is
# settling: the count it returns includes it, so the next phase cannot take
# it for its own notification. The stand-in sleep emits the event when the
# settle starts and returns once the recorder has written it, so the event
# is neither before the first count nor after the last one.
real_sleep=$(command -v sleep)
cat >"$guest/bin/sleep" <<SLEEP
#!/bin/sh
if [ "\$1" = 7 ] && [ -e '$guest/settle-event' ]; then
    rm -f '$guest/settle-event'
    printf 'KERNEL[202.500001] change   %s (pci)\n' '$(device_of 1)' >>'$guest/kernel-events'
    for _ in \$(seq 40); do
        if grep -qF 'KERNEL[202.500001]' '$guest/work/uevents'; then
            exit 0
        fi
        '$real_sleep' 0.25
    done
    echo 'the stand-in udevadm did not record the settle uevent' >&2
    exit 1
fi
exec '$real_sleep' "\$@"
SLEEP
chmod +x "$guest/bin/sleep"
: >"$guest/settle-event"
settle=7 passes "event during the settle" 3 expect fault-cleared ok 1
if [[ -e $guest/settle-event ]]; then
    echo "event during the settle: fault-guest.sh did not reach its settle" >&2
    exit 1
fi
rm -f "$guest/bin/sleep"

# The other GPUs: none may fail, and none may have a change uevent.
set_health 3 failed
fails "another GPU failed" "fault-cleared: GPU 3 health is failed, expected ok: only GPU 1 has a fault" expect fault-cleared ok 1
set_health 3 ok
uevent 203.000001 change 2
fails "another GPU notified" "fault-cleared: 1 change uevents for GPU 2 ($(device_of 2)), expected none: only GPU 1 has a fault" expect fault-cleared ok 1

# start refuses a GPU that is already failed and a tray with a GPU missing.
guest stop
set_health 2 failed
fails "failed before the test" "start: GPU 2 health is failed before any fault, expected ok" start 1
set_health 2 ok
rm "$guest/sys/bus/pci/drivers/nvidia/0000:00:${slot[3]}.0"
fails "a GPU not bound" "start: no PCI device bound to the stub driver has gpu_index 3" start 1

# stop ends the recorder it started.
ln -s "../../../../devices/pci0000:00/0000:00:${slot[3]}.0" "$guest/sys/bus/pci/drivers/nvidia/0000:00:${slot[3]}.0"
: >"$guest/kernel-events"
passes "restart" 0 start 1
recorder=$(cat "$guest/work/monitor.pid")
guest stop
for _ in $(seq 20); do
    if ! kill -0 "$recorder" 2>/dev/null; then
        break
    fi
    sleep 0.25
done
if kill -0 "$recorder" 2>/dev/null || [[ -e $guest/work/monitor.pid ]]; then
    echo "stop: the uevent recorder is still running" >&2
    exit 1
fi
echo "fault-guest.sh: ok"
