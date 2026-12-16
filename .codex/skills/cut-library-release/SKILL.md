---
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
name: cut-library-release
description: Prepare asset changelog pull requests and cut independently versioned device, image, or firmware releases in vmctl-library. Use for release preparation or publication, including Go-style path tags.
---

# Cut a library asset release

Read the repository [AGENTS.md](../../../AGENTS.md) and the selected asset's
instructions before working. Preserve the user's Git, public-write, secret,
and resource authorization boundaries. Preparing a release does not authorize
publication, a workflow dispatch, or a tag mutation.

## Prepare the asset changelog

Identify the selected asset, requested version, target branch, previous tag
for that asset, and exact proposed source revision. Default the target branch
to main. If no version is selected, prepare an Unreleased entry and report
that version selection remains open. Do not infer an initial stable version.

Keep CHANGELOG.md in the asset's directory. Use Go-style source path tags such
as `devices/bf4/v0.1.0`. These tags identify independent device source releases;
using this naming convention does not require publication through `go get`.
Versions and previous-tag ranges are independent for each asset. InfiniBand
is currently an entrypoint owned by devices/mlx5, rather than a separate Go
module. Inspect nested modules and shared dependencies separately when they
are part of the requested release scope.

Review merged PRs and user-visible direct commits through the proposed revision,
including relevant shared-dependency changes. For a first release, review the
asset's history through that revision. Record setup requirements, API status,
compatibility, migrations, and known limitations; link to feature documentation
instead of reproducing it. Historical test results must retain their original
revision and must not be presented as candidate qualification.

For a selected version, add its entry below a new Unreleased section. Date a
final release. Keep a changelog-only release PR limited to the selected asset's
CHANGELOG.md unless the user explicitly expands its scope. Record the asset,
previous tag or first-release status, reviewed revision, intended tag, dependency
requirements, and validation evidence in the PR description.

## Check release readiness

Use the device's existing build and staging workflow. Go import-path changes,
removal of local replace directives, and independently published shared-library
modules are not prerequisites for a device source path tag or device artifact
release. Treat DOCA Flow and similar shared libraries as dependencies rather
than additional devices to release.

Only when the user explicitly requests downloadable Go module publication,
check module paths, repository identity, directory layout, and dependency
versions for that separate workflow. Keep any required migration outside the
device changelog PR unless the user requests it.

Review applicable MIT headers, asset license files, dependency notices, and
licensing documentation together. Preserve separately licensed external source
and its provenance. Do not change upstream headers to resolve a mismatch.

Qualify the exact candidate with the asset's documented build and acceptance
workflow and a compatible Core SDK. For images, build changed parents before
children. Report missing evidence and unavailable prerequisites. Resource
creation and external acceptance runs remain subject to repository permissions.

## Tag and publish

After the changelog PR merges, reconcile its resulting commit and reviewed
range, and use the qualified merge revision as the proposed tag target. Read
the actual publishing workflow before proposing a tag push or dispatch; do
not assume path tags trigger publication or that a workflow exists.

With authorization for the specific action and destination, create the
annotated asset path tag and publish using the repository's supported flow.
Use the default OCI namespace nvcr.io/0494871591892252/devtech-core unless the
user specifies another destination. Source path tags and OCI artifact tags
are separate identifiers; record their relationship and immutable digests.
Verify the published asset identity and retained validation evidence. Stop on
a failed publication; replacement tags, retries, and additional publication
require their own authorization.

Core is a separate repository at deps/vmctl. For Core releases, use its
.codex/skills/cut-vmctl-release/SKILL.md and release checklist when available.
Core uses root vMAJOR.MINOR.PATCH tags; do not prefix them with deps/vmctl.
