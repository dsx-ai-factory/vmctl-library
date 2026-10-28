<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# GPU fabric link protocol

Each simulated GPU has its own link to the simulated NVLink switch tray
(`library/nvswitch`), as each GB200 GPU has its own NVLinks. On real hardware
the fabric manager programs the GPU over NVLink, and the GPU learns its fabric
state, NVLink domain and clique from the fabric. NVML then reports them as
`GpuFabricInfo`. Over this link the switch tells each GPU the same three
things:

- the **fabric state**;
- the **cluster UUID**, the NVLink domain UUID;
- the **clique ID**, the NMX-C partition the GPU is in.

The host OS never asks the switch.

## Frames

Ethernet frames with EtherType `0x88B5` (IEEE local experimental). The
destination is broadcast, since every link is point-to-point. Payload fields
are big-endian, and every payload is 46 bytes, the Ethernet minimum, with
zero padding.

| Offset | Size | Field |
| --- | --- | --- |
| 0 | 4 | magic `NVFB` |
| 4 | 1 | version, `1` |
| 5 | 1 | kind: `1` hello, `2` state |
| 6 | 2 | reserved, zero |
| 8 | 8 | the GPU's fabric GUID |

A **hello** (kind 1) goes from GPU to switch and has no further fields. The
GPU sends one when it attaches, after a reset, and then periodically until it
has received a state.

A **state** (kind 2) goes from switch to GPU:

| Offset | Size | Field |
| --- | --- | --- |
| 16 | 4 | sequence number, incremented by the switch for each state it sends |
| 20 | 1 | fabric state, as NVML numbers it: `1` not started, `2` in progress, `3` completed |
| 21 | 3 | reserved, zero |
| 24 | 4 | clique ID |
| 28 | 16 | cluster UUID |
| 44 | 2 | padding, zero |

## Behaviour

The switch sends each GPU its state:

- whenever NMX-C partitions change: create, delete, and adding or removing
  GPUs;
- in answer to a hello;
- every 10 seconds.

The rules:

- **A GPU in a partition:** state `completed`, cluster UUID the switch's
  NVLink domain UUID, and clique ID the partition's ID. NICo's tray-default
  partitions count.
- **A GPU in no partition:** state `not started`, clique ID 0 and the nil
  cluster UUID.

The GPU accepts only state frames carrying its own fabric GUID, so a
mis-cabled link is ignored rather than trusted. Each accepted state that
differs from the current one increments the GPU's fabric generation (see
`README.md`).
