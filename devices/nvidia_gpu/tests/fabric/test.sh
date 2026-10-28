#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# NMX-C partitions reach the GPUs: a simulated GB200 tray whose GPUs each
# have their own NVLink to the simulated switch tray (library/nvswitch). The
# compute VM installs the stub driver, the guest NVML stack, the tray tool and
# its udev rule, as an image would. The test then repartitions through the
# switch's NMX-C and checks that each GPU's nvidia-smi -q fabric section
# follows: state, cluster UUID (the switch's NVLink domain) and clique ID
# (its partition). Owns the stack and removes it, including after failure.
#
# Needs library/nvswitch-arm64:latest built from this checkout,
# library/ubuntu-26.04-arm64:latest and an ARM64 KVM host.
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
device=$(cd -- "$fixture/../.." && pwd)
stack=$fixture/vm.yaml
domain=6e5f0b2a-1c3d-4e5f-8a9b-0c1d2e3f4a5b
uids=(0x75982e725779aa60 0x2f1a61f78ddf8199 0x4a73dfdb067a370d 0x5c1901d3e2d4b136)

cleanup() {
    status=$?
    trap - EXIT
    if (( status != 0 )); then
        vm shell compute -- sudo dmesg 2>&1 | tail -n 20 >&2 || true
        vm shell nvswitch -- sudo journalctl -u nvos-sim --no-pager -n 30 2>&1 >&2 || true
    fi
    if ! vm stack down -f "$stack" --force >/dev/null 2>&1; then
        echo "Could not remove the nvidia-gpu-fabric stack." >&2
        status=1
    fi
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

vm stack up -f "$stack"

# The guest stack, installed as the lab's Scout image installs it.
tar -C "$device" -c --exclude tool/testdata guest model tool go.mod |
    vm shell compute -- bash -c 'rm -rf /tmp/nvidia-gpu && mkdir /tmp/nvidia-gpu && tar -C /tmp/nvidia-gpu -x'
vm shell compute -- sudo bash -se <<'GUEST'
set -euo pipefail
cd /tmp/nvidia-gpu
export DEBIAN_FRONTEND=noninteractive GOTOOLCHAIN=auto
apt-get -o DPkg::Lock::Timeout=600 update -qq
apt-get -o DPkg::Lock::Timeout=600 install -y -qq \
    build-essential golang-go patch curl "linux-headers-$(uname -r)" >/dev/null
make -C guest/kmod >/dev/null
bash guest/mokka/build.sh /
ldconfig
(cd tool && go build -buildvcs=false -o /usr/local/bin/nvidia-gpu-tray .)
install -m 0755 guest/systemd/vmctl-nvidia-gpu-profile /usr/local/libexec/vmctl-nvidia-gpu-profile
install -m 0644 guest/udev/70-vmctl-nvidia-gpu.rules /etc/udev/rules.d/70-vmctl-nvidia-gpu.rules
install -d /etc/nvml-mock
ln -sfn /run/nvml-mock/config.yaml /etc/nvml-mock/config.yaml
ln -sfn /run/nvml-mock/overrides.yaml /etc/nvml-mock/overrides.yaml
udevadm control --reload
insmod guest/kmod/nvidia.ko
udevadm settle
test -s /run/nvml-mock/config.yaml
test -s /run/nvml-mock/overrides.yaml
GUEST

# The switch's NMX controller, as the datapath test enables it.
nvue() {
    local method=$1 path=$2 body=${3:-}
    vm shell nvswitch -- curl --fail --silent --show-error --insecure --user admin:admin \
        --request "$method" --header 'content-type: application/json' \
        ${body:+--data "$body"} "https://127.0.0.1/nvue_v1$path"
}
vm shell nvswitch -- sudo -u admin sh -ceu 'nv set cluster state enabled && nv config apply -y'
nvue POST /cluster/apps/nmx-controller/manager \
    '{"@update":{"state":"start","parameters":{"state":"enabled"}}}' >/dev/null
for _ in $(seq 30); do
    vm shell nvswitch -- sudo nmxc list >/dev/null 2>&1 && break
    sleep 1
done
nmxc() { vm shell nvswitch -- sudo nmxc "$@"; }

# fabric <module>: the GPU's nvidia-smi -q fabric section, as
# "<state>|<clique>|<cluster uuid>" with the state lowercased without spaces.
fabric() {
    vm shell compute -- sh -ceu "
        index=\$(nvidia-smi --query-gpu=index,platform.module_id --format=csv,noheader |
            awk -F', ' '\$2 == $1 {print \$1}')
        nvidia-smi -q -i \"\$index\" | awk -F' : ' '
            /^    Fabric\$/ {inside = 1; next}
            inside && /^    [^ ]/ {inside = 0}
            inside && \$1 ~ /^ +State +\$/ {state = tolower(\$2); gsub(/[ _]/, \"\", state)}
            inside && \$1 ~ /CliqueId/ {clique = \$2}
            inside && \$1 ~ /ClusterUUID/ {uuid = \$2}
            END {print state \"|\" clique \"|\" uuid}'
    "
}

# expect_fabric <module> <pattern>: wait until the GPU's fabric matches.
expect_fabric() {
    local module=$1 pattern=$2 actual=
    for _ in $(seq 60); do
        actual=$(fabric "$module")
        if [[ $actual == $pattern ]]; then
            printf 'GPU module %s fabric: %s\n' "$module" "$actual"
            return 0
        fi
        sleep 1
    done
    printf 'GPU module %s fabric did not follow the partitions\n  expected: %s\n  actual: %s\n' \
        "$module" "$pattern" "$actual" >&2
    return 1
}

partition_id() { nmxc list | awk -F '\t' -v name="$1" '$2 == name {print $1}'; }

# A factory switch puts every GPU in the default partition.
for module in 1 2 3 4; do
    expect_fabric "$module" "completed|32766|$domain"
done

# Two GPUs in a partition of their own, two in none.
nmxc delete 32766
nmxc create pair "${uids[0]}" "${uids[1]}"
pair=$(partition_id pair)
[[ -n $pair ]]
expect_fabric 1 "completed|$pair|$domain"
expect_fabric 2 "completed|$pair|$domain"
expect_fabric 3 "notstarted|*"
expect_fabric 4 "notstarted|*"
vm shell nvswitch -- ip -o link show master "nvpart$pair" | grep -q 'nvl0g1'

# Moving GPUs updates their clique; deleting a partition detaches its GPUs.
nmxc create other "${uids[2]}" "${uids[3]}"
other=$(partition_id other)
expect_fabric 3 "completed|$other|$domain"
expect_fabric 4 "completed|$other|$domain"
nmxc delete "$pair"
expect_fabric 1 "notstarted|*"
expect_fabric 2 "notstarted|*"
expect_fabric 3 "completed|$other|$domain"
echo "nvidia-smi follows the NMX-C partitions over each GPU's NVLink"
