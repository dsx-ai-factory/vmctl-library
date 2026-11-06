<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Continuous integration

The required CI workflow runs host-safe device and source tests on pull
requests, merge queues, and pushes to `main`. It builds the RShim EFI loader
and the mlx5 ARM64 option ROM from their pinned sources before testing. It
also runs the RShim guest transport tests. These checks do not start VMs or
build library images.

The core source is a separate private repository. Configure the repository
Actions secret `VMCTL_CI_READ_TOKEN` with a read-only GitHub token that can
read both this repository and its pinned `deps/vmctl` repository. The workflow
checks out the recorded submodule commit recursively and does not retain the
token in Git configuration. Rotate the token according to your organization's
credential policy. Pull requests without access to this secret cannot run the
checks.
