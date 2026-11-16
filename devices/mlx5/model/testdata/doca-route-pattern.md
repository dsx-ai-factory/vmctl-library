<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# DOCA routing pattern fixture

`doca-route-pattern.bin` is a 560-byte CREATE_GENERAL_OBJECT / MODIFY_HDR_PATTERN
request captured on 2026-11-04 from DOCA Flow 3.4.0112, using a direct SDK
qualification routing pipe. The capture predates removal of the standalone
SDK runtime image. Its source is retained at
[`b678c92:flow.c`](https://github.com/NVIDIA/vmctl-library/blob/b678c92cf4a81e492b187df3d5171192471b0463/library/mlx5-doca/build/qualification/flow.c).
The model returned
status 3 before the routing-action implementation. The regression test replaces
only the session UID before submitting this request through the command path.

The five immutable operations are DMAC low/high SET, SMAC low/high SET, and
IPv4 TTL ADD. Their operands arrive separately through the ARG queue; they are
not embedded in this pattern. The queued regression supplies those operands
and verifies delivery, unchanged source storage, rewritten Ethernet bytes,
TTL decrement, and IPv4 checksum delta.

Field IDs and opcode definitions agree with the upstream
[DPDK mlx5 PRM definitions](https://mails.dpdk.org/archives/dev/2020-January/155938.html).
The captured request has no packet payload, credentials, or guest memory.
