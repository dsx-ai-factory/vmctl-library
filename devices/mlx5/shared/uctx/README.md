<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Context decoding

BF3, BF4 and CX9 share bounded CREATE_UCTX and DESTROY_UCTX decoding. Models
retain UID allocation, ownership, revocation and command dispatch. BF3 retains
its existing capabilities; BF4/CX9 board managers can opt into tools-resource
contexts. Managed host and SF profiles do not advertise that capability.

Tools contexts can reach supported capability, adapter and register commands.
They cannot allocate data-plane resources; existing register policy still checks
management authority and supported payloads. Ordinary DEVX contexts gain no
management-register access. Destroy and model reset revoke the allocated UID.

The layout and kernel use are grounded in Linux's
[mlx5 fwctl driver](https://github.com/torvalds/linux/blob/master/drivers/fwctl/mlx5/main.c)
and [mlx5 interface definitions](https://github.com/torvalds/linux/blob/master/include/linux/mlx5/mlx5_ifc.h).
Live BF4/CX9 kernel probes exercised actual character devices with unchanged MFT,
including 66 sequential opens and closes against a 63-slot context pool.
