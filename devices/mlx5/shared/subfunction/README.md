<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# mlx5 SF lifecycle mechanisms

Extracted from the legacy mlx5 SF implementation through the independent BF3
adapter. BF3, CX9 and BF4 consume this package. Legacy mlx5 remains unchanged.

This package owns wire validation for ALLOC/DEALLOC_SF and QUERY/MODIFY_VHCA,
state transitions, numeric/arming update atomicity, query/event latching, bounded
function indexing, deterministic child MAC derivation and the init-segment value
type. It imports neither the SDK nor any device model.

Adapters own child instances, capacities and privilege policy, resource maps,
BAR windows, DMA, interrupt routing, packet forwarding, references and teardown.
They acknowledge a latched event only after publication. CX9/BF4 track each
subscribed EQ identity separately so full queues and DMA faults remain retryable
without duplicating events into queues that already accepted them.
