<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Power and reset controller

This device models a power relationship between a host VM and a chip VM.
When the host starts or resets, the controller ensures that the chip is on.

## When to use it

Use it when a chip should follow its host's power events rather than being
managed as an unrelated machine.

## Lifecycle

An already running or paused chip is left alone. The chip can shut down and
remain off until the next host start or reset. The controller responds to those
events; it does not continuously force the chip to stay on.
