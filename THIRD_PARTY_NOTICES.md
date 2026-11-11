<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Third-party source notices

The following embedded source retains its upstream license:

| Component | Embedded file | Source revision | License |
| --- | --- | --- | --- |
| NVIDIA k8s-test-infra / Mokka GB200 profile | `devices/nvidia_gpu/tool/testdata/gb200.yaml` | [1e8779dcdaf63693d6edf9f9a3de701eac33ca81](https://github.com/NVIDIA/k8s-test-infra/tree/1e8779dcdaf63693d6edf9f9a3de701eac33ca81) | [Apache-2.0](third_party/k8s-test-infra/LICENSE) |

The fixture is byte-identical to its pinned upstream source. The full upstream
license is preserved at the linked path. No root NOTICE file exists at that
upstream revision.

## iPXE driver patch

The [golan driver patch](devices/mlx5/cmd/mlx5-device-uefi/patches/0001-golan-preserve-probed-driver.patch)
contains context and removed lines from [iPXE golan.c at revision
6262f1081fe185564e8ec8365a1d23597ec6e6f5](https://github.com/ipxe/ipxe/blob/6262f1081fe185564e8ec8365a1d23597ec6e6f5/src/drivers/infiniband/golan.c).
That upstream file is copyright 2013–2015 Mellanox Technologies Ltd. and is
licensed under GPL-2.0-or-later. The complete [GPL version 2 text](devices/mlx5/cmd/mlx5-device-uefi/patches/COPYING.GPL-2.0)
accompanies the patch; the option to use a later GPL version is preserved.
See the [patch notice](devices/mlx5/cmd/mlx5-device-uefi/patches/README.md) for
attribution and scope.
NVIDIA-authored additions in the patch are offered under the [MIT license](LICENSE).

The build downloads the pinned iPXE source and applies the patch locally. The
source archive and generated ROM are not included in this repository.

Source submodules are separate repositories. Their paths, sources, and licenses
are listed in [README.md](README.md#licensing-and-contributions); each populated
submodule retains its own license file.
