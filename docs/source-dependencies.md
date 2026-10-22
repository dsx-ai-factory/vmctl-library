<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Get the sources

Install vmctl first by following the Core
[host setup guide](https://github.com/NVIDIA-dev/vmctl/blob/main/docs/user/installation.md).

Clone this repository with its pinned Core dependencies:

```sh
git clone --recurse-submodules git@github.com:NVIDIA-dev/vmctl-library.git
cd vmctl-library
```

For an existing checkout, initialize its recorded dependency commits:

```sh
git submodule update --init --recursive
```

Core is pinned at `deps/vmctl`. The device Go modules resolve their SDK
dependency through this submodule. After Core's first release, these modules
will switch to tagged Go dependencies.

Follow the selected component or lab's instructions for its required images,
commands, and validation scope. Having the dependency sources present does not
establish that an image builds or that a lab starts successfully.
