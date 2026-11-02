<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# BlueField 3 device

This is a separate BF3 model harvested from `devices/mlx5`. It has its own
firmware authority, capability policy, resource state, native PCI frontend,
and tests. The existing mlx5 device is unchanged and imports none of the new
shared code. No existing stack is migrated automatically.

BF3 imports `shared/mlx5/protocol` for mlx5 wire layouts and field encoding.
The shared module has no device state, BF3/SuperNIC switches, or SDK dependency.
The mock GPU does not import it. Queue and memory behavior remains BF3-owned
until a reusable boundary is implemented and tested; the shared package is
not a second name for the complete old model.

The device exposes BlueField-3 PF identity `15b3:a2dc`, a host attachment,
a primary `dpu` attachment, and optional `dpu-b`. Each DPU attachment can
connect an Ethernet uplink. Stock mlx5 drivers see the inherited Ethernet,
SR-IOV, and representor functionality. RoCE remains disabled. This is not BF4
or a ConnectX-9 device.

## Build inputs

Run from the library repository root:

```sh
bash devices/bf3/cmd/mlx5-device-uefi/build-rom.sh
python3 scripts/stage-bf3.py
```

The first command builds the pinned ARM64 iPXE option ROM and its provenance.
The second stages BF3 plus the shared module under `build/bf3`, rewriting the
shared-module replacement to `./deps/mlx5`. It refreshes changed files and
removes deleted source inputs. Run it after changing either source module.
The generated directory is ignored by version control.

Use the printed `build/bf3/cmd/bf3` path as the existing stack `devices.NAME.build`
value, relative to that stack's directory. vmctl copies and hashes the complete
staged module, including the shared sources, and selects its embedded SDK.
No stack schema changes are needed. For ordinary Go development, the source
module instead resolves the SDK from `deps/vmctl` and the shared module from
`shared/mlx5`.

The command registration name is `bf3`. Compatibility names such as the
`mlx5-control` guest utility and mlx5 protocol diagnostics remain unchanged.

## Validation

```sh
go -C shared/mlx5 test ./...
go -C devices/bf3 test ./...
python3 scripts/test-stage-bf3.py
python3 scripts/test-source-workspace.py
python3 scripts/test-device-dependencies.py
```

Build the option ROM first so native dual-port and ROM tests run. The BF3
suite includes C-loaded native-device tests for command DMA, firmware readiness,
shared authority, resets, identity, and profiling, plus the harvested model
and management tests. These native tests alone do not establish live forwarding or RDMA support.
The separate Ethernet fixture passed on 2026-11-02 with `dmfs`; see the
[validation report](../../docs/bf3-validation-report.md) for evidence and
limitations. BF3 RDMA remains outstanding; the separate ConnectX-9 model
has a bounded two-host WRITE example documented in its validation report.

See [topology](TOPOLOGY.md) and [firmware control](CONTROL.md) for BF3 behavior.

## Live Ethernet test

After staging the device, use the installed `vm` matching the host daemon:

```sh
go -C devices/bf3 build -o ../../build/bf3-control ./cmd/mlx5-control
bash devices/bf3/tests/ethernet/direct-test.sh build/bf3-control
```

The fixture creates three amd64 KVM guests (host, DPU, and Ethernet peer)
from `library/ubuntu-26.04-amd64:latest`. It installs stock software OVS in
the DPU, selects stock `devlink` firmware-managed steering (`dmfs`),
configures the native representor and uplink, and checks bidirectional
IPv4 ping with 56-, 1472-, and 9188-byte payloads. It removes its stack on exit,
including failure. Its local `.vm.cfg` allows five minutes for image validation.
This verifies BF3 Ethernet behavior; the two-SuperNIC RDMA fixture is separate.

Linux 7.0 can default to hardware steering whose namespace initialization
requires STC actions absent from the inherited model. The Ethernet fixture
explicitly selects `dmfs`; passing it does not qualify full hardware steering.
