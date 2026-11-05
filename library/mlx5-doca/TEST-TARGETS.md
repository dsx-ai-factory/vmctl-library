<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# eSwitch and DPA validation targets

Discovery date: 2026-11-04. These are candidate suites, not claims that they ran
or passed against this component. SimX testing is excluded from this milestone.

| Source | Relevant coverage | Integration work |
| --- | --- | --- |
| [NICo infra-controller](https://github.com/dsx-ai-factory/infra-controller), including crates/api-integration-tests, crates/api-core-integration-tests, and crates/test-harness | Control-plane state transitions, provisioning, network configuration | Use the Library pin `5bd234db9575ebb88bcc0b12a37c1c7c1e072575`; distinguish mocked API tests from hardware-backed tests. Run the real DPU/HBN path on the emulated mlx5 device. |
| Mellanox/dpdk-tests, branch automation | DPDK and DOCA Flow testing | The internal [BF4/ASTRA guide](https://nvidia.atlassian.net/wiki/spaces/NSWX/pages/3260369479) identifies this repository and branch. Access and runner portability still need verification. |
| SimX NIC, ssh://git-nbu.nvidia.com:12023/simx/simx | NIC/eSwitch regression and DOCA sample coverage | Repository identified in [Working with SimX](https://nvidia.atlassian.net/wiki/spaces/SW/pages/2898762457). Consult [regression coverage](https://nvidia.atlassian.net/wiki/spaces/SW/pages/2899476896) and [DOCA sample results](https://nvidia.atlassian.net/wiki/spaces/SW/pages/2899617104). SimX fixtures may require adaptation. |
| NVIDIA DOCA SDK samples | Match/action, drop, count, switch-to-wire and other Flow API semantics | The matching 3.4.0112 flow_switch_single sample runs unchanged; further VNF samples need their own multiport topology. The [DOCA 3.4 Flow guide](https://networking-docs.nvidia.com/doca/archive/3-4-0/doca-flow) documents the APIs and samples. |
| vmctl-library flowactions and mlx5 tests | Shared routing/rewrite actions plus mlx5 commands, queues, steering, counters, reset and ownership | Run Go tests and live acceptance independently. The existing mlx5-doca example adds direct SDK packet and rule-lifecycle checks. |

The internal [DOCA Flow CI page](https://nvidia.atlassian.net/wiki/spaces/NSWX/pages/2496521460)
identifies the DOCA-FLOW/flow-test CI job. Its precise test inventory and required
artifacts have not been retrieved.

Future full-NICo qualification must pin NICo, HBN, DOCA, driver, vmctl, and device
revisions; distinguish unit/mock success from hardware-backed data-plane
success; and cover restart/recovery, isolation, and unsupported actions.
DPA/FlexIO execution needs a separate processor/runtime implementation and
corresponding DOCA DPA sample coverage.
