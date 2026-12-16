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

```sh
python3 scripts/stage-weave-device.py mlx5 --core deps/vmctl
vm devices build ./build/mlx5/cmd/mlx5-direct --tag localhost/mlx5:0.1.0
```

| Device | Source to pass to `vm devices build` | Preparation |
| --- | --- | --- |
| mlx5 | `./build/mlx5/cmd/mlx5-direct` | Stage `mlx5` as above |
| BF4 | `./build/bf4/cmd/bf4` | Stage `bf4` with `--core deps/vmctl` |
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
