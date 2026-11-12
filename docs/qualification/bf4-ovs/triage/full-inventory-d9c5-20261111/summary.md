# BF4 OVS full inventory and failure fix backlog

The completed pinned OVS-DPDK suite contains **157 unique tests** on the same
emulated BF4 package. **94 are accepted** under the current policy. The remaining
58 failures now have primary investigation assignments, alongside four missing
prerequisites and one coverage skip. A category identifies where to investigate;
it does not establish a common root cause or promise that one patch fixes every
member.

## Inventory baseline

| Outcome | Unique tests |
| --- | ---: |
| Full PASS | 47 |
| Accepted throughput-only failure | 47 |
| FAIL | 58 |
| Missing prerequisite | 4 |
| Skipped | 1 |
| Total | 157 |

Package: `sha256:d9c56fac330b399924675a0167a270fbe3ae11354e3e13af941ae06687119dfa`.
Upstream suite revision: `39d46ece4e8ce18ad341d1b251597f4b698ed2b0`.
This is the 157-case pinned suite on emulated BF4, not a total across all OVS or
DOCA suites or a physical BF4/CX9 qualification result.

The sweep retained 220 executed runs, including controls and corrected repeats,
with 1,760 node source audits of 1,053 upstream files each. All source audits and
raw evidence manifests validate. The retained four-VM lab finished healthy with
VM identities, disks, images, resources and device package preserved. These are
fixed-package inventory results; no device patch or commit was created during
inventory or categorization.

The throughput exception requires completed functional checks and positive
completed traffic. Packet loss, zero traffic, absent offloads, setup failures and
native lifecycle rejections remain failures. A full PASS follows each original
test's scope; memory, crash-handling and software-path checks do not independently
prove hardware forwarding.

## Primary categories

Each of the 58 FAIL rows belongs to exactly one primary category. Secondary
symptoms remain attached, so a test with both packet loss and a native retirement
rejection is counted once below.

| Investigation area | FAIL tests | Work items |
| --- | ---: | --- |
| Explicit native action-retirement rejection | 7 | F01 |
| Forwarding or device-feature candidate | 34 | F05–F16 |
| RDMA queue-pair creation | 3 | F18 |
| Fixture roles, namespace or management setup | 5 | F02, F17 |
| Stack commands and assertion compatibility | 5 | F03 |
| Tunnel ping-statistics discrepancy | 4 | F04 |
| Total FAIL | 58 | |

The 34 forwarding candidates still require packet/provider traces and setup
checks before device attribution. The five stack/assertion cases and four
measurement cases retain their original FAILs; this classification introduces
no waivers.

| Other outcome | Tests | Work items |
| --- | ---: | --- |
| Missing mlxdevm for SF tests | 2 | P01 |
| Missing remote sflowtool | 1 | P02 |
| Missing VF/REP queue-configuration interface | 1 | P03 |
| Missing instrumented coverage build | 1 | S01 |

## Fix order

1. **Keep G01 active: validate the fixture before every case.** Earlier missing
   PF0 representors coincided with exhausted MKey resources and invalidated
   subsequent results. Runtime recovery restored them on the same package. The
   controlled memory repeat and final probe are healthy; a leak or exact trigger
   is not established. Isolate resource growth with object accounting rather
   than simply increasing the budget.
2. **Start device work with F01 and T125, VLAN RX-push/TX-pop.** Seven failing
   tests contain explicit native active-STC update rejections. Decode the exact
   descriptor and action ownership, preserve a focused failing regression, and
   implement only the demonstrated safe retirement transition. Check each
   descriptor family independently; the seven cases contain nine signatures.
3. **Resolve F02/F17 setup blockers and investigate F04 measurement.** Capture
   namespace errno, endpoint roles, management commands and ping process timing.
   These steps prevent later forwarding symptoms from being assigned to the
   wrong layer. Original test sources and assertions remain unchanged.
4. **Work through forwarding groups using passing controls.** Prioritize basic
   hairpin (F06), meter programming (F07), mirror destinations (F08), two-switch
   forwarding (F09) and IPv6 paths (F10). Then isolate fragmentation, flow split,
   LLDP, queue distribution, CT scale, mode transitions and RDMA creation.
5. **Handle stack prerequisites and larger feature work separately.** F03 needs
   compatible commands or independent behavioral evidence. P01–P03 need working
   tools/interfaces before qualification. F05 shared-LAG activation requires the
   actual topology and lifecycle; capability advertisement alone is insufficient.
   S01 requires a dedicated instrumented OVS build.

## Control path review

The first control-path review is recorded in [control-path-review.json](control-path-review.json).
No common driver-command handling defect is established for these five cases.

| Tests | First failure and next boundary to check |
| --- | --- |
| T028, T095 | Software interfaces are created on the DPU while namespace operations run on the host. Correct node ownership in setup. |
| T079 | Switchdev is requested on the host PF after helper reload. Restore DPU control routing. |
| T100 | Representor discovery cannot read the switch ID for p1 at its endpoint. Distinguish endpoint routing from missing shared-switch topology/capabilities. |
| T101 | mlxconfig rejects an unknown parameter; mlxfwreset refuses a VM. Establish management compatibility and a supported reset path before attributing failure to a device command response. |

This review changes investigation priority, not acceptance. Resolve the software
interface and PF authority mismatches first, then isolate multiport management
requests and device responses.

## Action retirement first target

| Test | Captured old action descriptor |
| --- | --- |
| T125 VLAN RX-push/TX-pop | action `0x0b`, position `6`, parameter `44000602` |
| T065 GRE TTL decrement | action `0x06`, position `6`, parameter `100a0008` |
| T067 GRE UDP-port modification | action `0x06`, position `6`, parameter `100c0010` |
| T081 IPv6 fragment header modification | action `0x87`, position `3`, parameter `00000094` |
| T112 tunnel decapsulation hashing | action `0x0e`, position `6`, parameter `00000009` |
| T122 VF add/remove | action `0x87`, position `3`, parameter `00000096` |
| T145 VXLAN metering | action `0x80`, position `3`, parameters `00008800`, `00009000`, `00009800` |

All nine captured signatures have direction `0x0c`. These are observed descriptor
bytes, not inferred semantic names. T122 and T145 are upstream PASS with a
supplemental native lifecycle FAIL. Their acceptance must remain failed until
that rejection is fixed. Candidate code is in `devices/mlx5/shared/model/hws_stc.go`
and `hws_gta.go`, with existing VLAN/GRE/decapsulation retirement regressions as
controls. Exact logs are indexed in the frozen
[descriptor grouping](../../sweeps/full-inventory-d9c5-20261111/triage-summary.json).

## Qualification and commit tracking

For each work item, retain the before-failing package, exact reproduction and
source snapshot; record the proposed patch under the existing inventory patch
scheme. Verify the demonstrated component behavior and relevant shared/CX9
model checks for shared changes, then update the existing lab in place and rerun
the unchanged original test with a new evidence label and validated fixture.
Keep prior failed runs. A diagnostic change or modified workload is an experiment,
not a replacement qualification result.

Record `fix_patch_ids` and `fix_commit_shas` only when the fix and exact source or
commit relationship are demonstrated. Existing historical patch links are context,
not proof that a current failure is fixed. The new backlog's fix fields are empty.
Git operations, committing and publishing require their own authorization.

The two CT-profile corrections now pass; their earlier CT-disabled failures stay
in history. Previously unsuccessful cases without validated baseline evidence
received one systematic repeat. The inventory has not expanded beyond 157 tests.

## Records

- [Per-test categorized failures and blockers](failures.csv): 63 rows, including
  58 FAIL, four prerequisites and one skip; each has a primary work item, secondary
  symptoms, evidence, historical issue/patch links and a concrete next step.
- [Structured work backlog](backlog.json): 18 failure work items, three prerequisite
  items, one skip and the separate fixture-health gate. These are investigation
  batches rather than an estimate of the number of bugs.
- [Frozen full inventory](../../sweeps/full-inventory-d9c5-20261111/full-inventory.csv):
  all 157 outcomes and their evidence/source/patch references.
- [Frozen verification](../../sweeps/full-inventory-d9c5-20261111/verification.json)
  and [final lab checks](../../sweeps/full-inventory-d9c5-20261111/closure-verification.json).

`inventory.json` links this backlog and annotates the sweep investigation groups
with current failures and accepted outcomes. Historical observations and patch
records remain intact. The frozen sweep and raw evidence are not rewritten.
