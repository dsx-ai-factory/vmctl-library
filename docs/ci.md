<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Continuous integration

The required CI workflow runs host-safe device and source tests on pull
requests, merge queues, and pushes to `main`. It builds the RShim EFI loader
and both mlx5 ARM64 option ROM variants from their pinned sources, and
prepares the checksum-pinned FlexIO application library before testing. It
covers all nine device Go modules and the RShim guest transport tests. These checks do not start VMs or
build library images.

Core is a public source dependency. Checkout uses the recorded
submodule commits recursively over HTTPS with the standard read-only
`GITHUB_TOKEN`. No cross-repository personal access token or
`VMCTL_CI_READ_TOKEN` secret is needed, including for fork pull requests.
Credentials are not retained in Git configuration.

The workflow tests the pinned public Core source rather than a moving branch
or an unpinned binary download. A published binary alone does not provide the
SDK and source files required by these checks.
