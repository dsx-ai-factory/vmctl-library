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

## Release race qualification

The manual [Device release qualification](../.github/workflows/release.yml)
workflow runs before source release tags are created. Dispatch it from `main`
with `revision` set to the full 40-character post-merge candidate SHA. It
rejects branch/tag names, commits outside main's history, and dispatches from
other branches. It checks out that exact candidate and its pinned Core source,
prepares the same device build assets as ordinary CI, then runs
`go test -race -count=1 ./...` for all nine devices and their supporting Go
modules. It also runs the shared model and function-peer tests with the
`connectx9` test profile. Ordinary PR CI does not run the race detector.

The run's success summary records the source SHA actually tested, Core pin,
Go version and platform. When qualifying an older main commit, the workflow
run's `head_sha` identifies the workflow dispatch source and can differ from
the candidate. Verify the candidate-checkout step and success summary rather
than treating that metadata as the tested device source SHA.

A successful, non-skipped race job is required alongside successful ordinary
CI on the exact candidate before tagging. This read-only workflow creates no
tags, releases, VMs or OCI artifacts. Launch it only with authorization for
that workflow run. Keep its run link with the release qualification evidence.
