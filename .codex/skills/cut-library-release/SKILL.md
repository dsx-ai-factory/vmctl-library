---
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
name: cut-library-release
description: Prepare per-asset release changelogs and cut immutable device source path tags in vmctl-library. Use for release preparation, compatibility records, exact-commit qualification, and authorized tag creation.
---

# Cut a library asset release

Read [AGENTS.md](../../../AGENTS.md) and the selected asset's instructions.
The normal flow is one release PR containing the selected assets' versioned
changelogs, merge, then one authorized Device release workflow run that
qualifies the resulting commit and creates annotated path tags on it. Include the selected versions in that PR; do not
create an unversioned setup PR followed by a version-only bookkeeping PR.
If the user has not selected versions, ask while drafting locally.

Device tags such as `devices/bf4/v0.1.0` name whole repository snapshots.
They do not require `go get` publication, import-path migrations, independent
shared-library releases or OCI publication. The release workflow qualifies
source and creates tags in the same run, with write access isolated from tests.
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
   leave an empty Unreleased section above it. Identify that date as preparation;
   the tag records publication time. Keep qualification status in tag evidence,
   not permanent "pending" lines in the release entry. Describe user-visible behavior,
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
   Main CI now uses per-SHA concurrency groups. If a historical run was cancelled,
   request authorization to rerun that exact run and wait for its success.
3. Complete any additional acceptance required by the release's stated support
   scope on this candidate before dispatching publication. Record source/Core
   SHAs, runtime/SDK identity, commands, platform and evidence. Source test
   coverage does not establish guest/runtime compatibility. Preserve documented
   experimental limits and report missing evidence. Resource creation remains
   subject to repository and session instructions. Only provision external compute
   or dispatch an allocating workflow with a direct user order naming that resource
   or run; test/fix requests alone do not authorize new resources. A source tag does
   not imply an OCI artifact release.
4. Obtain authorization for the exact Device release workflow run and intended
   tag set. Dispatch [Device release](../../../.github/workflows/release.yml)
   from main with `revision` set to the candidate, `devices` set to the selected
   names (or `all` for all top-level device modules with changelogs), and
   `version` without a leading v. First use the default `dry_run=true`: it performs
   qualification and prints the exact tag/annotation plan without POST requests.
   A real publication dispatch must explicitly use `dry_run=false`; tests gate
   publication, with no environment/reviewer approval step. Never broaden a tag set.
5. Monitor qualification and the selected preview/tag job. The read-only race job verifies main ancestry, versioned
   notes, exact-candidate main CI and tag protection, then runs all device/support
   race tests and the shared ConnectX-9 test profile. The tag job has isolated
   write permission, requires race success, rechecks publication preconditions,
   and creates annotated tags at the race job's verified checkout SHA. The run's
   `head_sha` can instead identify a newer workflow source. Retain its run URL
   and, after real publication, verify every remote tag's annotated object and commit target. See
   [CI coverage](../../../docs/ci.md#release-race-qualification).
6. Keep qualification evidence in tag annotations and run summaries; do not
   change candidate files after testing or silently retarget to current HEAD.

## Enforce immutable tags and publish

Before creating any release tag, inspect active repository and inherited tag
rulesets. Require an active tag ruleset covering all repository tags (`~ALL`)
that blocks updates and deletions without bypass actors or exclusions. An inactive/evaluate ruleset
or a checked-in JSON proposal is not protection. The [ruleset proposal](assets/immutable-tags.json)
covers all existing and future tags, allowing creation while preventing
replacement and deletion. Applying it changes
repository settings and requires explicit authorization; if protection is
missing, prepare the proposal and stop before creating tags. GitHub hides bypass
actors from ordinary workflow tokens. The [admin-verified protection revision](assets/tag-protection-verification.json)
lets the helper verify the same ruleset ID and `updated_at` without an admin
credential. A changed ruleset requires authorized administrative inspection
and an updated verification record before dispatch; never treat hidden bypass
actors as an empty list.

The workflow preflights all requested remote refs before tests and again before
publication, including in dry run. Any existing tag is a conflict, including a lightweight tag or an
annotated tag at the intended commit. Inspect and report it; never move, delete,
force-push or recreate it. A correction gets a new version. Ref creation uses
the create-only API, so a concurrent creation cannot replace an existing tag.

After publication, verify the annotation and target of each tag. A partial
failure preserves created refs and reports them; inspect remote state and
obtain authorization for the explicit remaining set before another run. Do
not retry the original full set or roll back published tags.

Source tags alone do not trigger another CI/publication run. The authorized
manual release workflow runs qualification and previews by default; an explicit
non-dry run creates tags. It does not
publish device packages or GitHub Releases.
If artifact publication was explicitly requested, follow the actual supported
workflow, record immutable digests and source identity, and use the default OCI
namespace `nvcr.io/0494871591892252/devtech-core` unless directed otherwise.

Tag objects are annotated, not individually cryptographically signed. The helper
requires a GitHub-verified signature on the target source commit. Describe this
policy accurately; do not claim signed tags or request new signing keys.
The immutability ruleset restricts update/deletion, not creation. Repository writers
can create refs outside the workflow; do not claim an exclusive workflow identity.
Maintainers retain wrong tags, document supersession and choose a new version.
Do not disable all-tag protection or delete a wrong tag as an automatic cleanup.
