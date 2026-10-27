<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Test fixtures

`gb200.yaml` is Mokka's GB200 profile, unmodified, from
[NVIDIA/k8s-test-infra](https://github.com/NVIDIA/k8s-test-infra) at
`1e8779dcdaf63693d6edf9f9a3de701eac33ca81`
(`deployments/nvml-mock/helm/nvml-mock/profiles/gb200.yaml`, Apache-2.0). It
is the base profile the tray tool's tests rewrite; update it with the pin in
`guest/mokka/sources.env`.
