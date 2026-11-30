<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Device-process memory

`Space` supplies private backing memory for a future software DPA process.
It implements `dma.Memory` and adds instruction-fetch permission checks.
The caller supplies byte and mapping limits, authorizes access, and owns the
process lifetime. Mapping copies initial bytes and zero-fills the remainder;
no caller-owned buffer is retained or exposed.

An access must fit entirely within one mapping. Cross-mapping accesses fail
without partial writes or read-buffer changes, even when mappings are adjacent.
Mappings cannot overlap or wrap the address space. Unmap releases the exact
mapping and clears its storage. Close clears every mapping and permanently
invalidates the address space so stale process references cannot access a
replacement process. All operations serialize safely against teardown.

`Processes` owns these spaces and checks the model-supplied owner on every
access. It enforces a fixed per-process budget within a total live-resource
budget, revokes a context's resources through `DestroyOwner`, and revokes all
resources through `Reset`. Software handles increase monotonically across
reset and are never reused. Keep the manager instance across reloads; models
must separately map firmware object IDs to these handles. No raw memory pointer
escapes the manager. Creating a process does not start an execution thread.

`DecodeRequest` validates framing for CREATE, QUERY and DESTROY of DPA memory
and process objects. Context contents remain opaque and untrusted; an adapter
must validate references, authority and state transitions before using them.
MODIFY and bulk operations are rejected. Five reference requests in `testdata`
come from offline execution of public FlexIO26.01.3154 ARM command builders
with DevX intercepted. Their library hash and public package URL are included.
Synthetic DevX responses were used only to check host decoding of object IDs,
memory addresses and process status. These captures do not validate a device.

`Processes.CreateImage` now validates and loads fixed-address RV64 ELF images,
including explicitly supplied device libraries and R_RISCV_64/CALL/CALL_PLT
relocations. It checks file/table bounds, segment sizes and overlap, total live
memory, entry permissions, and unresolved imports before publishing a handle.
Code/data permissions and zero-filled BSS are preserved. Caller buffers are
copied; failed image creation consumes no process slot or handle. Host filesystem
library lookup, ASLR and TLS relocations are unsupported.

The optional `TestPublicSPCXImages` integration test loads four extracted public
SPCX-CC3.3.0109 device programs with public FlexIO26.01.3154 device libraries.
Set `VMCTL_PUBLIC_PCC_FIXTURES` to their extracted fixture directory to run it.
This checks linking and mapping, not compatibility with the different Weave
fixture binary or successful algorithm execution.

`Processes.Run` executes a finite slice of integer RV64I/M/C instructions against
owned memory, with cancellation, fetch permissions, faulting-PC reporting and
explicit traps for unsupported instructions, environment calls and breakpoints.
It preserves architectural x0 and word-operation sign extension. All memory
operations and reset are serialized for the slice. Budget exhaustion is not
program completion; callers must maintain thread and runtime lifecycle state.

Execution validation includes a Clang18-assembled loop/load/store program,
arbitrary-precision multiplication checks, division corner cases, 2,048 valid
compressed-instruction cases compared against Unicorn2.1.4, and execution of
the context-save routine from all four public SPCX images. The latter supplies
the routine's writable context pointer and return trampoline; it does not invoke
PCC initialization or the congestion-control algorithm. The optional reference
test uses `execution/compressed-reference.json` under the fixture directory.
Reserved encodings remain rejected even where the reference accepts them.

BF4 and CX9 adapters now implement owned process/memory/thread resources,
registered image reads, host windows, DUMEM device keys, local RC/UC SEND queues,
completion publication, CQ notifications, and bounded thread scheduling. Shared
`queue.CopyQueue` executes the public FlexIO local-copy WQE through owned host
and device keys, with a 1 MiB limit and no repeated write on completion retry.
DPA SEND producers can arrive through the outbox without a host DBR read.
Administrative thread enablement waits for a CQ notification; interrupts that
arrive before enablement remain pending. Strict affinity retains a logical EU
identity (0–255) across finite execution slices, all serialized by the runtime.
It does not pin a host CPU. Group affinity remains unsupported. DPA CQs can
request overrun-ignore behavior: unread entries are overwritten with ordinary
ring ownership updates, and rearming still delivers pending notifications.
Process exits and terminal owned-thread faults produce object-change events;
full EQs retain notifications, and reset/destruction discard stale identities. The
public SPCX component fixture executes initialization and host log delivery.
The adapters expose the implemented DPA/PCC discovery profile only when
`pcc_rp=true` and the public CP application library is explicitly provisioned.
Component results do not establish physical Weave compatibility.

`ReadLibraries` reads explicit library basenames from `dpa/` in a supplied
filesystem capability at attachment. `SnapshotLibraries` owns their bytes and
checks RV64 shared-object identity, with at most eight files, 16 MiB per file,
and 64 MiB combined. Application loading validates segments, dependencies and
relocations. No implicit host-path lookup or download occurs. These libraries
are device user code, not NIC firmware.

Validation: `go test -race ./dpa ./dma` from the shared mlx5 module.

The software FXPRCP implementation uses signed Q16.16 integer division with
truncation toward zero. Zero and results outside signed 32-bit range trap.
The public compiler documents the Q format but does not establish hardware
rounding, approximation, or saturation; bit-exact hardware parity is unverified.
With this arithmetic model, the public SPCX worker completes initialization,
arms an empty four-entry CQ, and reschedules in the component fixture. This
does not establish a physical suite pass.

The public SPCX component fixture also drives a port-configuration message through
posted device receives and the unmodified command-channel handler. It verifies
the actual reply, a 300 Gb/s port getter, and a TX event published through the
shared CQ writer. The worker runs its congestion algorithm, emits a single-word
rate update, rearms its CQ, and reschedules. Adapter-owned flow and hint pages supply bounded table storage. PCC_CONFIG
activation validates the command channel, worker queues, and probe options
before attaching live network QPs.

`CongestionOutbox` exposes the single-word rate command with an event token,
reciprocal rate, probe flag, and probe slot. Adapters must validate event ownership
and apply the rate before acknowledging it. The adapters apply the output to live packet pacing and queue supported
probe requests. Extended
two-word rate commands and reserved bits are rejected. UAR selections survive
rescheduling, with generation validation on every access and revocation intact.

`PCCEvents` tracks bounded outstanding event tokens for one owner/process.
Publication reserves the token before CQ ownership is written and rolls back on
failure. Rate application checks session identity, invokes the adapter's live
flow update, then retires the token; failures retain it for retry. Flow removal
and session close revoke pending events. Adapters must provide unique live flow
generations and ordered token reuse, validate CQ ownership, and reject probe
requests they cannot execute. The public SPCX fixture now uses this lifecycle
and applies its vendor-produced command to the shared pacer. Model tests also exercise accepted packet TX, CNP throttling, and measured
probe request/reply exchange between two adapters.

PCC configuration decoding includes the public RP CREATE and MODIFY forms.
MODIFY accepts the captured mask3 control/probe update and rejects changes to
its command QP or CQ list. Captured public builder requests cover each supported
probe mode and control value. The public query state mapping is ACTIVE0,
STANDBY1, DEACTIVATED2, ERROR3; these values describe resource behavior and are
not inferred from successful decoding.

Per-flow probe priority uses owned per-worker queues and ECALL11. The public
setter writes the request body; the runtime validates the application, queue,
producer sequence, sealed control fields, and live flow hint before applying
the update. Completion follows successful application. These queue control
fields are an explicit emulator policy, not a reconstruction of undocumented
hardware ASO templates. Read-only hints retain the default algorithm selector15
while exposing QPN and DSCP. Retirement clears validity and prevents tag reuse.

BF4/CX9 option52 applies priority overrides to newly queued probe packets;
disabling an override restores the QP's configured DSCP. The unchanged public
setter is tested through the interpreter, completion polling, and decoded wire
packets. Probe transport currently uses a versioned emulator-to-emulator
request context; physical hardware CCMAD interoperability remains unverified.

The PPCC codec translates the public 252-byte management register into the
loaded PCC program's admin command, including DWORD byte order and local-port
indexing. `ControlChannel` retains one outstanding request, rejects unrelated
or duplicate replies, and preserves an accepted request across busy retries.
BF4/CX9 connect this endpoint to owned device RQs, CQs, threads and SEND replies;
algorithm state and parameter validation remain in the loaded public program.
PCC activation wakes its enabled workers to execute their initialization entry.
A host-configured default outbox pins its primary device extension on first
execution, retaining generation checks across rescheduling and revocation.

The execution subset includes atomic add, swap, AND and OR in word/doubleword
forms, and register rotate-left/right with word sign extension. Atomic operations
serialize the entire read/modify/write, including acquire/release variants.
The public component test covers slot activation, legacy slot-15 disable, all
19 RP profile parameter round trips and three plane-failure parameters, restoring
parameter values before the traffic component checks. Installed DOCA3.3.1005
DMS checks on the isolated Spark4 fixture also exercise both device adapters.
These checks qualify configuration transport; full Weave traffic remains unqualified.

The shared `pcccontrol` transport routes sibling-function PPCC requests to the
card's existing PCC process. Native adapters admit only the unique sibling
manager; server epochs and request tokens reject stale replies across resets.
The VSC gateway retains ICMD busy until the real reply arrives. The public
program test checks independent parameters on both card ports. An installed
Spark4 probe passed 196 DMS operations across both ports of CX9 and BF4, with
96 exact readbacks and both PCC processes exiting cleanly. Shared SEND supports
the public startup's first-error completion mode without generating a success
CQE; the captured descriptor is covered by a completion-order regression test.
These remain configuration checks, not a full physical Weave result.

## Checkpoint lifecycle

`Processes.Freeze(ctx)` waits for admitted operations, including the current
bounded execution slice, and returns a lease. Ordinary process operations wait
until `lease.Resume()`. Resume is idempotent; duplicate freeze attempts return an
error. Cancellation is checked before and after draining admitted operations.
Release the lease before teardown or normal process reads and writes.

The adapter must also gate callbacks and direct changes to exported thread state,
and retain all process leases through the complete shared graph traversal.
Checkpoint validation remains available during the pause. The generated process
encoder requires an active lease. It preserves memory permissions, guest-uploaded
instructions, registers, execution position, resource identities and graph aliases.
Host function pointers and implementation files are never serialized.

Decoded managers cannot execute until `BindCheckpointRuntime` supplies fresh
clock and priority callbacks on the detached graph. The model validates ownership
and binds queue/DMA capabilities before publishing the graph, retains a new pause
through restore, and releases it on resume or cleanup. BF4 and CX9 both use this
shared path. Configuration-only snapshots discard buffered network traffic while
retaining DPA/PCC programming and completion ownership.
