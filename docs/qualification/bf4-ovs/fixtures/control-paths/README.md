# BF4 control path fixture fixes

These adapters correct node ownership in the retained four-VM qualification lab.
They leave the pinned upstream test/helper files and assertions unchanged and
use the existing d9c5 device package. No hardware capability is advertised or
command success fabricated.

| Adapter | Case | Qualified result |
| --- | --- | --- |
| `namespace-owner.sh` | T028 internal ports | Full original PASS, including 10/10 ping and positive completed iperf traffic. Both namespaces and the traffic helper execute on the DPU. |
| `veth-owner.sh` | T095 miss2action | Veth setup and ping pass; original partial-offload assertion remains FAIL (expected one flow, got zero), explicitly accepted as BF4-ACCEPTED-FAILURE-001. |
| `role-reload.sh` | T079 illegal flow | Preserves BF helper roles across reload. Full T079 PASS requires the selectors and peer adapter below. |
| `dpdk-representor-selector.sh` | T079 PF1 ports | Explicit PF1 VF and host-PF selectors attach the intended representors. |
| `host-pf-peer.sh` | T079 remote host PF endpoints | Full original PASS on d9c5: two 50/50 cross-NIC pings and all three zero-offloaded-ICMP checks. Separate remote DPU bridges connect each uplink to its host PF. |
| `representor-owner.sh` | T100 inverse multiport | PF1 VF0 resolves to its external representor on the owning DPU; qualified with T100 peer/qdisc routing and shared-FDB device support. |

T101 has no implemented fix: `mlxconfig` rejects `KEEP_ETH_LINK_UP_P1` as unknown,
and `mlxfwreset` refuses virtual machines. Establish a supported BF4 management
parameter and reset workflow before proposing device changes. Do not bypass these
checks and report an original PASS.

The entry point is `control-fixture.sh`, supplied as `BASH_ENV` only for this lab's
case runner. Its RETURN hook installs adapters after upstream helpers have loaded
or been sourced again. It preserves the existing BF executor and fresh remote
helper cache. Software namespace routing is per test shell; hardware VF setup
and mixed-endpoint traffic stay on the host. Remote `TEST_FAILED` propagates to
the initiator. The local negative checks exercise failure propagation and VF
fallthrough:

```sh
bash docs/qualification/bf4-ovs/fixtures/control-paths/test-namespace-owner.sh
```

Install each `.sh` file explicitly into `/home/vm/bf4-control-fixture` in the outer
VM, then run `python3 /home/vm/install-control-fixture.py` there (source:
`install.py`). The installer copies to each guest's `/tmp` and uses `sudo install`
for `/root/bf4-control-fixture`. Copying a directory onto an existing directory can
nest it instead of replacing its contents; compare installed hashes after updates.

The existing baseline-aware runner is reused with one command-environment addition:

```python
'BASH_ENV=/root/bf4-control-fixture/control-fixture.sh'
```

Qualification records under `qualifications/` link before/after evidence and exact
adapter hashes. Earlier failed attempts are retained under
`../../patches/control-paths/runs`. Original source audits still cover all 1,053
upstream files on all four nodes before and after each case. The original
157-case sweep remains frozen; later qualification outcomes belong to separate
runs. A control fix with a residual assertion failure is not a passing test.

T079's full fix is mapped to SSH-signed commit `664672c639838b294ea52436a23986ded2f160b1` as `BF4-PATCH-028` in
[the qualification record](qualifications/t079-full-test.json). The original
T028 test also passes with the updated shared namespace adapter. The fix changes
fixture setup only; the baseline device package and all 1,053 upstream files on
each node remain unchanged. Diagnostic device tracing was removed by restoring
the baseline package before final qualification.

The retired DPU-legacy experiment and invalid first wire-capture runner are
preserved under `t079/` and excluded from passing qualification. Entering DPU
legacy mode disabled the remote host endpoint; the final adapter keeps the DPU
in switchdev and supplies the remote bridge setup normally provided by the
suite's `config_remote_arm_bridge` helper. Host gating remains enforced.

The focused fixture guard checks are:

```sh
bash docs/qualification/bf4-ovs/fixtures/control-paths/test-host-pf-peer.sh
```

[T100](t100/finding.json) now passes its original functional assertions on
candidate 9, twice: both pings have zero loss and each required cross-PF offload
check is **2/2**. Completed positive traffic and DOCA packet counters are recorded.
The unchanged upstream verdict remains FAIL only for its throughput threshold;
that failure is accepted under the existing throughput policy.

Device patch 029 implements coordinated LAG/vport-LAG, shared-FDB steering,
manager egress ACL and native NIC demux. Fixture patch 030 routes the two remote
host-PF peer paths and qdisc cleanup to the owning DPU. Both remain uncommitted.
The [qualification record](qualifications/t100-full-functional.json) links exact
source/package hashes, passing T028/T079 regressions, unchanged upstream source
audits, final healthy fixture and preserved VM identities/disks.

The earlier [mode probe](t100/multiport-probe/commands.json) is historical evidence
from baseline d9c5: enabling multiport returned success while mode stayed false.
Candidate 9 instead reaches operational shared-FDB mode and offloads real cross-PF
traffic in the emulated device. This is scoped T100 qualification, not a new full
157-test sweep or physical hardware validation.

```sh
bash docs/qualification/bf4-ovs/fixtures/control-paths/test-multiport-owner.sh
```

Hairpin follow-up (BF4-PATCH-031, uncommitted): T071/T072 fixture corrections preserve space-containing OpenFlow arguments and DPU PCI/qdisc ownership. T071 advances to 1/1 required DOCA offload with positive counters, but ping still fails. T072 still has no connectivity/offloads and needs remote host-PF peer topology diagnosis. Both remain functional FAIL. Original T100 regression remains accepted throughput-only. See [checks](hairpin/checks.json).

T071 is now functionally qualified by fixture032: disable learning and clear dynamic FDB entries on the outer PF1 two-endpoint data bridge. The restore-learning control reproduces ping failure; both learning-off original runs pass functional checks with only the accepted throughput exception. Device package unchanged; T100 regression remains accepted throughput-only. See [T071 qualification](hairpin/wire-link/qualification.json). Reapply the wire fixture after recreating data topology. T072 remains unresolved.

T072 is now functionally qualified twice by fixture033: scoped remote host-PF peer bridges and cleanup of actual PF namespaces. The initial peer1 candidate remains an incomplete cleanup qualification; peer2 passes all original functional assertions with only accepted throughput failures. T079 raw PASS retains its identical earlier baseline diagnostic; T071 regression passes functionally. See [T072 qualification](hairpin/t072/qualification.json). Fixture033 is committed as `87eb26170b64c4a100db56964ce0df75cf981473`; the device package is unchanged.

T073 is now functionally qualified twice by fixture034/035: preserve remote flow argv and validation failures, and configure PF0 as a transparent two-endpoint wire. The intermediate argv-only trace printed raw TEST PASSED despite failed remote ping; it is preserved and classified as a supplemental functional FAIL. Final runs pass10/10ping and1/1required offload, with positive completed traffic and raw throughput-only FAIL. T072 regression and final lab checks pass. See [T073 qualification](hairpin/t073/qualification.json). The device package is unchanged.

T074 is now functionally qualified twice by fixture036: DPU ownership for internal vtap configuration and preserved OpenFlow argv. Both original runs pass5/5required offloads with positive TCP traffic; raw FAIL remains throughput-only. A read-only CT observer in the repeat confirms6bidirectional offloaded connections>=5 and3890established-rule packets, covering the upstream helper suffix gap without changing assertions. T028/T073 regressions and final lab checks pass. See [T074 qualification](hairpin/t074/qualification.json). Device package unchanged; no Git operations in this checking turn.

Fixture034/035/036 are now committed separately with configured SSH signing. Inventory records their hashes; raw qualification predates these commits. No device update or postcommit runtime rerun is implied.
