<!-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. -->
<!-- SPDX-License-Identifier: MIT -->
# Multiport and tenant SF checkpoint acceptance

Use a disposable nested KVM host with the compatible Core under test installed
in PATH and selected through `VM_STATE_DIR`. This feature needs the Core frozen
VF factory and native frontend migration changes; follow Core's
`deploy-vmctl-vm` skill while those changes are unmerged.

Build BF4 and CX9 from this library using `scripts/stage-weave-device.py` and
`vm devices build`, tagged `localhost/bf4:checkpoint` and
`localhost/connectx9:checkpoint`. Import `library/ubuntu-26.04-amd64:latest`.
Reserve 4 guest CPUs and 4 GiB guest RAM plus the outer host's overhead.

```sh
VM_CHECKPOINT_TEST_OUTPUT=/private/new-checkpoint-evidence \
  bash devices/mlx5/shared/tests/checkpoint/test.sh
```

The fixture attaches both BF4 DPU ports and all four CX9 ECPF planes. It sets
DMFS and switchdev on all functions before enabling `esw_multiport`, then
creates one tenant SF on every function. Acceptance requires an unchanged
boot ID, a RAM marker, the original six SF identities and netdev indices,
and creation of six additional SFs after restore. Model regressions separately
verify restored shared-FDB packet forwarding and stale-session rejection.

The script always removes its stack. The caller owns the private evidence
directory, including its RAM/disk checkpoint, and must remove it afterward.
This test does not qualify the complete Nico orchestration or tenant workload.
