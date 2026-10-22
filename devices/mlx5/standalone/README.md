<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Native mlx5 standalone workflows

These fixtures use `cmd/mlx5-direct`, independently of DPF. The host binds `host`;
the DPU binds `dpu` and optionally `dpu-b`. Each DPU uplink uses an optional
managed network binding. Firmware authority runs inside the primary DPU model.

From the Library repository root, generate the host ARM64 ROM before building
the device:

```sh
bash devices/mlx5/cmd/mlx5-device-uefi/build-rom.sh
go -C devices/mlx5 build ./cmd/mlx5-control
```

Initialize the pinned Core submodule before building the control CLI. The
workflows below require that CLI.

Run checkout-dependent VM tests inside a disposable nested-KVM development VM
with its matching checkout-built `vm` on PATH.

- [direct.yaml](direct.yaml) connects a host, DPU, and external peer. Run
  `direct-test.sh /path/to/amd64/mlx5-control` to check control queries and
  bidirectional regular/jumbo forwarding through native representors and OVS.
  The script owns and removes the stack, including after failure.
- [bridge.yaml](bridge.yaml) uses two ARM64 Ubuntu 26.04 VMs, a host VF,
  and both DPU physical ports in switchdev mode. From the library root, run
  `bash devices/mlx5/standalone/bridge-test.sh /path/to/artifacts`
  to check native Linux-bridge attachment, learned FDB offload, bidirectional
  IPv4/IPv6 forwarding and receive checksum diagnostics. The script collects
  logs and removes the stack, including after failure. Build the
  `library/ubuntu-26.04-arm64:latest` image and host ARM64 ROM first.
- [direct-dual.yaml](direct-dual.yaml) binds two DPU physical ports to separate
  managed networks. It shares stack/VM names with `direct.yaml`; run one at a time.
  `direct-test.sh` exercises the single-port fixture only.
- [vm.yaml](vm.yaml) and [vm-amd64.yaml](vm-amd64.yaml) provide Arm64 and amd64
  host/DPU fixtures with disconnected uplinks. [SF acceptance](SF.md) exercises
  local subfunction forwarding with software OVS. `MLX5_STACK` selects a fixture.
- [MFT compatibility](MFT.md) describes native PCI management. The library DPU
  image includes a [native MST test](../../../library/dpu/tests/native-mst/test.sh).

Guest helper scripts support SF, MFT, identity, and discovery probes. The control
CLI maps the native PF's `resource1`; it requires no guest firmware daemon.
Go tests cover state persistence, authentication, packet queues, shared identity,
and native ABI behavior. Live forwarding and performance require separate guest
qualification.
