<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# RC recovery model and implementation mapping

The proposed bounded receiver buffers reordered packets and performs DMA only
at the contiguous sequence frontier. The sender uses cumulative ACKs and a
bounded packet window. This is ordinary IPv4 RoCEv2 RC framing, not proprietary
Spectrum-X out-of-order direct placement or a hardware PLB implementation.

## Checked models

`RCRecovery.tla` explores loss, delayed/duplicate delivery, arbitrary delivery
order, ACK loss, cumulative ACK acceptance, receive buffering, key invalidation,
reset, retry exhaustion and delayed completion publication. Packet payloads and
DMA are abstracted as an ordered history of packet identities: equality to the
expected prefix catches skipped and repeated writes, including the ordering
needed by overlapping writes. It does not represent byte-level MTT translation.

The supplied configurations start at PSN 6 with an eight-value sequence space,
so four packets wrap through zero. Windows of two and three packets are checked.
Real windows are sixteen packets with 24-bit PSNs. The model assumes delayed
packets remain within the unambiguous half-sequence lifetime, as required by
serial-number comparisons; it does not establish safety for packets retained
across an entire PSN-space reuse.

`Lifetime.tla` checks delayed delivery across connection retirement and a fresh
connection, using distinct actual QP numbers. Its generation index is audit
history, not an added on-wire epoch. The implementation never recycles its RC
QPN allocator during a model instance, even across controller reset. It rejects
RESET-to-INIT on a QP retired after receiving/operating; applications must create
a fresh QP. The allocator fails when its finite identifier range is exhausted.
A newly instantiated device still requires a fresh network lifetime; cross-
process replay across a fresh allocator is not established by this model.

The recovery model's key invalidation is permanent for the modeled operation.
Real re-registration must rotate the wire key and honor software lifetime rules.
Identical rkey reuse with arbitrarily delayed old traffic is not solved by a
fictional generation tag. DMA permissions/ranges and invalidation of queued
work are tested in Go; the TLA+ model does not prove arbitrary re-registration
or the guest driver correct.

Safety holds without scheduling fairness. Eventual terminal success, failure or
reset is checked with weak fairness for timeout handling and completion
publication. Publication fairness abstracts eventual CQ space/service. Arbitrary
loss with finite retries can produce an error, so this is not an unconditional
successful-delivery property. Permanent CQ blockage has no progress guarantee.

## Reproduce

Use the existing official TLA+ tools JAR (TLC2 2.19, revision 5a47802, in the recorded run):

```sh
python3 devices/mlx5/shared/spec/rc-recovery/check.py \
  --jar /absolute/path/tla2tools.jar \
  --output /absolute/path/rc-tla-evidence
```

The runner keeps TLC states outside the checkout, preserves logs and negative
counterexample traces, and records JAR/specification SHA-256 hashes. It requires
normal models to exhaust exploration successfully, and negative models to fail
on the named invariant rather than accepting any tool/parser failure.

| Configuration | Result on 2026-11-02 |
| --- | --- |
| RCRecovery | 32,628 distinct states; safety and terminal-progress checks passed |
| Wide | 51,428 distinct states; safety and terminal-progress checks passed |
| Lifetime | 48 distinct states; old-connection DMA exclusion passed |
| BadAck | Expected AckNoHole violation: buffered packet ACK crosses a receive hole |
| BadReplay | Expected OrderedDMA violation: duplicate replays retired DMA |
| BadReuse | Expected NoOldConnectionDMA violation: old packet names a new QP |

Results are in `/path/to/source`. These are exhaustive
checks of the finite abstractions, not a refinement proof of Go or hardware.

## Mapping and executable checks

| Model | Implementation | Regression |
| --- | --- | --- |
| `expected`, `buffered`, `Drain` | `rc.Window.Next`, pending map, `Peek`/`Commit`; `applyRDMA` before commit | `TestRDMAReorderAcrossWritesAndWrap` |
| `base`, `sent`, `Ack` | `rdmaSend.index`/`sent`, `rc.Advance`, cumulative traversal of queued WQEs | `TestRDMACumulativeAckRejectsUnsentAndStale` |
| `history`, `OrderedDMA` | Sequential DMA and duplicate suppression at the window frontier | Overlapping-WRITE/reordered/wrap test above |
| `Timeout`, `Publish` | Per-QP retry clock; ordered CQ retirement; CQ pressure excluded from timeout | `TestRDMAPipelineLossRetryAndCQBackpressure`, `TestRDMARetryExhaustionAndFlush` |
| `Invalidate` | Revalidate remote-write, PD, key and remaining range before DMA | `TestRDMAInvalidationBeforeBufferedDMA` and existing key/range tests |
| `Reset`, `Lifetime` | Clear pending receive/send state; fresh QPN allocation; refuse retired QP reactivation | `TestRDMAConnectionIDsNotReusedAfterDestroyOrReset` |

The implementation additionally limits staged work to eight WQEs per QP while
allowing a larger host SQ; it refills after retirement. Each WQE's CQE remains
ordered. Unsignaled WQEs do not consume CQ capacity. Packet retries are fixed at
100 ms, seven retransmission rounds without progress; full QPC retry parameter
fidelity remains a separate task. Native DMA, CQ layout and stock software are
validated by unit/native integration and live tests, not by the abstract model.
