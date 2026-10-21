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

## DPU NVUE removal validation

The new `python3 library/dpu/tests/nvue-free/test.py` regression suite failed before the change and passes afterward (two tests). It runs the guest helper build script with a fixture compiler helper, verifies the five remaining output binaries and CGO selection, and checks that the recipe/provisioner no longer packages shim-dependent services. All DPU Python and shell files pass syntax checks. The manifest retains original hashes and marks 13 removed and 10 modified source files.

Full source-staging tests require the core staging scripts and Go dependency tree, which are not present in this extracted repository. No image was built or booted. Downstream removal scripts still need compatibility changes before consuming the rebuilt parent.

## Native runtime consolidation

The source-staging test now executes the hook against a fixture provider and verifies exactly the three native helper packages, removal of obsolete cached binaries/driver inputs, and a self-contained recipe context. Native packaging and deployment tests execute in isolated fake guest filesystems; switchdev, OVS, Scout, GRO, CNI, containerd, AppArmor, RDMA, and kubelet tests use fixtures/mocks. New parent/child packaging regressions fail against the pre-consolidation source snapshot. HCL syntax parsing passes for the parent and both child recipes; 27 library DPU shell scripts and 9 Python files pass syntax checks.

The native runtime is not VM-qualified. Core source staging/Go dependency migration remains unresolved; no image build, boot, or artifact publication is claimed. Earlier sections record intermediate source-copy/NVUE-only checks and are superseded by the native-runtime contract.

Final `bash library/dpu/test.sh` completed successfully (exit 0), including all moved runtime tests and the new packaging/deployment regressions.
