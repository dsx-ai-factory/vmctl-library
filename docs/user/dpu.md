<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# DPU operating system

The DPU image supplies the operating system and shared services for virtual
DPUs used in NICo and DPF labs.

## When to use it

Use this image when your lab needs a DPU that can be provisioned and managed
alongside a compute node. Build a child image to add the settings specific to
your lab while reusing the common DPU behavior.

## What it provides

The image includes device support, switching, provisioning, and first-boot
services. A lab supplies its own identity and configuration.

See the [component instructions](../../library/dpu/README.md) for the recipe
and its build and verification workflows.
