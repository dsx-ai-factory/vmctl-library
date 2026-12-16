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

## Capture and encoding boundary

The native BF4/CX9 checkpoint follows three phases: gate callbacks and join
workers; capture the reviewed guest programming and DPA graph into owned data;
encode that captured data. `checkpoint.CapturedNIC` and `model.CapturedState`
contain no live model, worker, DMA or transport capability. Encoding never
re-enters live readiness validation or a DPA execution gate. The machine stays
paused until the coordinator finishes capturing the complete RAM/device state.

The generated checkpoint structs are the persistence schema. Add each new
live field to `checkpoint_fields.json` or give it an explicit runtime-only
reason in `checkpoint_omitted.json`, then regenerate the codecs with
`model/tools/checkpointgen/foreign.py` followed by `generate.py`. Generated
purity tests also inspect every saved data type, including nil fields and empty
containers. `checkpointdata` rejects callbacks, interfaces, locks, atomics,
unsafe pointers and custom encoding hooks; it copies all selected mutable data.
It never discovers which live model fields to save through reflection.

Ownership tests resume, mutate and destroy the source before encoding the same
capture again. The staged PCC regression needs no public SDK fixture and runs
under both BF4 and `connectx9` build profiles. Configuration captures retain DPA
memory and guest-visible programming while discarding queued network payloads.

## Prerequisites and scope

Use a composed workspace containing the model, native lifecycle, and DPA/PCC
checkpoint changes (#64, #65, and #66). The multiport fixture additionally
requires the coordinated multiport checkpoint slice. Core must include
NVIDIA/vmctl#341 (frozen VF restore); the integration slice pins merged Core revision
`c4d5b5e056f71574a6a291009d401e9a94e10236` containing that support.
Updating the source pin does not update an installed daemon. Use the client matching
the disposable test daemon.

These scripts contain fixed test stack names. Run them only in an isolated,
disposable catalog with no existing test stacks. Validation of this extracted
slice covers script syntax and local test helpers; it does not claim a new
live-guest acceptance run.
