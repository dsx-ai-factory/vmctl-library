#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
set -euo pipefail
fixture=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
out=${1:?provide evidence directory}
mkdir -p "$out"
vm cp "$fixture/query-vport.c" cx9-ecpf-control:/tmp/query-vport.c
vm shell cx9-ecpf-control -- cc -Wall -Wextra -Werror /tmp/query-vport.c -o /tmp/query-vport -lmlx5 -libverbs </dev/null
vm cp cx9-ecpf-control:/tmp/query-vport "$out/query-vport"
vm cp "$out/query-vport" cx9-ecpf-host:/tmp/query-vport
vm shell cx9-ecpf-host -- chmod +x /tmp/query-vport </dev/null
rdma() { vm shell "$1" -- ls /sys/class/infiniband </dev/null; }
control_device=$(rdma cx9-ecpf-control)
host_device=$(rdma cx9-ecpf-host)
[[ $control_device =~ ^[a-zA-Z0-9_]+$ && $host_device =~ ^[a-zA-Z0-9_]+$ ]]
query() { vm shell "$1" -- sudo /tmp/query-vport "$2" "$3" </dev/null; }
compare() {
 local label=$1 expected_mc=${2:-}
 for attempt in {1..20}; do
  query cx9-ecpf-host "$host_device" local > "$out/$label-local.json"
  if query cx9-ecpf-control "$control_device" remote > "$out/$label-remote.json" && cmp -s "$out/$label-local.json" "$out/$label-remote.json"; then
   if [[ -n $expected_mc ]] && ! python3 - "$out/$label-remote.json" "$expected_mc" <<'PYMC'
import json,sys
v=json.load(open(sys.argv[1]))
sys.exit(0 if ('01005e000099' in v['mc']) == (sys.argv[2] == 'present') else 1)
PYMC
   then
    sleep 0.5
    continue
   fi
   cat "$out/$label-remote.json"
   return 0
  fi
  sleep 0.5
 done
 echo 'Remote vport did not converge to host context' >&2
 return 1
}
compare_caps() {
 local label=$1
 query cx9-ecpf-host "$host_device" localcaps > "$out/$label-local-caps.txt"
 for attempt in {1..20}; do
  if query cx9-ecpf-control "$control_device" remotecaps > "$out/$label-remote-caps.txt" && cmp -s "$out/$label-local-caps.txt" "$out/$label-remote-caps.txt"; then
   echo "PASS: $label remote current/maximum GENERAL and GENERAL_2 match host"
   return 0
  fi
  sleep 0.5
 done
 return 1
}
restore() {
 vm start cx9-ecpf-host </dev/null || return
 for attempt in {1..30}; do
  if vm shell cx9-ecpf-host -- sudo ip link set ens18np0 mtu 4096 up </dev/null; then
   vm shell cx9-ecpf-host -- sudo ip address replace 198.18.50.1/24 dev ens18np0 </dev/null
   return
  fi
  sleep 1
 done
 return 1
}
trap 'restore || true' EXIT
compare initial
compare_caps initial
query cx9-ecpf-control "$control_device" switchcaps > "$out/switch-caps.txt"
query cx9-ecpf-host "$host_device" deniedswitchcaps > "$out/host-switch-caps-denied.txt"
python3 - "$out/switch-caps.txt" <<'PYSWITCH'
import sys
v=[bytes.fromhex(s) for s in open(sys.argv[1])]
assert len(v)==4 and all(len(x)==4096 for x in v)
assert v[0]==v[1] and v[2]==v[3]
expected=bytearray(4096); expected[0]=0x50; expected[1]=0x80; expected[3]=0x40
assert v[2]==expected
fdb=v[0][64:128]
assert v[0][0]==1 and not any(v[0][1:64]) and not any(v[0][192:])
assert fdb[4]&63==20 and fdb[7]==255 and fdb[15]==6 and fdb[23]==12
print('PASS: ECPF current/maximum ESW/FDB capabilities expose bounded profile')
PYSWITCH
query cx9-ecpf-control "$control_device" localstates > "$out/local-esw-states.txt"
query cx9-ecpf-host "$host_device" deniedstates > "$out/host-local-states-denied.txt"
query cx9-ecpf-control "$control_device" esw > "$out/esw-context.txt"
query cx9-ecpf-control "$control_device" local > "$out/manager-local.json"
query cx9-ecpf-control "$control_device" manager > "$out/manager-explicit.json"
cmp "$out/manager-local.json" "$out/manager-explicit.json"
query cx9-ecpf-control "$control_device" uplink > "$out/uplink.json"
query cx9-ecpf-host "$host_device" denieduplink > "$out/host-uplink-denied.json"
python3 - "$out/manager-local.json" "$out/uplink.json" <<'PYUPLINK'
import json,sys
manager,uplink=(json.load(open(p)) for p in sys.argv[1:])
assert uplink['mac'] == manager['mac'], (manager,uplink)
assert uplink['mtu'] >= 64 and uplink['admin'] == 2 and uplink['up'] == 1, uplink
assert all(uplink[k] == '' for k in ('uc','mc','vlan')), uplink
PYUPLINK
# Stock netlink updates the physical port MTU; the read-only uplink probe follows it.
vm shell cx9-ecpf-control -- sudo ip link set ens18np0 mtu 2048 </dev/null
query cx9-ecpf-control "$control_device" uplink > "$out/uplink-mtu.json"
python3 - "$out/uplink-mtu.json" <<'PYUPLINKMTU'
import json,sys
v=json.load(open(sys.argv[1]))
assert v['mtu'] == 2070, v
PYUPLINKMTU
vm shell cx9-ecpf-control -- sudo ip link set ens18np0 mtu 4096 </dev/null
query cx9-ecpf-control "$control_device" uplink > "$out/uplink-restored.json"
query cx9-ecpf-host "$host_device" deniedesw > "$out/host-esw-denied.txt"
query cx9-ecpf-host "$host_device" deniedcaps > "$out/host-caps-denied.txt"
query cx9-ecpf-control "$control_device" policy > "$out/esw-policy.json"
python3 - "$out/esw-policy.json" <<'PYPOLICY'
import json,sys
v=json.load(open(sys.argv[1]))
assert v == {'status':0, 'admin':2, 'up':1}, v
PYPOLICY
query cx9-ecpf-host "$host_device" denied > "$out/host-denied.json"
vm shell cx9-ecpf-host -- sudo ip link set ens18np0 mtu 2048 </dev/null
compare mtu
python3 - "$out/initial-local.json" "$out/mtu-local.json" <<'PY'
import json,sys
old,new=(json.load(open(p)) for p in sys.argv[1:])
assert old['mtu'] != new['mtu'], (old,new)
assert old['mac'] == new['mac'], (old,new)
PY
# Stock ip programs a multicast list update; prove the mirrored bytes changed.
vm shell cx9-ecpf-host -- sudo ip maddress add 01:00:5e:00:00:99 dev ens18np0 </dev/null
compare multicast present
python3 - "$out/mtu-local.json" "$out/multicast-local.json" <<'PYLIST'
import json,sys
old,new=(json.load(open(p)) for p in sys.argv[1:])
assert old['mc'] != new['mc'], (old,new)
assert '01005e000099' in new['mc'], new
PYLIST
vm shell cx9-ecpf-host -- sudo ip maddress del 01:00:5e:00:00:99 dev ens18np0 </dev/null
compare multicast_removed absent
vm stop cx9-ecpf-host </dev/null
absent=false
for attempt in {1..20}; do
 if query cx9-ecpf-control "$control_device" absent > "$out/host-absent.json"; then absent=true; break; fi
 sleep 0.5
done
[[ $absent == true ]]
query cx9-ecpf-control "$control_device" absentcaps > "$out/host-caps-absent.txt"
query cx9-ecpf-control "$control_device" uplink > "$out/uplink-host-absent.json"
cmp "$out/uplink-restored.json" "$out/uplink-host-absent.json"
restore
trap - EXIT
# Ubuntu may clear /tmp on boot. Reinstall test tools and the RDMA buffer helper.
vm cp "$out/query-vport" cx9-ecpf-host:/tmp/query-vport
vm shell cx9-ecpf-host -- chmod +x /tmp/query-vport </dev/null
vm cp "$fixture/buffers.sh" cx9-ecpf-host:/tmp/cx9-buffers.sh
vm shell cx9-ecpf-host -- sudo modprobe mlx5_ib </dev/null
host_device=$(rdma cx9-ecpf-host)
compare restarted
compare_caps restarted
query cx9-ecpf-control "$control_device" switchcaps > "$out/restarted-switch-caps.txt"
cmp "$out/switch-caps.txt" "$out/restarted-switch-caps.txt"
query cx9-ecpf-control "$control_device" localstates > "$out/restarted-local-esw-states.txt"
query cx9-ecpf-control "$control_device" esw > "$out/restarted-esw-context.txt"
query cx9-ecpf-control "$control_device" uplink > "$out/uplink-host-restarted.json"
cmp "$out/uplink-restored.json" "$out/uplink-host-restarted.json"
echo 'PASS: uplink NIC context tracks port MTU, denies host access and survives host restart'
echo 'PASS: remote vport matches host, tracks MTU, denies host access, withdraws on disconnect and recovers on restart'
