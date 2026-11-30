<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Persistent modeled firmware adapter

This Go module binds the device SDK's `pkg/device/firmware.Store` to BF4 and
ConnectX-9 metadata. It runs filesystem work outside serialized device callbacks.
The independent `devices/mlx5/shared/firmware` package owns register codecs and bounded
MCC/MCDA transfer state; models retain register dispatch and function authority.
BF3 shares the read-only inventory codec and retains its own management policy.

A complete transfer is accepted only when its SHA-256 and size match a configured
catalog manifest. Staging retains and verifies the actual opaque bytes; activation
selects them through the locked durable store before acknowledgement. Neither
operation executes vendor firmware. Failed transfers preserve the prior selection.

Burned metadata follows durable selection. Running metadata changes at attach or
reset after payload verification. A reset generation prevents stale completion
from clearing a newer HCA initialization interval. Empty flash reports version
zero; a configured PSID is a board compatibility identity, not an installed release.

The optional ConnectX-9 `firmware_catalog` device parameter is a JSON array of SDK
manifests, with one full-payload `nic` component per manifest. Its PSID must match
`firmware_psid`; digests, sizes and component versions are validated. At most 16
manifests of at most 64 MiB each are supported. Parameters use the existing device
map; they do not add stack schema fields. A catalog alone stages no payload.

Only the primary management function may own an update controller. Transfers are
sequential 4-byte-aligned MCDA writes, bounded to 128 bytes per register and one
session per controller. Abandoned sessions expire; incomplete transfers, foreign
handles, unrecognized bytes, unsupported operations and timestamp writes fail.
No secure-boot verification, vendor signature authentication, anti-rollback policy,
DMA flash access or arbitrary hardware compatibility is claimed. Catalog metadata
is a trusted software profile and must be established from the actual input image.

Race tests cover wire byte order, transfer bounds, durable reopening, failed-image
selection, stale replies, reset ownership and management-role restrictions. Live
MFT and full Weave qualification are tracked by the consuming example.
