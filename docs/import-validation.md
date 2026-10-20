<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Import validation

- Verified all 856 copied files against their source and manifest SHA-256 hashes.
- Verified executable flags for all copied files.
- Confirmed the selected core source files remained unchanged during copying.
- Checked 215 shell scripts with `bash -n` and parsed 59 Python files without executing them.
- Did not build Go modules, build images, run VMs, or publish artifacts. Core-relative dependencies remain unresolved.
- Existing documentation may retain links into the original core tree; fixing those links accompanies dependency adaptation.

All checked shell and Python files passed syntax validation.

Removed 14 ToR source files from the destination copy after confirming their hashes match the unchanged core originals. Revalidated all remaining manifest entries and syntax checks.
