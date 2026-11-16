<!-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved. -->
<!-- SPDX-License-Identifier: MIT -->

# OVS lab queue prerequisite

`multi-pmd-two-rxq.sh` configures `pf0` and `pf0vf0` with two receive queues
before the original `test-ovs-dpdk-multi-pmd.sh` restarts OVS. That test enables
two PMD threads and checks the distribution across receive queues 0 and 1.
The default one-queue lab configuration sends all packets to queue 0.

This adapter belongs to the existing split host/DPU lab fixture. Load it after
the fixture entrypoint, outside the audited upstream suite tree:

```bash
. /root/bf4-control-fixture/control-fixture.sh
. /root/bf4-control-fixture/multi-pmd-two-rxq.sh
```

Install this file at the second path before sourcing it. The parent fixture
must provide `__vmctl_fixture_after_source`, `__vmctl_host_role`, and OVS
command dispatch to the owning DPU. The hook activates only for the original
multi-PMD test and is idempotent when upstream helpers are sourced repeatedly.
It leaves traffic generation, validation, cleanup, thresholds, and deadlines
to the upstream suite. It adds no acceptance assertions.

Qualification (2026-11-14, local inventory patch BF4-PATCH-085): the unchanged
original test failed with `q0=100, q1=0`, then passed with `q0=50, q1=50,
ratio=100` after this setup change. Device and provider binaries were unchanged.
The deployed adapter was removed and all four fixture entrypoints restored
after the run. The four existing VMs retained their identities, disks,
resources, and QEMU processes throughout the test; final lab health passed.

The original suite revision was `39d46ece4e8ce18ad341d1b251597f4b698ed2b0`.
Before/after run IDs are `BF4-OVS-20261114-T099-CURRENT1` and
`BF4-OVS-20261114-T099-TWO-RXQ1`. All 1,053 upstream files on each of four guests
matched their audited originals before and after the run. Raw logs and packet
captures remain in local qualification storage, outside source control.

The inventory snapshot after patch 085 contains 157 tests: 72 pass, 67 have accepted throughput
failures, 10 retain functional failures, 3 have explicit accepted failures,
4 have prerequisite failures, and 1 is skipped. These latest results span
multiple device packages; they are not a full sweep of one package.


## Local OVS control ownership

`local-ovs-owner.sh` adapts only `test-ovs-dpdk-toggle-legacy.sh` for the split
host/DPU lab. Load it after the parent fixture entrypoint as above. It directs
the local clean restart to the local DPU and resolves each requested mode
change against the owning DPU's interface PCI address. The peer's configured
bridge remains available for the original initial ping. Native mode-command
failures propagate to the original test error handling; no mode, process-ID,
journal, or traffic assertions are added.

Local qualification patch BF4-PATCH-086, run
`BF4-OVS-20261114-T111-OWNER2`, reports upstream PASS and 10/10 ping on the
unchanged device/provider package. The existing OVS/DOCA cleanup assertion in
`doca_pipe_group_mask_ctx_uninit` and service ABRT recurred. That lifecycle
defect remains open; the fixture correction does not fix it. Journal evidence
is recorded separately from the upstream verdict. All four fixture
entrypoints were restored and final lab health passed after reset.

## sFlow collector ownership and CLI arguments

`sflow-owner.sh` adapts only `test-ovs-dpdk-sflow.sh`. Install it and
`sflow-collector.py` in `/root/bf4-control-fixture/`, then source the shell
adapter after the parent fixture entrypoint. It preserves literal CLI
arguments across host/DPU dispatch and runs the native
`/usr/local/bin/sflowtool` on the DPU that owns OVS and its loopback target.
Collector stdout returns to the original test file. The original background
PID remains its kill/wait target; a unique instance token and process start
time restrict remote cleanup to that collector. The existing hairpin CLI
wrapper remains composable across repeated hooks and serialized functions.

Local patch BF4-PATCH-087 corrects setup only. Run
`BF4-OVS-20261114-T107-OWNER2` installed the intended sFlow target and collected
1,022 samples against 1,000 expected, passing that original assertion.
T107 still reports FAIL: both offload checks were 0/2, the second phase
collected 16/20 samples, and representor re-add failed. Device logs rejected
parser byte 477, mask 0x01, during GTA preparation. No device/provider changes
or complete test fix are claimed. All upstream files remained unchanged,
all four fixture entrypoints were restored, collectors were removed, and
final lab health passed. Raw logs remain in local qualification storage.


## Tunnel underlay bridge MAC

`underlay-bridge-mac.sh` adapts only
`test-ovs-dpdk-flow-split-vxlan.sh` and
`test-ovs-dpdk-flow-split-vxlan-ipv6.sh` in the split host/DPU lab.
Load it after the parent fixture entrypoint using the same pattern above.
Before the original local tunnel address setup, it sets the temporary
`br-phy` bridge's `other_config:hwaddr` to the physical port MAC obtained by
the original test's `get_pf_pci` / `get_pf_nic` helpers. For the IPv6 case,
its serialized peer setup instead carries the remote host `REMOTE_NIC` MAC
read by the original rule. Host and DPU physical port MACs differ in this lab;
the bridge uses the identity expected for that side without changing either
physical port.

The original flow-split rules match physical port MACs. Our locally
administered physical MACs are excluded from OVS automatic bridge MAC
selection, so its generated bridge MAC otherwise differs from those rules.
This explicit lab configuration aligns the underlay identity; it does not
change the physical device MAC, OpenFlow rules, packets, assertions,
traffic generation, thresholds or deadlines. It is a fixture correction,
not a device bug fix. The hook is idempotent and leaves other tests unchanged.

Scoped deployment restores all four fixture entrypoints and removes the
adapter after validation. Original test cleanup removes the temporary
bridge configuration. Qualification results are retained separately in the
local inventory.

Local qualification (2026-11-14, BF4-PATCH-090): the final adapter gives
original T054 PASS with 1,000 replies, three required offloaded rules and
42 packets in software against its limit of 500. Original T055 has 10/10 ping replies and 5/5 offloaded rules on the final
adapter, failing only the previously accepted throughput thresholds.
The initial IPv6 attempt exposed the separate host/DPU peer port identity
difference; its failed ping and both adapter revisions remain in inventory.
All original verdicts are retained; diagnostic packet-loss data adds no new
acceptance assertion. Device and provider binaries remain unchanged.

Final run IDs are `BF4-OVS-20261114-T054-BRIDGE-MAC2` and
`BF4-OVS-20261114-T055-BRIDGE-MAC2`. The inventory then contains 75 full
passes, 69 accepted throughput failures, 6 functional failures, 3 explicitly
accepted failures, 3 prerequisites and 1 skip across 157 tests. This is a
latest-result inventory across packages, not a new full sweep.

## Multiport peer bond ownership

`multiport-peer-owner.sh` adapts only
`test-ovs-dpdk-multiport-esw-mode.sh`. Source it after the existing split
host/DPU fixture, which provides the bond traffic dispatcher. It sends the
original peer bond setup, address, capture and cleanup commands to the peer
DPU that owns the physical ports. Other peer commands retain their existing
host dispatch. The original capture filter, count, timeout, traffic and
assertions are preserved. The adapter extends the existing dispatcher so
repeated upstream source hooks do not create nested command wrappers.

Local qualification BF4-PATCH-091 fixes the initial connectivity failure:
original T101 reports 10/10 initial ping replies, 75/75 traffic replies and
2/2 required offloaded rules on the unchanged device/provider. T101 remains
FAIL. Native `mlxlink` rejects the model's firmware version `00.00.0000`
before sending port-state commands, so the sending port remains unchanged.
`KEEP_ETH_LINK_UP_P1` is also unsupported, and native `mlxfwreset` refuses
the virtual machine. Those errors are retained without identity changes or
tool bypasses. The first adapter attempt failed during setup because of
wrapper composition; its source and result are retained separately.

Qualification restores all four fixture entrypoints, removes the temporary
adapter, preserves the original 1,053 files on each guest, and resets lab
network/control state after original cleanup. All four existing VM identities,
disks, resources, device configurations and QEMU PIDs were preserved.
Run IDs: `BF4-OVS-20261114-T101-PATH2` (baseline),
`BF4-OVS-20261114-T101-PEER-OWNER1` (failed adapter attempt), and
`BF4-OVS-20261114-T101-PEER-OWNER2` (corrected dispatch).
