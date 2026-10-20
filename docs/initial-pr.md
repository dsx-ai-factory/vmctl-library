<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# PR draft: Copy reusable images, devices, and firmware from core

Target: `NVIDIA-dev/vmctl-library`

This change copies the agreed source assets into their destination repository so adaptation and review can proceed without changing core. Existing core workflows remain available during adoption.

Copied trees:

- `library/nico`
- `library/dpu`
- `library/bmc`
- `devices/mlx5`
- `devices/power_reset_controller`

The import contains 856 source files and fixtures, with a SHA-256 and executable-flag manifest. Recipes, tests, documentation, and licenses remain with their owning assets. Generated images, caches, and ignored inputs are excluded; LICENSE and ignore rules accompany the import.

This is a source snapshot, not a runnable independent release. Original core-relative paths, Go internal imports, and build assumptions remain. The migration plan identifies the required follow-up work. No CI workflow or artifact publication is enabled. The snapshot comes from the current local working tree and is not asserted to match a committed core revision.

Validation: source/destination hashes and executable flags checked for every manifest entry. Shell and Python syntax checks are recorded in `docs/import-validation.md`. VM execution and independent Go builds have not been validated.

Generic ToR/FRR images and tests stay in core alongside DHCP/NAT/PXE and are excluded from this import.
