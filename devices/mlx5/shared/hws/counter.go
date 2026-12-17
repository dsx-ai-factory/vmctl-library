// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

// CounterCountLog bounds the backed flow-counter pool. DOCA Flow reserves
// 523,440 counters after DPF configures the 500,000-flow runtime limit.
const CounterCountLog = 19
const CounterCount = 1 << CounterCountLog
