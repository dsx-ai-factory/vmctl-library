---
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
name: cut-library-release
description: Prepare per-asset release changelogs and cut immutable device source path tags in vmctl-library. Use for release preparation, compatibility records, exact-commit qualification, and authorized tag creation.
---

# Cut a library asset release

Read [AGENTS.md](../../../AGENTS.md) and the selected asset's instructions.
The normal flow is one release PR containing the selected assets' versioned
changelogs, merge, qualification of the resulting commit, then annotated path
tags on that exact commit. Include the selected versions in that PR; do not
create an unversioned setup PR followed by a version-only bookkeeping PR.
If the user has not selected versions, ask while drafting locally.

Device tags such as `devices/bf4/v0.1.0` name whole repository snapshots.
They do not require `go get` publication, import-path migrations, independent
shared-library releases or OCI publication. Release race qualification is a
separate read-only gate before tag creation.
Follow the [consumer contract](../../../docs/device-releases.md). Core has its
own `.codex/skills/cut-vmctl-release/SKILL.md` and root `vVERSION` tags.

## Prepare one release PR

1. Identify selected assets, versions, target branch (default main), each
   asset's previous tag or first-release status, and the reviewed source SHA.
   Check the remote for every intended tag before starting. An existing tag
   must be inspected and reported; never replace or move it.
2. Review merged PR descriptions and relevant diffs, plus user-visible direct
   commits, across each asset's release range. For a first release, review its
   history through the proposed source SHA. Include changes to shared code
   and helpers in every affected device changelog. A path-only history of the
   device folder misses changes under shared modules and build tooling.
3. Update each selected asset's CHANGELOG.md with a dated version entry and
   leave an empty Unreleased section above it. Describe user-visible behavior,
   setup, compatibility, migrations and real limitations. Link feature docs
   and relevant PRs. Carry historical qualification SHAs with their results;
   never attribute them to a new candidate. Check current source and CI before
   carrying forward dependency warnings.
4. Record each asset's source tag, the exact `deps/vmctl` SHA at that snapshot,
   and its documented build/staging entrypoint. State which Core binary/SDK
   revision was tested, the tested host/architecture and limits of the evidence.
   A Core release name is useful only if its target matches the tested revision;
   otherwise give the exact SHA and avoid inventing a supported version range.
   All shared code comes from the tagged snapshot. Different device tags may
   select different shared code and Core pins; independently build them from
   separate checkouts. Cross-tag deployments need evidence for their combination
   and common runtime. Equal version numbers do not imply compatibility.
5. Review MIT headers, asset licenses, dependency notices and licensing docs
   together. Keep the release diff to the selected changelogs unless the user
   expands scope. PR checks are pre-merge evidence only. Record the reviewed
   range, intended tags, Core pin, validation and outstanding limits in the PR.
   With the specific required authorizations, open the PR and await its merge.

## Qualify the actual tag target

1. Resolve the release PR's resulting commit on main. This immutable SHA is
   the candidate. Reconcile any intervening source/shared-dependency changes
   with the release notes; if notes need correction, merge that correction
   and restart qualification at its resulting commit.
2. Require successful main-push checks whose `head_sha` equals the candidate,
   including License headers, Device tests, Source workspace and library tests,
   and Redfish adapter tests. PR-head and synthetic merge checks do not qualify
   a squash/merge commit. Do not reuse results solely because trees match.
3. With authorization for the run, dispatch the read-only [Device release
   qualification workflow](../../../.github/workflows/release.yml) from main
   with `revision` set to the exact candidate SHA. Require the Device release
   race tests job to finish successfully, not skipped, before creating tags.
   Check the verified candidate checkout and success summary for the actual
   tested SHA and Core pin. The run's `head_sha` is the workflow dispatch
   source and can differ when qualifying an older main commit. Retain the
   run URL. See [CI coverage](../../../docs/ci.md#release-race-qualification).
4. Use that exact snapshot and its recorded Core pin for any additional build
   or acceptance required by the release's stated support scope. Record source
   and Core SHAs, runtime/SDK identity, commands, platform, results and evidence
   links. Source test coverage does not establish guest/runtime compatibility.
   Preserve documented experimental limits; report missing evidence rather
   than silently promoting a source tag to a runtime-qualified artifact.
   Resource creation remains subject to AGENTS.md. Do not dispatch jobs or
   publish artifacts merely because the user requested source tags.
5. Record final qualification in the tag annotation or release evidence,
   without changing candidate files afterward. A later main commit does not
   invalidate the candidate; never silently retarget the tag to current HEAD.

## Enforce immutable tags and publish

Before creating any release tag, inspect active repository and inherited tag
rulesets. Require an active tag ruleset covering all repository tags (`~ALL`)
that blocks updates and deletions without bypass actors or exclusions. An inactive/evaluate ruleset
or a checked-in JSON proposal is not protection. The [ruleset proposal](assets/device-release-tags.json)
covers all existing and future tags, allowing creation while preventing
replacement and deletion. Applying it changes
repository settings and requires explicit authorization; if protection is
missing, prepare the proposal and stop before creating tags.

Immediately before publishing, query every full remote tag ref again. Resolve
annotated objects through to their commit. If an existing annotated release
tag already has the intended target and release identity, report it as already
present. A lightweight tag, a different target, or conflicting release metadata
is a conflict: stop before creating any of the remaining tags. Never delete,
force-push, move or recreate a published release tag. A correction gets a new
version. Preflight the whole requested set before creating the first tag.

With authorization for the exact tag operations and destination, create
annotated tags at the qualified candidate SHA. Include the asset/version,
source SHA, Core pin, build instructions and qualification evidence in each
annotation. Confirm the protected remote refs and peeled targets after the
write. If a multi-tag publication partially fails, report which tags exist and
preserve them; do not retry writes or roll anything back without authorization.

Source tags alone do not invoke CI or publication. Ordinary CI runs on PRs and
main pushes; release race qualification is manually dispatched before tagging.
Do not infer artifact publication from a tag push.
If artifact publication was explicitly requested, follow the actual supported
workflow, record immutable digests and source identity, and use the default OCI
namespace `nvcr.io/0494871591892252/devtech-core` unless directed otherwise.
