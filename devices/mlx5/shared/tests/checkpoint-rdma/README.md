<!-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved. -->
<!-- SPDX-License-Identifier: MIT -->
# Live RDMA checkpoint acceptance

Run in a disposable nested KVM host with the compatible Core checkout client
in PATH and an explicit VM_STATE_DIR. Follow Core's deploy-vmctl-vm skill while
its frozen VF factory/native migration companions remain unmerged. Reserve
4 inner CPUs and 4 GiB RAM, plus the outer host's required margin.

Stage/build the CX9 library device package with scripts/stage-weave-device.py,
tagged localhost/connectx9:checkpoint. Import
library/ubuntu-26.04-amd64:latest. The guests need package repository egress.

```sh
VM_CHECKPOINT_TEST_OUTPUT=/private/new-rdma-evidence bash test.sh
VM_CHECKPOINT_TEST_STACK="$PWD/faults.yaml" \
  VM_CHECKPOINT_TEST_OUTPUT=/private/new-loss-evidence bash test.sh
```

Each run starts two Linux guests and stock perftest's continuous RC writes.
It verifies destination bytes and continuing completions before capture and after
explicit source resume. After teardown/restore it stops the restored perftest
processes, clears both transfer buffers, and creates fresh RDMA connections.
New completions and destination bytes must prove successful transfers. Boot IDs
and a RAM marker must survive. The fault variant adds the existing deterministic wire loss,
reorder and duplication injector; RC must recover from those network faults.
Native capture does not promise active RDMA connection continuity. An outstanding
unacknowledged send restores with transport-retry-exceeded (0x15), followed by
flushed work on the errored QP. The native-adapter regression checks those exact
completions, bounded retirement, source preservation and absence of payload replay.
The live fixture does not require a particular error from the old process because
capture timing need not leave a send outstanding; it retains those logs as evidence.

Full-serializer model tests separately force an in-flight send chain, receive
holes, retry cursors, completion backpressure, UD and SF state across restore.
Those tests exercise a different policy and do not qualify native continuity.
DPA/PCC execution state requires the separate DPA/PCC checkpoint changes (#66).
BF4 and CX9 profiles are covered by model round trips; this live fixture uses CX9.

The test always removes its stack. The caller owns the evidence directory,
including its private guest RAM/disk snapshot, and must remove it afterward.

The optional `pcc.yaml` variant enables the PCC responder and the pinned external
DPA library. Generate an explicit emulator probe and pass its path to the test:

```sh
go run probe.go /private/pcc-probe.bin
VM_CHECKPOINT_TEST_STACK="$PWD/pcc.yaml" \
  VM_CHECKPOINT_PCC_PROBE=/private/pcc-probe.bin \
  VM_CHECKPOINT_TEST_OUTPUT=/private/new-pcc-evidence bash test.sh
```

This variant sends a valid probe before capture and checks that the execution
payload contains the allocated responder. Model regressions separately retain
pending replies, original receive timestamps, queue ownership and timeout
budgets using the full serializer. Native capture discards pending PCC replies.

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
