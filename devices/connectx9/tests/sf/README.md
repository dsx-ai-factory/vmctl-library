<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Stock SF and DOCA qualification

Run on an ARM64 KVM host with vmctl installed:

```sh
bash devices/connectx9/tests/sf/run.sh /absolute/path/to/new-evidence
```

The workflow stages local sources, creates an isolated manager and wire peer,
installs stock DOCA OVS 3.5.0052-1, and uses stock devlink to create two SFs.
It enables Ethernet through each SF's driverinit parameter and reloads the
auxiliary driver. The endpoints live in separate network namespaces.

Only SF 101 is connected to the wire peer. The probe requires positive
DOCA-offloaded ICMP counters in both directions, SF 102 isolation, withdrawal,
restoration, and successful SF 101 deletion/recreation with forwarding restored.
It waits for OVS revalidation and SF driver detachment before checking results
or reusing the SF number. Netdevs, representors and auxiliary devices are
resolved from actual devlink/sysfs observations.

The runner refuses existing probe VMs/evidence and removes its own stack on
exit. See the [integration report](../../../../docs/sf-bf4-integration-report.md).
The Python guest helpers also qualify BF4's independent device adapter. Their
reuse is test infrastructure; BF4 imports no CX9 model or runtime package.
