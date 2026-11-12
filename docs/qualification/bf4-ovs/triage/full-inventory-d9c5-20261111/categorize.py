#!/usr/bin/env python3
"""Build a local work backlog from the completed, immutable BF4 sweep.

This assigns investigation areas, never changes acceptance, patches evidence,
invokes Git, or treats a historical patch link as a fix for a current failure.
"""
from pathlib import Path
import collections
import csv
import hashlib
import json

P = Path(__file__).resolve().parent
B = P.parents[1]
R = B.parents[2]
S = B / 'sweeps/full-inventory-d9c5-20261111'
SNAPSHOT = json.loads((S / 'verification.json').read_text())
SOURCE = list(csv.DictReader((S / 'full-inventory.csv').open()))
SYMPTOMS = {r['test_id']: r for r in csv.DictReader((S / 'triage.csv').open())}
DATA = json.loads((B / 'inventory.json').read_text())
LATEST = {r['test_id']: (run, r) for run in DATA['runs']
          if run.get('sweep_id') == S.name for r in run['results']}
# Do not discard later fix/commit progress if this initial categorization is rerun.
if (P / 'backlog.json').exists():
    previous = json.loads((P / 'backlog.json').read_text())
    assert all(not g.get('fix_patch_ids') and not g.get('fix_commit_shas')
               and g.get('status') == 'ready_to_investigate'
               for g in previous['work_items']), 'Backlog contains fix progress; update it directly rather than rebuilding initial categories'
ITEMS = []

def item(key, title, area, priority, nums, observation, next_step, paths=(), issues=()):
    ITEMS.append(dict(id=key, title=title, primary_area=area, priority=priority,
                      test_ids=[f'BF4-OVS-T{n:03d}' for n in nums],
                      observed=observation, next_step=next_step,
                      candidate_device_paths=list(paths), related_issue_ids=list(issues),
                      root_cause_confirmed=False, status='ready_to_investigate',
                      fix_patch_ids=[], fix_commit_shas=[]))

M = 'devices/mlx5/shared/model/'
item('F01', 'Live action retirement', 'device_action_lifecycle', 'P1',
     [65,67,81,112,122,125,145],
     'Explicit native active-STC update rejections in seven latest failing tests; nine old-descriptor signatures. T122 and T145 have upstream PASS but supplemental device FAIL.',
     'Start with T125 VLAN RX-push/TX-pop: decode the captured live descriptor and action graph, preserve failing retirement as a focused regression, then implement only the demonstrated safe lifecycle transition. Verify counters and action ownership; do not broadly allow arbitrary live updates. Check each remaining descriptor separately.',
     [M+'hws_stc.go',M+'hws_gta.go',M+'hws_vlan_retire_test.go',M+'hws_decap_retire_test.go'],
     ['BF4-OVS-I015','BF4-OVS-I017','BF4-OVS-I008'])
item('F02', 'Namespace attachment and execution roles', 'fixture_control_setup', 'P1',
     [28,79,95],
     'T028/T095 report namespace attachment failure. T079 reloads helpers and attempts unsupported host-PF switchdev setup before reaching the intended workload.',
     'Capture exact failing namespace operation and errno for T028/T095, plus PF ownership and namespace eligibility. Verify supported device semantics before changing them. Restore per-node role selection for T079 through the lab adapter while retaining original upstream sources and assertions.',
     [M+'vf_vport.go'], ['BF4-OVS-I027'])
item('F03', 'Stack commands and internal assertion compatibility', 'stack_assertion_compatibility', 'P2',
     [51,80,94,97,104],
     'T051/T080 require an exact missing error string. T094 requests unsupported ovs-appctl dpdk/get-mempool-stats. T104 asserts an internal priority number. Prior T097 evidence shows asynchronous offload publication; current run still fails equality.',
     'For T051/T080 record return code and actual failure behavior. Match T094 to a compatible OVS build. For T104 prove behavioral precedence independently. For T097 correlate equality snapshots with publication timing. Keep original FAIL until original assertions pass; diagnostic retries or compatibility proposals do not qualify as device fixes.',
     (), ['BF4-OVS-I009','BF4-OVS-I019'])
item('F04', 'Tunnel ping statistics discrepancies', 'measurement_investigation', 'P1',
     [17,18,20,123],
     'T017/T018/T020 report 11 sent/10 received; T123 reports 19 sent/10 received. Their remaining upstream errors are throughput-only, but strict inventory packet-loss checks fail.',
     'Capture both endpoint packet sequences and ping process timing for each affected case. Compare original -c/-w behavior with packet captures. A previous complete-delivery GRE IPv6 diagnostic does not establish delivery for these cases. Preserve failures until explained and qualified; no loss waiver is authorized.',
     (), ['BF4-OVS-I020'])
item('F05', 'Shared eSwitch and VF LAG activation', 'device_forwarding_feature_candidate', 'P2',
     [1,6,7,8],
     'All four tests stop at VF LAG activation/shared_fdb evidence before the intended OVS workload.',
     'Validate host/DPU bond topology and implement shared multiport LAG lifecycle and forwarding only if that supported topology is missing. Require original activation, traffic, offload and failover checks; advertising capabilities alone is insufficient.',
     [M+'switch_caps.go',M+'remote_caps.go',M+'shared_hws.go'], ['BF4-OVS-I007'])
item('F06', 'Hairpin forwarding and offloads', 'device_forwarding_feature_candidate', 'P1',
     [71,72,73,74,75],
     'Hairpin variants show absent offloads or failed delivery. T071/T072 also fail qdisc setup; T074 uses the corrected CT profile.',
     'Start with basic T073 PF-to-PF and T075. Capture hairpin queue creation, bind and peer port ownership before traffic. Resolve qdisc/role prerequisites for T071/T072 before attributing all five to one device cause; then add CT/VLAN/Geneve coverage.',
     [M+'hairpin.go',M+'bf4_hairpin_test.go',M+'shared_hws.go'], ['BF4-OVS-I031'])
item('F07', 'Meter offload programming', 'device_forwarding_feature_candidate', 'P1',
     [86,87,88,92],
     'Iperf, modify and multi-meter cases fail offload equality; two-eSwitch metering has no offloaded rules/missing rate. Plain meter and no-CT meter cases pass elsewhere.',
     'Use the passing plain meter as a control; capture the first provider rejection and meter/ASO creation/update commands. Separate missing offload from rate-timing assertions, then cover modify, multiple meters and two-eSwitch scope.',
     [M+'meter.go',M+'bf4_hws_meter_test.go'], ['BF4-OVS-I033'])
item('F08', 'Mirror destinations and tunnel fanout', 'device_forwarding_feature_candidate', 'P1',
     [10,116,117,120,136],
     'Cross-eSwitch mirroring and NGN mirroring fail offload count; VF-to-VF Geneve/GRE/VXLAN mirrors have no offloaded rules. Other mirror variants pass.',
     'Compare passing same-switch mirrors with one destination, cross-switch output and tunnel fanout. Capture the first OVS provider rejection and destination ownership. Keep cross-switch topology and tunnel fanout as separate hypotheses.',
     [M+'hws_stc.go',M+'shared_hws.go','devices/mlx5/shared/functionpeer/ports.go'], ['BF4-OVS-I006','BF4-OVS-I035'])
item('F09', 'Two-switch forwarding and CT lifecycle', 'device_forwarding_feature_candidate', 'P1',
     [30,31,90,131,156],
     'Two-switch CT, meter-resize and VXLAN tests fail delivery; T131 also lacks offloaded connections. T030 previously delivered traffic before removing one switch.',
     'Reproduce the smallest two-switch path, capture both switch domains and miss traffic, then compare before/after switch removal. Separate basic destination ownership from CT state and meter resize.',
     [M+'shared_hws.go',M+'steering.go',M+'vf_vport.go'])
item('F10', 'IPv6 CT and tunnel paths', 'device_forwarding_feature_candidate', 'P1',
     [27,54,58,142],
     'IPv6 CT TCP, VXLAN flow split and VXLAN fail delivery; Geneve IPv6 fails offload equality. GRE IPv6 passes functionally on this package.',
     'Compare IPv4 controls with IPv6 neighbor resolution, selectors, encapsulation and return traffic. Locate first packet divergence or provider rejection independently in each case before sharing a fix.',
     [M+'flow_packet.go','devices/mlx5/shared/hws/selector.go','devices/mlx5/shared/hws/encapsulation.go'])
item('F11', 'Fragment forwarding and NAT', 'device_forwarding_feature_candidate', 'P1',
     [24,56],
     'Plain fragmentation and CT NAT fragmentation fail ping delivery. The IPv6 header-modification retirement case is assigned primarily to F01.',
     'Capture first and subsequent fragments in both directions, including CT association and NAT checksum/header changes; compare software path with the intended offloaded path.',
     [M+'flow_packet.go',M+'steering.go'])
item('F12', 'VXLAN flow splitting traffic', 'device_forwarding_feature_candidate', 'P1',
     [55], 'VXLAN flow split reports zero completed traffic.',
     'Capture split-table match and jump programming, counter ownership and first missing packet; distinguish absent forwarding from traffic-tool reporting.',
     [M+'hws_table.go',M+'steering.go'])
item('F13', 'LLDP uplink delivery', 'device_forwarding_feature_candidate', 'P2',
     [83], 'LLDP traffic does not reach the uplink.',
     'Trace the injected LLDP frame through vport admission and uplink output; establish expected handling of the reserved multicast destination.',
     [M+'steering.go',M+'flow_packet.go'])
item('F14', 'Receive queue distribution', 'device_forwarding_feature_candidate', 'P1',
     [99], 'Multi-PMD test observes q0=100, q1=0.',
     'Confirm two active queues and PMD ownership; capture RSS/TIR/RQT programming and hash inputs, then verify packets reach both queues without weakening the original assertion.',
     [M+'steering.go',M+'nic_resources.go'])
item('F15', 'CT scale to 4096 connections', 'device_forwarding_feature_candidate', 'P2',
     [23], 'Original assertion fails to reach 4096 TCP connections with multi-PMD CPU allocation available.',
     'Correlate workload connection establishment with CT allocations and queue progress. Distinguish incomplete TCP setup from a resource limit before increasing capacities. Preserve the 4096 target.',
     (), ['BF4-OVS-I011'])
item('F16', 'Legacy and switchdev transition forwarding', 'device_forwarding_feature_candidate', 'P1',
     [111], 'Legacy-mode toggling leaves a ping delivery failure.',
     'Capture vport, representor, queue and flow ownership before/after each mode transition; distinguish stale state from baseline resource pressure.',
     [M+'vf_vport.go',M+'events.go',M+'shared_hws.go'])
item('F17', 'Multiport management and reset setup', 'fixture_control_setup', 'P1',
     [100,101],
     'Inverse mode cannot resolve a representor/switch ID and fails qdisc setup. Normal mode reports mlxconfig and mlxfwreset failures before packet loss.',
     'Capture each management command and errno, compare requested controls with the emulated BF4 management interface, and verify representor discovery roles. Qualify setup before diagnosing subsequent packet loss as a data-path failure.',
     [M+'switch_caps.go','devices/mlx5/shared/functionpeer/ports.go'], ['BF4-OVS-I034'])
item('F18', 'RoCE UD queue pair creation', 'rdma_queue_pair_creation', 'P1',
     [59,69,147],
     'Geneve/GRE/VXLAN RoCE workloads fail ib_send_bw with Unable to create QP; tunnel steering alone does not explain this.',
     'Reproduce the exact UD QP creation without a tunnel, capture command attributes/status and guest errno, then restore the unchanged tunneled workloads after fixing the first unsupported or invalid operation.',
     [M+'nic_resources.go',M+'rdma.go','devices/mlx5/shared/dpa/qp_command.go'])
item('P01', 'SF management prerequisite', 'missing_prerequisite', 'P2',
     [76,108], 'mlxdevm is missing; SF workloads are not exercised.',
     'Provide compatible mlxdevm through the retained lab configuration, verify access, and rerun the unchanged original SF tests. A tool installation does not imply SF functionality passes.')
item('P02', 'sFlow collector prerequisite', 'missing_prerequisite', 'P2',
     [107], 'sflowtool is missing on the remote endpoint.',
     'Provide the collector on the configured endpoint and rerun the unchanged original test.')
item('P03', 'VF and representor queue configuration prerequisite', 'missing_prerequisite', 'P2',
     [153], 'Required queue-configuration sysfs paths are absent at the execution endpoint.',
     'Resolve endpoint ownership and expected sysfs ABI first; determine whether a lab mapping or supported device/driver interface is needed before rerunning.')
item('S01', 'Instrumented OVS coverage build', 'coverage_skip', 'P3',
     [3], 'Coverage test is explicitly skipped without Bullseye-instrumented OVS, COVFILE and cov01.',
     'Keep skipped unless a dedicated instrumented build is provided; exclude it from functional-fix claims.')

ASSIGNED = {}
for g in ITEMS:
    for path in g['candidate_device_paths']:
        assert (R / path).exists(), path
    for n in g['test_ids']:
        assert n not in ASSIGNED, ('Duplicate primary category', n)
        ASSIGNED[n] = g
EXPECTED = {r['test_id'] for r in SOURCE if r['sweep_acceptance'] not in ('pass','accepted_throughput_failure')}
assert set(ASSIGNED) == EXPECTED, (set(ASSIGNED)-EXPECTED, EXPECTED-set(ASSIGNED))
assert len(SOURCE) == 157 and len(EXPECTED) == 63
ROWS = []
for r in SOURCE:
    tid = r['test_id']
    if tid not in ASSIGNED:
        continue
    g = ASSIGNED[tid]
    run, result = LATEST[tid]
    assert run['id'] == r['run_id']
    ROWS.append(dict(test_id=tid, test=r['test'], acceptance=r['sweep_acceptance'],
                     work_item=g['id'], primary_area=g['primary_area'], priority=g['priority'],
                     symptoms=SYMPTOMS.get(tid,{}).get('symptoms','coverage_skip'),
                     observed_errors=r['errors'], run_id=r['run_id'],
                     evidence_directory=r['evidence_directory'],
                     issue_ids=r['issue_ids'], historical_patch_ids=r['linked_patch_ids'],
                     historical_patch_commits=r['linked_patch_commits'],
                     candidate_device_paths=';'.join(g['candidate_device_paths']),
                     root_cause_confirmed=False, fix_patch_ids='', fix_commit_shas='',
                     next_step=g['next_step']))
COUNTS = dict(collections.Counter(r['primary_area'] for r in ROWS))
GATE = dict(id='G01', title='Preserve fixture validity and investigate resource pressure',
            priority='P1', status='guard_active_root_cause_open',
            related_issue_ids=['BF4-OVS-I036'], test_ids=['BF4-OVS-T011','BF4-OVS-T085'],
            counted_as_current_failure=False, root_cause_confirmed=False,
            observed='Earlier missing PF0 representors coincided with MKey budget exhaustion. Same-package cold restart restored the baseline. The controlled memory repeat and final health probe pass; the exact trigger remains unconfirmed.',
            next_step='Keep current preflight/recovery guard. Build an isolated allocation/lifecycle reproducer with before/after object accounting before changing budgets or declaring a leak fixed.',
            candidate_device_paths=[M+'mkey_budget.go',M+'nic_resources.go'])
BACKLOG = dict(schema_version=1, title='BF4 OVS failure classification and fix backlog',
               source_sweep=str(S.relative_to(B)), device_package_digest=SNAPSHOT['device_package_digest'],
               suite_revision=DATA['suite']['revision'] if 'revision' in DATA['suite'] else json.loads((S/'plan.json').read_text())['suite_revision'],
               source_inventory_sha256=hashlib.sha256((S/'full-inventory.csv').read_bytes()).hexdigest(),
               scope='One fixed emulated BF4 package and the pinned 157-case OVS-DPDK suite. Primary categories are investigation assignments, not confirmed shared root causes.',
               acceptance_counts=SNAPSHOT['latest_outcomes'], primary_category_counts=COUNTS,
               unchanged_acceptance=True,
               patch_tracking='Historical patch links are context only. Populate fix_patch_ids and fix_commit_shas only with a demonstrated fix and exact source/commit evidence. Never infer Git authorization.',
               suggested_order=['G01 (guard remains active)','F01 (T125 first)','F02 and F17 (setup blockers)','F04 (measurement)','F06, F07, F08, F09, F10 (packet/offload features)','F11 through F16 and F18 (focused feature/scale work)','F03 and P01 through P03 (stack and prerequisites)','F05 (shared-LAG implementation)','S01 (optional coverage build)'],
               cross_cutting_gate=GATE, work_items=ITEMS)
(P/'backlog.json').write_text(json.dumps(BACKLOG,indent=2)+'\n')
with (P/'failures.csv').open('w',newline='') as f:
    w=csv.DictWriter(f,fieldnames=list(ROWS[0]));w.writeheader();w.writerows(ROWS)
# The frozen sweep is not rewritten. Add a pointer and current classifications
# to the living inventory, retaining all prior observations, patches and verdicts.
DATA['failure_triage'] = dict(backlog=str((P/'backlog.json').relative_to(B)),
                             summary=str((P/'summary.md').relative_to(B)),
                             per_test=str((P/'failures.csv').relative_to(B)),
                             source_sweep=str(S.relative_to(B)),
                             snapshot_counts=SNAPSHOT['latest_outcomes'], primary_category_counts=COUNTS)
for issue in DATA['issues']:
    if not issue.get('sweep_group'):
        continue
    tids=set(issue['test_ids'])
    issue['triage_work_items']=[g['id'] for g in ITEMS if tids.intersection(g['test_ids'])]
    issue['current_failed_test_ids']=[r['test_id'] for r in ROWS if r['test_id'] in tids and r['acceptance']=='fail']
    issue['current_prerequisite_test_ids']=[r['test_id'] for r in ROWS if r['test_id'] in tids and r['acceptance']=='prerequisite_failure']
    issue['current_accepted_test_ids']=[r['test_id'] for r in SOURCE if r['test_id'] in tids and r['sweep_acceptance'] in ('pass','accepted_throughput_failure')]
    if issue.get('category')=='inventory_untriaged':
        issue['category']='inventory_triaged'
        issue['title']=issue['title'].replace('outcomes awaiting triage','coverage and triage')
        issue['next_step']='Use failure_triage.backlog and triage_work_items for current failing cases; preserve historical observations and accepted outcomes. Work items are investigation areas, not confirmed common causes.'
(B/'inventory.json').write_text(json.dumps(DATA,indent=2)+'\n')
print(json.dumps(dict(categorized=len(ROWS),primary_category_counts=COUNTS),indent=2))
