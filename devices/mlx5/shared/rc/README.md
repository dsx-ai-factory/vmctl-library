<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# RC sequencing and retry

`Window` bounds and sequences received packets before authorized device DMA.
`AdaptiveRetry` supplies the BF4/CX9 software default behind ROCE_ACCL's
`roce_adp_retrans_en` control. Loss doubles its interval; valid forward ACK
progress halves it. The interval is bounded between 10 and 100 ms, with an
independent 800 ms deadline without forward progress. Fixed 100 ms retry remains
the device default while the register control is disabled.

The floor follows the model's event polling resolution. These are explicit
software policy bounds, not NVIDIA firmware constants or hardware performance.
Advanced register profiles and QP-programmed timer budgets remain unsupported.
The directions follow [NVIDIA's adaptive retransmission reference](https://networking-docs.nvidia.com/doca/archive/3-5-0/adaptive-retransmission-parameters-control).

The device starts timing only after actual frame emission. Duplicate, future,
NAK and foreign-peer ACKs do not count as progress. CQ backpressure and locally
blocked work that has never transmitted do not consume a network retry budget.
Retry exhaustion still reports transport retry exceeded and flushes queued work.
The helper owns no DMA, packet link, device identity or timers; callers supply
timestamps from their serialized device event loop.

`TransmitWindow` implements the optional BF4/CX9 `roce_tx_window_en` control.
It starts at the 16-packet sequencing ceiling. Each network retry timeout halves
its new-packet allowance, down to one packet; each window of newly acknowledged
packets adds one slot, up to 16. The allowance spans all queued WQEs on a QP.
Already outstanding packets remain retransmittable when it shrinks. Disabling
the control restores the sequencing ceiling. QP reset clears its learned state.

These are explicit software AIMD choices implementing automatic burst-window
tuning, not NVIDIA's proprietary algorithm or its firmware constants. This
control is independent of adaptive retry timing; it does not implement slow
restart, RTT probing, ECN/CNP rate control or the DOCA PCC execution engine.
NVIDIA describes the control as automatic window tuning to moderate bursts in
[Zero Touch RoCE](https://networking-docs.nvidia.com/winof2driverum/237/ethernet-network).

`Pacer` supplies bounded per-flow packet admission for PCC integration. The
public DOCA rate has scale 2^20; the CX9 worker's reciprocal has scale 2^32/r,
so serialization time is multiplied by reciprocal/4096. The software policy
caps emission at configured line rate, rounds intervals up to nanoseconds,
preserves already committed serialization debt across updates, and charges
only successful transport submissions. Idle periods accumulate no burst credit.
Frame accounting includes only bytes passed by the transport. This is not a
hardware timing model; adapters must provide owned flow bindings, a monotonic
clock, and paced retransmission progress before enabling PCC capabilities.
