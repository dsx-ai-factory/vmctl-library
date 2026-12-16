<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Power/reset controller changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/power_reset_controller/vMAJOR.MINOR.PATCH`.

## [Unreleased]

## [0.1.0] - 2026-12-15

The date is release-note preparation. Publication time is recorded by the tag.

### Compatibility and use

- Build/test Core baseline: `c358830cc9afaa9cdaed0fd4c7c54746df0e3b52`,
  recorded by `deps/vmctl` in this source snapshot. This identifies the tested SDK
  source; it does not claim a broader Core version range or guest acceptance.
- Use the entire `devices/power_reset_controller/v0.1.0` repository snapshot, including its
  shared sources and Core pin. See [device release consumption](../../docs/device-releases.md)
  for checkout/build instructions, runtime requirements and mixing device versions.

### Added

- Host lifecycle observation and managed chip power control through daemon-owned
  handles.
- Chip power-on after host startup or reset, with startup reconciliation and worker
  lifecycle cleanup.

### Known limitations

- This is event-driven power policy; a chip can remain off until the next host start or
  reset.
- This is a source release. Its tag annotation records qualification evidence;
  this entry does not establish guest/runtime compatibility.
