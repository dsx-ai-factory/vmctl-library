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

The current inventory contains 157 tests: 72 pass, 67 have accepted throughput
failures, 10 retain functional failures, 3 have explicit accepted failures,
4 have prerequisite failures, and 1 is skipped. These latest results span
multiple device packages; they are not a full sweep of one package.
