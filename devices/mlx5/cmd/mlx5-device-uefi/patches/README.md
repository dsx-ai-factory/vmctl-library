<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# iPXE golan patch licensing

`0001-golan-preserve-probed-driver.patch` contains context and removed lines from
[iPXE `src/drivers/infiniband/golan.c` at revision
6262f1081fe185564e8ec8365a1d23597ec6e6f5](https://github.com/ipxe/ipxe/blob/6262f1081fe185564e8ec8365a1d23597ec6e6f5/src/drivers/infiniband/golan.c).
That upstream material is Copyright (C) 2013–2015 Mellanox Technologies Ltd.
and licensed under GPL-2.0-or-later. The complete GPL version 2 text accompanies
the patch in [COPYING.GPL-2.0](COPYING.GPL-2.0); the upstream option to use a later
GPL version is preserved. The upstream repository's root `COPYING` is a licensing
summary, not the complete GPL text.

NVIDIA-authored additions are offered under the repository's [MIT license](../../../../../LICENSE).
That license does not replace the GPL terms on the included upstream material
or relicense the patched iPXE build. Keep this notice and the GPL text with the
distributed patch material.

The build fetches and patches iPXE locally. The upstream source archive and
generated ROM are outside this source-only release.
