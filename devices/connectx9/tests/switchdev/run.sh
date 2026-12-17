#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
common=$fixture/../ecpf
out=$(realpath -m "${1:?provide evidence directory outside source}")
mkdir -p "$out"
mode=${CX9_FORWARD_MODE:-software}
case $mode in software|hardware|bridge|ovs) ;; *) echo 'Invalid CX9_FORWARD_MODE' >&2; exit 1;; esac
export CX9_TEST_PREFIX=cx9-switchdev
python3 "$fixture/../../../../scripts/stage-connectx9.py"
control() { vm shell cx9-switchdev-control -- "$@" </dev/null; }
probe() { vm shell cx9-switchdev-host -- ping -I ens18np0 -c "$1" -W 1 198.18.50.2 </dev/null; }
cleanup() {
 result=$?
 trap - EXIT
 for node in cx9-switchdev-control cx9-switchdev-host cx9-switchdev-peer; do
  timeout 15 vm shell "$node" -- sudo dmesg > "$out/$node-dmesg.txt" 2>&1 || true
  timeout 15 vm shell "$node" -- ip -details address show > "$out/$node-address.txt" 2>&1 || true
 done
 if ! timeout 30 vm stack down -f "$fixture/vm.yaml"; then
  for node in cx9-switchdev-control cx9-switchdev-host cx9-switchdev-peer; do vm kill "$node" || true; done
  vm stack down -f "$fixture/vm.yaml" || result=1
 fi
 exit "$result"
}
trap cleanup EXIT
vm stack up -f "$fixture/controller.yaml"
control sudo devlink dev eswitch set pci/0000:01:00.0 mode switchdev > "$out/switchdev.txt" 2>&1
control sudo devlink port show > "$out/ports.txt"
vm stack up -f "$fixture/vm.yaml"
vm cp "$common/inventory-setup.sh" cx9-switchdev-control:/tmp/setup.sh
control sudo bash /tmp/setup.sh > "$out/control-setup.txt" 2>&1 &
pids=("$!")
for pair in cx9-switchdev-host:198.18.50.1 cx9-switchdev-peer:198.18.50.2; do
 node=${pair%:*}; address=${pair#*:}
 vm cp "$common/guest-setup.sh" "$node:/tmp/setup.sh"
 vm cp "$common/buffers.sh" "$node:/tmp/cx9-buffers.sh"
 vm shell "$node" -- sudo env CX9_TEST_IP="$address" bash /tmp/setup.sh </dev/null > "$out/$node-setup.txt" 2>&1 &
 pids+=("$!")
done
result=0
for pid in "${pids[@]}"; do wait "$pid" || result=1; done
[[ $result == 0 ]]
if [[ $mode == ovs ]]; then
 control sudo env DEBIAN_FRONTEND=noninteractive apt-get install -y openvswitch-switch > "$out/ovs-install.txt" 2>&1
 control sudo ovs-vsctl set Open_vSwitch . other_config:hw-offload=true
 control sudo systemctl restart openvswitch-switch
 control ovs-vswitchd --version > "$out/ovs-version.txt"
fi
for pair in cx9-switchdev-host:198.18.50.1 cx9-switchdev-peer:198.18.50.2; do
 node=${pair%:*}; address=${pair#*:}
 vm cp "$fixture/network-restart.sh" "$node:/tmp/network-restart.sh"
 vm shell "$node" -- sudo env CX9_TEST_IP="$address" bash /tmp/network-restart.sh </dev/null > "$out/$node-network-restart.txt" 2>&1
done
vm cp "$fixture/forward.sh" cx9-switchdev-control:/tmp/forward.sh
control sudo bash /tmp/forward.sh "$mode" > "$out/forward.txt" 2>&1
python3 "$common/topology-test.py" "$CX9_TEST_PREFIX" > "$out/topology.txt"
probe 5 > "$out/ping.txt" 2>&1
if [[ $mode == hardware ]]; then
 bash "$fixture/vlan-test.sh" "$out/vlan" > "$out/vlan-test.txt" 2>&1
 probe 5 > "$out/after-vlan-ping.txt" 2>&1
fi
bash "$common/rdma-test.sh" "$out/rdma" > "$out/rdma.txt" 2>&1
if [[ $mode == bridge ]]; then
 control sudo ip link set ens18nc1pf0 nomaster
elif [[ $mode == ovs ]]; then
 control sudo ovs-vsctl del-port br0 ens18nc1pf0
else
 control sudo tc filter del dev ens18nc1pf0 ingress
fi
set +e
probe 3 > "$out/withdrawn.txt" 2>&1
result=$?
set -e
[[ $result == 1 ]]
control sudo bash /tmp/forward.sh "$mode" restore
probe 5 > "$out/restored.txt" 2>&1
vm cp "$common/driver-control.sh" cx9-switchdev-control:/tmp/driver-control.sh
control sudo bash /tmp/driver-control.sh unbind > "$out/unbind.txt" 2>&1
control sudo bash /tmp/driver-control.sh bind > "$out/bind.txt" 2>&1
control sudo devlink dev eswitch set pci/0000:01:00.0 mode switchdev > "$out/rebind-switchdev.txt" 2>&1
control sudo bash /tmp/forward.sh "$mode" > "$out/rebind-forward.txt" 2>&1
probe 5 > "$out/rebind-ping.txt" 2>&1
bash "$common/rdma-test.sh" "$out/rdma-rebind" > "$out/rdma-rebind.txt" 2>&1
if [[ $mode == ovs ]]; then
 probe 5 > "$out/final-ping.txt" 2>&1
 control sudo ovs-appctl dpctl/dump-flows -m type=offloaded > "$out/ovs-offloaded-flows.txt"
 control sudo ovs-vsctl --columns=name,error list Interface > "$out/ovs-interfaces.txt"
 for iface in ens18np0 ens18nc1pf0; do
  control sudo tc -s filter show dev "$iface" ingress > "$out/$iface-counters.txt"
 done
 python3 - "$out" <<'OVS'
from pathlib import Path
import re
import sys
p = Path(sys.argv[1])
text = (p / "ovs-offloaded-flows.txt").read_text()
for iface in ("ens18np0", "ens18nc1pf0"):
    flows = [line for line in text.splitlines()
             if "in_port(" + iface + ")" in line and "eth_type(0x0800)" in line
             and "offloaded:yes" in line and "dp:tc" in line]
    counts = [re.search(r"packets:(\d+), bytes:(\d+)", line) for line in flows]
    assert any(c and int(c[1]) >= 64 and int(c[2]) >= 64 * 65536 for c in counts), (iface, text)
    assert re.search(r"^\s*in_hw\b", (p / (iface + "-counters.txt")).read_text(), re.M), iface
errors = [line.split(":", 1)[1].strip()
          for line in (p / "ovs-interfaces.txt").read_text().splitlines()
          if line.strip().startswith("error")]
assert len(errors) >= 3 and all(error == "[]" for error in errors), errors
print("PASS: OVS hardware traffic on both ports and no interface errors")
OVS
elif [[ $mode == bridge ]]; then
 control bridge -s fdb show br br0 > "$out/bridge-fdb.txt"
 control bridge link show > "$out/bridge-links.txt"
 python3 - "$out/bridge-fdb.txt" <<'FDB'
from pathlib import Path
import sys
text = Path(sys.argv[1]).read_text()
for iface in ("ens18np0", "ens18nc1pf0"):
    assert any("dev " + iface + " " in line and "offload" in line.split()
               for line in text.splitlines()), (iface, text)
print("PASS: both bridge ports have offloaded FDB entries")
FDB
else
for iface in ens18np0 ens18nc1pf0; do
 control sudo tc -s filter show dev "$iface" ingress > "$out/$iface-counters.txt"
done
python3 - "$out" "$mode" <<'COUNTERS'
from pathlib import Path
import re
import sys
for iface in ("ens18np0", "ens18nc1pf0"):
    text = (Path(sys.argv[1]) / (iface + "-counters.txt")).read_text()
    if sys.argv[2] == "hardware":
        assert re.search(r"^\s*in_hw\b", text, re.M), (iface, "rule not in hardware")
    counters = re.search(r"Sent (\d+) bytes (\d+) pkt", text)
    assert counters and all(int(value) > 0 for value in counters.groups()), (iface, text)
print("PASS: both forwarding rules report nonzero packet/byte counters")
COUNTERS
fi
echo "SWITCHDEV_${mode}_WITHDRAWAL_REBIND_AND_768_WRITES_VERIFIED"
