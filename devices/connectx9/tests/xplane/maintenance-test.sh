#!/bin/bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

set -euo pipefail
out=${1:?provide evidence directory}
mkdir -p "$out"
ctl() { vm shell cx9-planeprobe-control -- /tmp/doca-xplane-client maintenance "$@" </dev/null; }
for state in plane0 plane1 neither restored; do
 p0=false; p1=false
 case $state in plane0) p1=true;; plane1) p0=true;; neither) p0=true; p1=true;; esac
 ctl set-link-maintenance --pf_name ens18np0 --enabled "$p0"
 ctl set-link-maintenance --pf_name ens19np1 --enabled "$p1"
 ctl get-link-maintenance --pf_name ens18np0 > "$out/$state-api0.txt"
 ctl get-link-maintenance --pf_name ens19np1 > "$out/$state-api1.txt"
 vm shell cx9-planeprobe-host -- sudo ip neigh flush dev ens18np0
 sleep 2
 for plane in 0 1; do
  iface=ens18np0; [[ $plane == 1 ]] && iface=ens19np0
  vm shell cx9-planeprobe-peer -- sudo ip netns exec plane$plane python3 /tmp/capture-icmp.py "$iface" > "$out/$state-capture$plane.jsonl" &
  pids[$plane]=$!
 done
 sleep 1
 rc=0
 vm shell cx9-planeprobe-host -- ping -c 5 -i .2 -W 1 198.18.50.2 > "$out/$state-ping.txt" 2>&1 || rc=$?
 wait "${pids[0]}"; wait "${pids[1]}"
 if [[ $state == neither ]]; then [[ $rc != 0 ]]; grep -q '0 received' "$out/$state-ping.txt"
 else [[ $rc == 0 ]]; grep -q '5 received' "$out/$state-ping.txt"; fi
 if [[ $state == plane0 ]]; then [[ $(wc -l < "$out/$state-capture0.jsonl") == 5 && ! -s "$out/$state-capture1.jsonl" ]]; fi
 if [[ $state == plane1 ]]; then [[ $(wc -l < "$out/$state-capture1.jsonl") == 5 && ! -s "$out/$state-capture0.jsonl" ]]; fi
 vm shell cx9-planeprobe-control -- sudo ovs-vsctl --columns=name,cfm_mpid,cfm_fault list Interface > "$out/$state-cfm.txt"
 echo "PASS: $state"
done
