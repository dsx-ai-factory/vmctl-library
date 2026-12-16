<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Consume device source releases

A tag such as `devices/mlx5/v0.1.0` selects a whole vmctl-library commit. The
prefix identifies the device being released; it does not filter the repository
or publish an installable Go module. Use the source and dependency pins from
that snapshot together. These instructions apply once the tag is published.

## Check out and build one device

For example, after the mlx5 tag is available:

```sh
git clone --branch devices/mlx5/v0.1.0 --recurse-submodules \
  https://github.com/dsx-ai-factory/vmctl-library.git vmctl-library-mlx5-0.1.0
cd vmctl-library-mlx5-0.1.0
```

The checkout is detached at the tag. Preserve its commit ID and the recorded
Core submodule revision with the resulting device package. Install a `vm`
client and daemon built from the recorded Core revision, with matching native
runtime/device-build dependencies. Follow Core's installation instructions;
`vm version --format json` reports binary source identity. Device builds use
the installed runtime's embedded SDK, so a correctly pinned source checkout
alone is insufficient if the installed SDK comes from another Core revision.
The host's client and daemon must match before real VM operations.

For the 0.1.0 preparation, the Core build/test baseline is
`c358830cc9afaa9cdaed0fd4c7c54746df0e3b52`. That commit includes the firmware
package, native BAR64, I²C responder and Arm platform APIs used by the devices.
It is one commit after Core `v0.1.0-alpha.2`; that release label does not identify
the exact tested SDK pin. No older-version minimum or broad compatibility range
has been established. This is a source build/test baseline, not evidence of
end-to-end guest acceptance. Release qualification must record the actual
runtime/SDK SHA and tested configurations separately.

Build the selected device from the tagged checkout with the installed,
matching `vm`. The three NIC frontends use staging to include their shared
modules in the module-scoped package input:

Generate the option ROM before staging: staging copies the generated shared tree.

```sh
bash devices/mlx5/cmd/mlx5-device-uefi/build-rom.sh 15b3a2dc
python3 scripts/stage-weave-device.py mlx5 --core deps/vmctl
vm devices build ./build/mlx5/cmd/mlx5-direct --tag localhost/mlx5:0.1.0
```

| Device | Source to pass to `vm devices build` | Preparation |
| --- | --- | --- |
| mlx5 | `./build/mlx5/cmd/mlx5-direct` | Generate ROM `15b3a2dc`, then stage `mlx5` as above |
| BF4 | `./build/bf4/cmd/bf4` | Run `bash devices/mlx5/cmd/mlx5-device-uefi/build-rom.sh 15b3a2df`, then stage `bf4` with `--core deps/vmctl` |
| ConnectX-9 | `./build/connectx9/cmd/connectx9` | Stage `connectx9` with `--core deps/vmctl` |
| RShim | `./devices/rshim` | Build the ARM64 loader per its README |
| NVIDIA GPU | `./devices/nvidia_gpu` | Follow the device README, including guest driver setup |
| Power/reset controller | `./devices/power_reset_controller` | Follow the device README |
| Board power controller | `./devices/board_power_controller` | Follow the device README |
| BlueField FRU | `./devices/bluefield-fru` | Follow the device README and I²C placement requirements |
| BlueField MCTP | `./devices/bluefield-mctp` | Follow the device README and Arm runtime requirements |

BF4/CX9 staging prepares their checksum-pinned external FlexIO library. mlx5
option ROMs and the RShim loader have separate preparation steps documented
in their device guides. Preserve upstream licenses in generated packages.
The local package tag passed with `--tag` is separate from the repository tag;
this build command does not publish an OCI artifact. Bind the resulting local
package using the existing device/stack workflow in its README.

## Use devices from different tags

All initial 0.1.0 device tags target one source commit, so one checkout supplies
all of them. A later main commit does not preserve the identity of earlier tags:
building everything from it produces a new source set. Qualify that set on its
own exact SHA/Core/runtime; being newer than all desired tags is not evidence of
compatibility. No repository-wide compatibility-set tag is implied by the device
tags. A separately requested set release would need its own recorded device
versions, source SHA and combination evidence.


Each snapshot supplies its own `devices/mlx5/shared`, `devices/mlx5/docaflow`,
other build inputs, and Core pin. Build different tagged snapshots in separate
checkouts. Copying device directories into another tag's tree silently changes
their shared code and is a new, unqualified source combination.

Different source snapshots can produce independent device packages, but that
alone does not establish that they work together. A deployment mixing them
needs qualification of the exact package set on one compatible Core runtime,
including peer protocols, SDK/native ABI, checkpoint formats and guest
configuration. Equal device version numbers do not imply equal shared sources.
Record each device source tag and commit, its Core pin, resulting package
digest, and the common runtime revision in the combination's evidence. If no
such evidence exists, compatibility of that mix is unknown.

## Tag and evidence identity

Device release tags are annotated and immutable. The annotation records the
exact post-merge source SHA, Core pin, build instructions and qualification
links for that target. The manual [Device release workflow](ci.md#release-race-qualification)
requires successful ordinary CI and race tests for the exact candidate, then
creates the requested tags in the same run. PR-head results do not qualify a
different merge SHA.
A correction receives a new version; published tags are never moved or deleted.
The repository protects all existing and future tags against updates and
deletions, with no exclusions or bypass actors. New tag creation is allowed.
Verify that this repository-wide protection is active before creating a release tag.

## Versioning policy

Device versions advance independently. During 0.x development, use a minor
bump for deliberate guest-visible incompatibilities, changed defaults requiring
migration, or incompatible checkpoint/persistent-state formats. A patch bump is
for compatible fixes and documentation; correctness fixes that reject previously
accepted invalid behavior must be called out. If a fix breaks previously supported
state restore or guest behavior, use a minor bump and document the migration.
No cross-revision checkpoint compatibility is implied unless explicitly tested.
At 1.x, incompatible supported interfaces or state formats require a major bump.

Changelog dates record preparation of release notes. Publication date/time is
the annotated tag's creation timestamp; qualification evidence lives in the tag
annotation and workflow run so dated notes need not be rewritten after testing.

## Tag authority and corrections

The workflow emits annotated tags without a separate tag signature. It requires
a source commit whose signature GitHub verifies, main-push CI and release race
success, and records those identities and evidence in each annotation. This is
an explicit source-identity policy, not a claim that annotation text is signed.

There is no reviewer/environment approval gate: successful tests gate publication
after an explicit dispatch. The update/deletion ruleset does not restrict creation;
repository writers can create tags outside the workflow. That path is unsupported
for device releases. Maintainers retain any wrongly created immutable tag, document
it as superseded, and publish a corrected new version. They must not reuse the tag
name or disable all-tag protection to hide the mistake. Restricting creation to a
dedicated automation identity would be a separate repository/authentication change.

## Device changelogs

- [bf4](../devices/bf4/CHANGELOG.md)
- [connectx9](../devices/connectx9/CHANGELOG.md)
- [mlx5](../devices/mlx5/CHANGELOG.md)
- [rshim](../devices/rshim/CHANGELOG.md)
- [nvidia_gpu](../devices/nvidia_gpu/CHANGELOG.md)
- [power_reset_controller](../devices/power_reset_controller/CHANGELOG.md)
- [board_power_controller](../devices/board_power_controller/CHANGELOG.md)
- [bluefield-fru](../devices/bluefield-fru/CHANGELOG.md)
- [bluefield-mctp](../devices/bluefield-mctp/CHANGELOG.md)
