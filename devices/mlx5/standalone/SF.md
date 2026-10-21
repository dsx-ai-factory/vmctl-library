<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Native Ethernet SFs with software OVS

The DPU client exposes 63 native mlx5 subfunctions. The stock kernel driver
creates their auxiliary devices, Ethernet interfaces and representors through
ordinary `devlink` commands. OVS connects the representors using its Linux
software datapath. These SFs do not use veth pairs, fabricated sysfs entries,
CLI replacements, RDMA, or TC hardware offload.

Each SF owns a command queue and firmware resources in a 1 MiB BAR2 window.
The 64 MiB PCI aperture contains 63 usable windows; the last window is inactive.
The firmware reports the exact count through `max_num_sf`, which Linux exposes
as the `max_local_SFs` devlink resource. Receive steering budgets cover every
SF plus the host and uplink representors, using the advertised MSI-X vector
count as the upper bound on possible channels. Logarithmic resource limits
round those budgets up to powers of two.
Completion, send and receive queue budgets also include each representor's
drop queue and the native driver's internal-control queues, so bringing the
entire pool up cannot exhaust a smaller fixed queue limit.
Each SF shares the parent PCI DMA domain and MSI-X vectors.
The device implements allocation, activation, state-change events, MAC/node-GUID
configuration, receive steering and representor packet delivery. Each DPU physical function uses the native model and shares firmware authority
with the primary DPU.

The SF number is a software identifier; 63 is the simultaneous allocation
limit, not the largest SF number. SF allocation and queue state are volatile
HCA resources. DPU OS configuration recreates them after reset. Persistent
firmware mode and identity continue to belong to the logical device's filesystem.

Default SF MAC addresses are consecutive: the parent PF MAC plus `0x8000`
plus the SF allocation-slot index. Addition wraps within the lower 40 bits;
the first byte is retained with the locally administered unicast bits set.
This reserves a range separate from the host PF/VF low-byte addresses and
prevents SF services from sharing the old fallback MAC. Reallocating the same
slot derives the same default, while a MAC explicitly programmed through devlink
survives an SF reset. The software SF number does not determine this default.

## Acceptance workflow

Use the same disposable catalog and matching installed `vm` described in the
[standalone instructions](README.md). Run:

```sh
./devices/mlx5/standalone/sf-test.sh
```

`MLX5_STACK` selects the existing Arm or amd64 stack. `MLX5_OVS_DEB_DIR` can
supply cached Ubuntu packages when the guests lack package-server access.
The workflow owns and removes both VMs and the logical device, including after
failure. It installs OVS in the DPU guest and tests:

- Discovering capacity through `devlink resource show`, allocating all reported SFs through the real driver and rejecting an additional SF.
- Activating all reported native SF Ethernet drivers simultaneously.
- Native auxiliary device registration and MAC configuration through devlink.
- Two native SF netdevs in separate namespaces, connected only through their
  representors in software OVS.
- Bidirectional ping, unfragmented 9216-byte IP packets and 1 MiB TCP echo integrity with connections initiated
  from each side.
- Representor removal stopping traffic, and restoration recovering it.
- SF deletion/recreation followed by the same packet tests, then return to
  legacy mode with no SF auxiliary devices left behind.

The success markers are `MLX5_NATIVE_SF_CAPACITY_PASSED` and
`MLX5_NATIVE_SF_OVS_FORWARDING_RECREATION_PASSED`.

The test DPU is Ethernet-only. It blacklists and unloads `mlx5_ib`, keeping
`mlx5_core` loaded. On the tested kernel, `enable_rdma=false` alone does not
prevent the separate RDMA representor driver from probing. That driver requires
RDMA operations this device does not implement. This configuration belongs in
the dedicated DPU guest, not on a development host with unrelated RDMA devices.
Firmware vport and PPCNT queries expose software packet statistics; physical
wire behavior is not modeled. The acceptance uses actual traffic and TCP payload
integrity rather than treating counters as proof of delivery.

## Command sequence

For a DPU PF at `0000:01:00.0`, after selecting the Ethernet-only guest profile:

```sh
devlink dev eswitch set pci/0000:01:00.0 mode switchdev
devlink port add pci/0000:01:00.0 flavour pcisf pfnum 0 sfnum 1
devlink port show
```

Use the returned port handle to set `hw_addr` and `state active`. Wait for its
native `mlx5_core.sf.N` auxiliary device and devlink registration. Set
`enable_eth=true` with `cmode driverinit`, then reload that auxiliary devlink
device. The kernel creates the SF Ethernet interface beneath the auxiliary
device's `net/` directory. The parent port's `netdev` is its representor; that
is the interface to attach to OVS. The acceptance script discovers these
identifiers rather than assuming the auxiliary index equals the SF number.

For removal, set the port function `state inactive`, wait for the auxiliary
device to disappear, and delete the devlink port. Normal OVS and namespace
configuration is owned by the DPU OS.

## Validation

The acceptance workflow exercises guest-driver and OVS behavior. Run it again
when qualifying a changed device or guest image; Go tests alone do not establish
live SF forwarding or full DPF service acceptance.
