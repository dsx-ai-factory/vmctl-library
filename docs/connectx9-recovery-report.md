# ConnectX 9 out of order recovery report

## Implemented behavior

ConnectX-9 accepts a bounded window of reordered IPv4 RoCEv2 RC WRITE packets.
It buffers up to sixteen packets per QP, applies DMA only at the contiguous
frontier, and sends cumulative ACKs for retired data. Duplicates do not replay
writes. The sender stages eight WQEs per QP, allows sixteen packets in flight,
and retires WQEs in order. Larger host queues refill as software batches retire.

The reusable sequencing mechanism lives in `shared/mlx5/rc`. ConnectX-9 owns
DMA authorization, QP state, timers, CQEs and policy. BF3 and legacy mlx5 behavior
are unchanged. Normal RoCEv2 framing is retained; this does not implement
Spectrum-X proprietary direct data placement, hardware plane selection, DPA
execution or ASTRA control.

## Formal validation

The [TLA+ specification and mapping](../shared/mlx5/spec/rc-recovery/README.md)
record the abstractions, fairness assumptions, bounds and implementation tests.
TLC2 2.19 (revision 5a47802) exhausted 32,628 and 51,428 distinct recovery states,
and 48 connection-lifetime states, without violations. Recovery includes a
terminal-progress property with explicit timeout/publication fairness.

Three deliberately incorrect variants failed as expected: ACK across a hole,
duplicate DMA replay, and QPN reuse allowing stale-connection DMA. Logs and
counterexample traces are retained under
`/home/awrenn/tmp/rc-recovery-tla-results`, alongside hashes of the JAR and models.
The runner rejects syntax/tool failures as substitutes for these violations.

These checks validate finite abstract state machines. They are not a refinement
proof of the Go implementation. The model assumes unambiguous sequence-number
lifetime and appropriate key rotation on registration reuse; arbitrary old
packets retained across complete PSN/rkey reuse remain outside its guarantee.

## Implementation verification

The complete ConnectX-9 Go suite passed, and focused RDMA tests passed under the
race detector. Shared library tests passed under the race detector. Seven staging,
eight workspace and four dependency-boundary tests passed.

Distinct failure-boundary tests exercise missing FIRST packets, reordering
across overlapping WRITEs and sequence wrap, duplicate suppression, cumulative
ACKs rejecting unsent/stale PSNs, registration invalidation before buffered DMA,
loss/retry, CQ backpressure and ordered retirement, retry-error followed by flush,
and fresh QPN allocation across destroy/reset. The fault-injector test checks
bounded buffering and preservation of packet contents under backpressure.

## Live acceptance

The fixture uses unmodified guest mlx5 drivers, rdma-core and `ib_write_bw` with
file-backed registered host memory. It tests 256, 4097 and 65536-byte messages
in both directions. The final configuration posts 64 WRITEs per case at host
queue depth 32, both without injected faults and with deterministic data loss,
ACK loss, duplication and reordering. This exercises queue reuse and signaled
completion moderation, as well as multi-packet message recovery.

The byte checker compares all 4096 bytes of the cyclic receive region for the
256-byte cases and all message bytes for the larger cases. It excludes mmap
allocation padding and saves actual source/destination buffers. Fault acceptance
also requires positive runtime counts for each injection type on both NICs.

The first fault run at host depth eight passed all six cases, with hundreds of
dropped packets/ACKs and duplicates and over a thousand reorder events per NIC.
The final depth-32 evidence locations are
`/home/awrenn/tmp/rc-recovery-final-clean2` and
`/home/awrenn/tmp/rc-recovery-final-faults2`; its durable run log is
`/home/awrenn/.local/state/codex-tmux/vmctl-rc-final-live2.log`.

Both final depth-32 runs exited successfully: twelve verified cases, 768 WRITEs
in total. The fault run recorded these lower-bound counters before teardown:

| NIC | Data drops | ACK drops | Reorder events | Duplicates |
| --- | --- | --- | --- | --- |
| A | 403 | 294 | 1344 | 384 |
| B | 360 | 339 | 1203 | 344 |

Counters are periodic runtime snapshots and need not include the last event.
The evidence directories retain runtime logs, fixture snapshots, staged source
hashes and artifact SHA-256 manifests. Both VMs and their stack were removed;
the unrelated BMC lab remains. A final NAK-target correction after the live
runs preserves earlier acknowledged WQEs when a later request fails; its new
regression and the focused RDMA race tests passed. The archived live transport
source predates that error-path-only correction. Legacy mlx5 still matches all
2359 baseline file hashes.

## Papercuts and deliberate limits

- Model initialization initially treated reset as a deadlock. An explicit
  terminal stuttering transition corrected the specification; it did not
  bypass invariant checking or disable TLC deadlock detection.
- CQ backpressure initially shared the network timeout path. It now waits for
  CQ space without converting an already-acknowledged WRITE into a retry error.
- Retiring a full software batch now schedules another pump so already-posted
  WQEs cannot stall waiting for a new guest doorbell.
- The expanded verifier initially counted allocation alignment padding as
  receive data for 4097-byte messages. The buffer layout is now checked against
  the advertised receive address and actual payload/cyclic region. The failed
  fixture attempt cleaned up its VMs; the transfer itself had completed.
- QPNs are monotonic and not reused during a model instance. Retired QPs cannot
  be reactivated; applications create fresh QPs. This is a bounded compatibility
  policy, not a claim of full hardware QP lifecycle support.
- Retry interval/count remain fixed (100 ms, seven retransmission rounds without
  progress), rather than honoring all QPC fields. No throughput claim follows
  from this model or test; receiver buffering is not out-of-order direct DMA.
- Fault injection is an opt-in device test wrapper. It does not model a physical
  multipath fabric or prove plane-maintenance behavior. A held final packet is
  released by a later transmission/retry.
- GPU buffers still use the approved host-RAM surrogate. Real GPU registration,
  DMA reachability and synchronization remain open. IPv6, other verbs,
  programmable congestion control and stock ASTRA/Weave/Xplane remain separate
  qualification work.

Subsequent shared-library extraction and fresh live validation are recorded in
the [shared cleanup report](shared-mlx5-cleanup-report.md).
