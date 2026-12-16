<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Continuous integration

The required CI workflow runs host-safe device and source tests on pull
requests, merge queues, and pushes to `main`. Main-push concurrency groups
include the commit SHA so a later merge cannot cancel the release candidate's
checks. Superseded PR runs can still be cancelled. It builds the RShim EFI loader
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

The manual [Device release](../.github/workflows/release.yml) workflow validates
an exact source commit, runs race tests, then creates annotated device tags in
that same run. Dispatch it from `main` with:

| Input | Value |
| --- | --- |
| `revision` | Full 40-character post-merge candidate SHA on main |
| `devices` | One device name, comma-separated names, or `all` |
| `version` | SemVer without a leading `v`, for example `0.1.0` or `0.1.0-rc.1` |
| `dry_run` | Defaults to `true`; runs qualification and previews exact annotations without POST requests |

For example, `devices=mlx5,bf4` and `version=0.1.0` request
`devices/mlx5/v0.1.0` and `devices/bf4/v0.1.0`. `all` discovers the top-level
device modules with their own changelogs at the candidate; it excludes nested
support modules. Duplicate/unknown devices and malformed versions are rejected.
Run a dry run first. Set `dry_run=false` only for an explicit publication dispatch
of that tag set. Both modes run the same qualification and publication-plan code.
There is no environment/reviewer approval gate: passing the candidate's tests is
the publication gate after dispatch. Dry run uses a read-only preview job and
makes no tag-object or ref POST requests.

Before expensive tests, the read-only race job checks candidate ancestry, a
verified source commit signature, dated
versioned changelogs with an open Unreleased section, successful ordinary CI
on the exact main commit, active all-tag update/deletion protection without
exclusions or bypass actors, and absence of every requested tag. It prepares
the pinned build assets and runs `go test -race -count=1 ./...` across all nine
devices and supporting modules, plus the shared ConnectX-9 model/function-peer
profile. Ordinary CI and release races use `scripts/run-device-tests.py` from
the checked-out source; the module list is maintained once and the release
uses the candidate's copy. Ordinary PR tests remain non-race.

GitHub redacts bypass actors from ordinary workflow tokens. The checked-in
`tag-protection-verification.json` records the ruleset revision verified with
administrative access. If bypass actors are hidden, the live ruleset ID and
`updated_at` must match that record as a timezone-aware instant; any protection change stops publication
until an authorized administrator verifies and records the new settings.
Visible bypass actors are always checked directly. No admin credential is
passed to the workflow.

With `dry_run=true`, a read-only preview job runs after race tests and prints
the tag plan and exact annotation text. With `dry_run=false`, a separate tag
job has write permission and runs only after race tests succeed.
It uses the trusted workflow source from main, rechecks the whole tag set and
other preconditions, and verifies the candidate equals the race job's actual
checkout SHA. It creates annotated objects and new refs through GitHub's
create-only API, then verifies the published objects and commit targets.
Existing tags are conflicts even when they already point at that commit;
nothing is force-updated or deleted. Concurrent release runs are serialized.
A partial failure preserves created refs and stops; inspect the remote state
before requesting a retry for an explicit remaining set.

Tag annotations and run summaries record the device/version, actual source SHA,
Core pin, build guide and ordinary/race CI evidence. The run's `head_sha` can
identify a newer workflow dispatch source when releasing an older main commit;
use the verified candidate and job summaries as the tested/tagged source identity.

This workflow publishes source tags only. It does not create GitHub Releases,
OCI artifacts or VMs, or establish guest/runtime compatibility. A failed race
suite prevents the tag job from running. Until this workflow is merged into
main, it cannot be dispatched through the normal release flow.

If an older candidate's ordinary CI run was cancelled before unique main-push
groups were introduced, do not reuse another commit's results. Request a rerun
of that exact run, allow it to finish, then retry qualification. A failed or
cancelled candidate remains untaggable until its own checks pass.
