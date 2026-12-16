<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Get the sources

Install vmctl first by following the vmctl
[host setup guide](https://github.com/NVIDIA-dev/vmctl/blob/main/docs/user/installation.md).

Clone [library](https://github.com/NVIDIA-dev/vmctl-library) with its pinned vmctl dependencies:

```sh
git clone --recurse-submodules git@github.com:NVIDIA-dev/vmctl-library.git
cd vmctl-library
```

For an existing checkout, initialize its recorded dependency commits:

```sh
git submodule update --init --recursive
```

vmctl is pinned at `deps/vmctl`. The device Go modules resolve their SDK
dependency through this submodule. The mlx5 device and shared `docaflow` library
each have their own Go module; mlx5 uses a local replacement for `./docaflow`.
The library is temporarily nested under `devices/mlx5` because the native builder
does not stage external local replacements. See the [library documentation](../devices/mlx5/docaflow/README.md).
Device source releases use independent path tags. Follow the
[device release consumer contract](device-releases.md) for the exact Core pin,
build/staging commands and rules for combining devices from different snapshots.

Follow the selected component or lab's instructions for its required images,
commands, and validation scope. Having the dependency sources present does not
establish that an image builds or that a lab starts successfully.
