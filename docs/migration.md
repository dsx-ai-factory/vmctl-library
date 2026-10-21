<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Migration plan

## Constraint

Do not modify or remove assets in core during adoption. This migration starts as copies with explicit ownership and compatibility documentation. Removal from core is a separate future change after users migrate.

## Proposed review sequence

1. **Establish ownership and migration gates (documented here).** Add repository purpose, source inventory, dependency findings, and review sequence. The initial copy includes implementation assets for review; their independent execution gates remain open.
2. **Import device implementations.** Copy mlx5 and power/reset controller sources, device-specific firmware, tests, and development stacks. Preserve licenses and attribution; record the exact source revision and any local changes at import time. Replace checkout-relative module dependencies with a verified core release. Adapt direct core-internal imports inside this repository without editing core. Validate SDK compatibility before claiming independent builds.
3. **Import BMC appliances.** Copy recipes, owned build inputs, tests, and necessary publication/test tooling. Consume pinned core base images. Keep site BGP configuration in examples. Stage all inputs inside each recipe's `build/` directory.
4. **Import DPU and NICo appliances.** Include source pins, guest helper sources, shims, architecture variants, and acceptance tests. Resolve shared installer-media and OVS adapter ownership. Separate reusable NICo lab payloads from example-specific configuration. Build image-owned binaries inside recipes after cache lookup.
5. **Enable supported consumption.** Validate builds, boot contracts, device packaging, and example compatibility against recorded core versions; document immutable artifact references and local development overrides. Publication requires separate explicit authorization.

Split any step further if it is too large to review. A compatibility workaround must live here, be documented and tested, and must not silently change the published device ABI.

## Dependency findings from the current checkout

- `devices/mlx5/go.mod` and `devices/power_reset_controller/go.mod` replace core with `../..`. Updating their module paths alone is insufficient.
- Device code directly imports core `internal/diagnostic`; mlx5 guest code imports `internal/clients/dpuovs`; some tests import `internal/domain` or `internal/subprocess`. Independent modules cannot retain these direct imports.
- Core's public device packages themselves use core internals. That is legal within the core module; it does not justify copying the whole SDK or relocating the entire runtime here.
- DPU helpers use `internal/installermedia` and diagnostics. The DPU input staging script also consumes the mlx5 guest backend.
- `tools/builder` has a checkout-relative core replacement and imports core internals. Keep core untouched: first evaluate its existing installed interface against an external catalog. If insufficient, add independently owned tooling here rather than assume a core change is available.
- The current planner/catalog, Just recipes, shell validation scripts, and library CI assume a single source tree. Shared tooling needs explicit ownership; do not blindly copy the root CI workflow.
- NICo lab layers contain example-facing scripts. Classify each before import; avoid a library dependency on examples.

## Acceptance gates for implementation changes

- Clean checkout builds/tests without sibling repositories or absolute developer paths.
- Core dependency versions and imported source provenance are recorded, not guessed.
- Device package builds use the supported SDK and preserve ABI behavior; device tests follow their implementation.
- Recipe inputs are self-contained. No generated disks, private state, credentials, build outputs, or fetched source trees enter the import.
- Base images are explicit immutable dependencies; changed parents are built before children. Respect normal caches.
- Image acceptance covers boot, readiness, runtime configuration, and cleanup on supported architectures.
- Installed `vm` must match its host daemon. Tests requiring unpublished core behavior use the existing disposable outer-VM workflow; no core edits are part of these changes.
- Existing core commands and artifacts remain available throughout adoption.

## Release ownership during coexistence

Initially retain core's existing publication ownership. Do not allow two repositories to publish competing `latest` tags. Before transferring publication, record the producing repository and version for each artifact, validate downstream consumers, and obtain authorization for that publication change. No automatic cross-repository triggers or public writes are enabled by this plan.

## Initial copy versus subsequent adaptation

This PR copies the selected source trees without changing their behavior. The sequence above describes follow-up adaptation and validation, not work claimed complete by this import. Core paths and internal-package imports remain unresolved. No root core module, base OS images, core bootstrap services, core CI, or core build tooling is copied. Core is unchanged.

The complete NICo lab image trees are retained in this first copy to preserve their source context. Separating reusable payloads from example-only configuration remains follow-up work. The core catalog and library runner are not copied as runnable tooling: they reference assets and core commands outside this scope. Image-owned tests are included.

## Core ToR ownership

Generic ToR images, FRR configuration, and their tests remain in core under `library/network/tor/`, alongside DHCP, NAT, and PXE. They are excluded from this import. Site-specific fabric policy and vendor-specific switch deployments remain with their owning examples. Consumers should use core-published ToR artifacts; core requires no file changes for this ownership decision.

## Native DPU consolidation

The complete shared native runtime now belongs to `library/dpu`: vendor driver/MFT, DOCA OVS, Kubernetes/containerd prerequisites, switchdev/network setup, Scout, firmware helpers, and the deployment bootstrap implementation. The NVUE/Flint shims, software backend/OVS copy, packet-DMA module, Podman, and old launcher units are no longer built or installed. Native HBN still owns its real NVUE configuration.

NICo-local and DPF now use thin child recipes for site defaults, the first-boot hook, and debug policy. They check the `native-v1` parent marker and no longer remove/reinstall runtime packages. Rebuild the parent first, then consumers. Core and deployed VMs are unchanged.

NICo-local's RDMA namespace setup and IPv6-capable firmware status service supersede the older DPF copies. Existing guest service names are retained. The shared installer/driver and Go staging migration dependencies are not bypassed; a full standalone VM build remains unqualified. See `library/dpu/README.md` for the contract and test entry point.

## Source-submodule adoption

The interim acceptance gate is now a recursive clone that builds and tests
without manually arranged sibling repositories. See [source dependencies](source-dependencies.md).
Earlier published-artifact requirements describe the eventual CD model, not a
prerequisite for this phase. The source workspace supplies pinned dependencies
without changing core. Live builds and deployment acceptance remain required.
