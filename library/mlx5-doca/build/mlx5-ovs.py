#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Configure and inspect the native DOCA eSwitch lab (run inside its DPU)."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time

sys.path.append("/usr/local/lib/vmctl")
from mlx5_lab import run, prepare_device

BRIDGE = "br-dca"
PORTS = {"wire": 1, "hostpf": 2}
FLOW_COOKIE = "0xdca"
DROP_COOKIE = "0xdca01"

def vsctl(*args):
    return run("ovs-vsctl", "--timeout=15", *args)

def flow(*args):
    return run("ovs-ofctl", "-O", "OpenFlow13", *args)

def offloaded_packets(dump, source, destination, output="wire"):
    """Require a native DOCA datapath entry for this exact IPv4 ICMP flow."""
    total = 0
    for line in dump.splitlines():
        if not re.search(r"offloaded:\s*yes\b", line):
            continue
        if not re.search(r"dp:\s*doca\b", line):
            continue
        action = re.search(r"actions:([^,\s]+)", line)
        if action is None or action[1] != output:
            continue
        header = re.search(r"ipv4\(([^)]*)\)", line)
        if header is None:
            continue
        fields = dict(re.findall(r"(\w+)=([^,\s)]+)", header[1]))
        if fields.get("src") != source or fields.get("dst") != destination or fields.get("proto") != "1":
            continue
        count = re.search(r"packets:\s*(\d+)", line)
        if count:
            total += int(count[1])
    return total

def ports_ready():
    for name, expected in PORTS.items():
        actual = vsctl("get", "Interface", name, "ofport")
        error = vsctl("get", "Interface", name, "error")
        if actual != str(expected) or error not in ("[]", '""'):
            raise ValueError(f"native port {name}: expected ofport {expected} and no error; got ofport={actual}, error={error}")

def prepare():
    pci = prepare_device()
    run("systemctl", "start", "ovsdb-server.service")
    vsctl("--no-wait", "set", "Open_vSwitch", ".",
          "other_config:doca-init=true", "other_config:dpdk-init=true",
          "other_config:hw-offload=true", "other_config:hw-offload-ct-size=0",
          "other_config:flow-limit=128", "other_config:max-idle=60000",
          "other_config:default-datapath-type=netdev")
    vsctl("--no-wait", "--may-exist", "add-br", BRIDGE, "--",
          "set", "Bridge", BRIDGE, "datapath_type=netdev", "fail_mode=secure")
    base = f"{pci},dv_xmeta_en=4,dv_flow_en=2,probe_opt_en=1"
    for name, port in PORTS.items():
        devargs = base if name == "wire" else base + ",representor=pf0vf65535"
        vsctl("--no-wait", "--may-exist", "add-port", BRIDGE, name, "--",
              "set", "Interface", name, "type=dpdk", "mtu_request=1500",
              f"ofport_request={port}", f"options:dpdk-devargs={devargs}")
    run("systemctl", "restart", "ovs-vswitchd.service")
    # OVS starts asynchronously; retain the last concrete readiness error.
    deadline = time.monotonic() + 90
    while True:
        try:
            ports_ready()
            break
        except ValueError as error:
            if time.monotonic() >= deadline:
                raise
            print(f"waiting for DOCA ports: {error}", file=sys.stderr)
            time.sleep(2)
    forward()
    print(json.dumps({"pci": pci, "bridge": BRIDGE, "ports": PORTS}))

def forward():
    ports_ready()
    flow("del-flows", BRIDGE, f"cookie={DROP_COOKIE}/-1")
    flow("del-flows", BRIDGE, f"cookie={FLOW_COOKIE}/-1")
    for incoming, outgoing in ((1, 2), (2, 1)):
        flow("add-flow", BRIDGE,
             f"cookie={FLOW_COOKIE},table=0,priority=100,in_port={incoming},actions=output:{outgoing}")
    # Exact ICMP matches keep the observed counters separate from DHCP/IPv6 and
    # from other packets that share an OVS wildcard megaflow.
    for incoming, outgoing, source, destination in (
            (2, 1, "198.18.0.1", "198.18.0.2"),
            (1, 2, "198.18.0.2", "198.18.0.1")):
        flow("add-flow", BRIDGE,
             f"cookie={FLOW_COOKIE},table=0,priority=150,in_port={incoming},icmp,nw_src={source},nw_dst={destination},actions=output:{outgoing}")
    print("Forwarding enabled")

def drop():
    ports_ready()
    flow("add-flow", BRIDGE,
         f"cookie={DROP_COOKIE},table=0,priority=200,in_port=2,icmp,nw_src=198.18.0.1,nw_dst=198.18.0.2,actions=drop")
    print("Host ICMP to 198.18.0.2 blocked")

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=("prepare", "forward", "drop", "status", "check-offload"))
    parser.add_argument("--source", default="198.18.0.1")
    parser.add_argument("--destination", default="198.18.0.2")
    parser.add_argument("--output", choices=("wire", "hostpf", "drop"), default="wire")
    parser.add_argument("--min-packets", type=int, default=1)
    args = parser.parse_args()
    if args.min_packets < 1:
        raise ValueError("--min-packets must be positive")
    if os.geteuid() != 0:
        raise ValueError("run with sudo inside the DPU VM")
    if args.command == "prepare":
        prepare()
    elif args.command == "forward":
        forward()
    elif args.command == "drop":
        drop()
    elif args.command == "status":
        ports_ready()
        print(vsctl("show"))
        print(flow("dump-flows", BRIDGE))
        print(run("ovs-appctl", "dpctl/dump-flows", "-m"))
    else:
        ports_ready()
        dump = run("ovs-appctl", "dpctl/dump-flows", "-m", "type=offloaded")
        count = offloaded_packets(dump, args.source, args.destination, args.output)
        if count < args.min_packets:
            raise ValueError(f"expected at least {args.min_packets} DOCA-offloaded packets for {args.source} -> {args.destination} with output {args.output}; found {count}\n{dump}")
        print(f"DOCA_OFFLOAD_PASSED packets={count} source={args.source} destination={args.destination} output={args.output}")

def entrypoint():
    try:
        main()
        return 0
    except subprocess.CalledProcessError as error:
        print(f"DCA command failed\n  command: {' '.join(error.cmd)}\n  exit status: {error.returncode}\n  system error: {error.stderr.strip()}", file=sys.stderr)
        return 1
    except (OSError, ValueError) as error:
        print(f"DCA check failed\n  problem: {error}", file=sys.stderr)
        return 1

if __name__ == "__main__":
    sys.exit(entrypoint())
