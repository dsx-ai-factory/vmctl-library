<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Source dependency scope

Build recipes fetch pinned external sources on the customer's machine. The
Mokka implementation and production GB200 profile come from the revision in
`devices/nvidia_gpu/guest/mokka/sources.env` and retain Apache-2.0. The tool's
committed `testdata/profile.yaml` is a separate NVIDIA-authored synthetic input.

The [iPXE ROM build](devices/mlx5/cmd/mlx5-device-uefi/README.md) fetches iPXE
revision `6262f1081fe185564e8ec8365a1d23597ec6e6f5` and applies the NVIDIA-authored
`prepare-driver.py` transformation. The repository does not include the iPXE
source archive, upstream source-context patches, or generated ROM. The downloaded
`golan.c` is copyright 2013–2015 Mellanox Technologies Ltd. and GPL-2.0-or-later;
locally transformed source and ROMs retain applicable upstream terms. The MIT
grant for the transformation does not relicense iPXE output.

Source submodules are separate repositories and retain their own license files.
Their paths and licenses are listed in [README.md](README.md#licensing-and-contributions).
