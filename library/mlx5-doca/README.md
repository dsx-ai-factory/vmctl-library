<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# mlx5 direct DOCA Flow qualification runtime

This ARM64 Ubuntu 24.04 image runs NVIDIA's DOCA Flow SDK against the existing
`devices/mlx5` emulator. The emulator implements the hardware commands and
packet processing. The image supplies the vendor driver, SDK, unmodified
`flow_switch_single` sample, and a focused C qualification workload. It contains
no replacement DOCA library or software packet-forwarding loop.

The mlx5 device uses the shared [routing and rewrite action library](../../devices/flowactions/README.md),
`flowactions`, for MAC SET, IPv4 TTL SET/ADD, and TCP/UDP port SET. Existing IPv4
address SETs compose with these operations. The device retains mlx5 command/queue
handling, steering tables, counters, and packet delivery. The real guest SDK
programs that device through the mlx5 hardware interface.

Checksum deltas preserve disabled UDP checksums and existing checksum errors.
TTL ADD has eight-bit wrap semantics; the application must install its own
expired-TTL policy. The IPv4 edit path supports untagged or single-tagged packets
without IP options or fragmentation. These are the routing actions exercised by
the qualification workload.

## Build

Build `library/ubuntu-24.04-arm64:latest` first, then use the installed matching
vm client and daemon on an ARM64 KVM host:

```sh
vm image build -t library/mlx5-doca:latest library/mlx5-doca/build
python3 library/mlx5-doca/tests/test_eswitch.py
python3 library/mlx5-doca/tests/test_prepare.py
```

Every recipe input is in `build/`. The image installs SHA256-pinned vendor
packages: DOCA SDK/samples 3.4.0112, DOCA OVS 3.4.0040-1.2604086, and the existing
vendor mlx5 driver installer from `library/dpu/build`. Sample and qualification
binaries compile inside the recipe after cache lookup. Managed parent images
remain separate explicit builds. Ubuntu dependencies use the parent release's
APT repositories.

## Exercise the device

Use `vmctl-examples/examples/mlx5-doca` for the host/DPU/peer stack and packet
oracle. Its default path uses the real SDK with OVS stopped:

1. `mlx5-flow-prepare` configures switchdev, hugepages, and native SF1.
2. `doca_flow_switch_single` is the unchanged vendor sample.
3. `mlx5-flow-qualify` programs four pipes: forward, drop, rewrite, and route.
   It accepts `stats`, `sf`, `host`, `remove`, `add`, and `quit` on stdin.
4. The example compares captured Ethernet bytes, independently calculated IP
   and transport checksums, and exact DOCA packet/byte counters. It also checks
   output updates, removal, replacement, and fresh counter allocation.

`mlx5-ovs` is an optional setup/check helper for the separate OVS compatibility
and ping demonstration. `ovs-ofctl` is the upstream Open vSwitch utility; it is
not implemented by this project. Neither command is used to install the direct
SDK qualification workload's rules.

The shared routing/rewrite actions belong in `devices/flowactions`; the existing
NIC model, protocol handling, and integration remain in `devices/mlx5`. This
directory owns the guest runtime. Core and stack YAML schema changes are
unnecessary. DPA/FlexIO binary execution and SimX testing are outside this milestone. See
[test targets](TEST-TARGETS.md) and the device's [qualification record](../../devices/mlx5/QUALIFICATION.md).

## Optional benchmark child

`benchmark/build` builds `library/mlx5-doca-benchmark:latest` from this managed
parent. It adds `mlx5-flow-bench` (two bidirectional source-MAC rules) and
`mlx5-flow-prepare --software` (Linux TC redirects marked `skip_hw`). Both use
the existing mlx5 device. The child keeps every host-side recipe input in its
own build directory and compiles the C application after cache lookup.

```sh
vm image build -t library/mlx5-doca-benchmark:latest library/mlx5-doca/benchmark/build
python3 library/mlx5-doca/benchmark/tests/test_software.py
python3 library/mlx5-doca/benchmark/tests/test_prepare.py
```

The Examples `mlx5-doca/BENCHMARK.md` documents the standard iperf3 client/server
commands, mode selection, and an optional runner that saves repeated A/B results.
Its dedicated endpoint image includes iperf3; this DPU child does not act as an
iperf3 endpoint. Stop existing DOCA applications before switching modes.
