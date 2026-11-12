# BF4 OVS-DOCA qualification inventory

`inventory.json` records the pinned upstream suite, immutable baseline, later runs,
functional investigations, device patches and source/commit mappings. Run
`python3 scripts/bf4-ovs-inventory.py` from the repository root to validate evidence
hashes and regenerate `tests.csv` and `issues.csv`. The command also prints
latest acceptance and attempted coverage separately from the immutable baseline.
Full upstream PASS, accepted throughput-only FAIL, explicitly accepted functional FAIL, functional FAIL, skip, and
unrun tests remain separate counts; the inventory is one pinned OVS-DPDK suite,
not a total across every OVS or DOCA test suite.

`tests.csv` reports both the latest upstream verdict and the acceptance verdict.
The authorized throughput exception applies only when functional checks complete
successfully and every traffic stream has a positive completed transfer. Packet
loss, missing offloads, setup failures and lifecycle failures are not waived by
the throughput policy. A
supplemental device failure can therefore keep an upstream PASS unaccepted.

Evidence under `runs/` is preserved byte-for-byte with SHA256 manifests. Source
snapshots under `patches/` associate device package digests with exact file hashes.
A later commit mapping records source equivalence; packages built before the
commit are not represented as clean committed-tree builds. Regression logs retain
before-failing and after-passing checks. Live CX9 qualification is not implied by
shared/CX9 model test results.

Device updates reuse the existing vmctl lab and preserve guest identities and
disks. Raw throughput FAIL results remain visible after acceptance. The original
baseline remains unchanged as new tests are exercised.

Controlled setup/workload experiments are stored as runs with an `experiment`
record and no qualification `results`. Their modified setup, exact source diff
and preserved assertion body are recorded explicitly. They do not change the
original tests’ verdicts or acceptance counts.

The retained lab also records fixture patches separately from device patches.
`BF4-PATCH-014` isolates the upstream remote-helper cache per call;
`BF4-PATCH-015` keeps remote endpoint identities stable across nested SSH hops;
`BF4-PATCH-016` leaves host test-slot VF/VLAN interfaces unmanaged by networkd.
This fixture runs tests from `suite-a`. Per-node config snapshots, network rules,
failed fixture attempts and before/after evidence live under `patches/`.
These adapters preserve the pinned upstream test and helper files and their
assertions. A setup fix does not imply that the exercised device feature passes.

## Full inventory and failure fix backlog

The completed fixed-package sweep has 157 unique tests: 47 full PASS, 47 accepted
throughput-only failures, 58 FAIL, four missing prerequisites and one skip.
The [inventory summary and fix order](triage/full-inventory-d9c5-20261111/summary.md)
records the baseline, category counts and first device target. The
[categorized failures](triage/full-inventory-d9c5-20261111/failures.csv) assign every
unsuccessful or skipped test to one primary investigation area while preserving
secondary symptoms, exact evidence and historical patch links. The
[structured backlog](triage/full-inventory-d9c5-20261111/backlog.json) tracks concrete
next steps and future demonstrated fix/commit mappings. Categories do not alter
acceptance or establish shared root causes.

## Accepted failures

`inventory.json.accepted_failures` records explicit user-approved exceptions,
separate from throughput exceptions and full PASS. Each entry names one test/run,
package digest, suite revision, reason and evidence; later runs do not inherit it.
The raw upstream verdict and failing assertions remain unchanged. Acceptance does
not qualify a patch as verified.

`BF4-ACCEPTED-FAILURE-001` accepts T095's missing partially-offloaded flow.
Its 10/10 ping succeeds, but OVS-DOCA rejects output to `rep-veth0` and the
expected partial-offload flow is absent. Device root cause remains unproven;
[diagnostic evidence](patches/t095-partial-offload/finding.json) is retained.

Current latest counts: **49 PASS, 47 accepted throughput failures, one explicitly
accepted failure, 55 FAIL, four prerequisite failures and one skip** (157 tests).
The completed sweep above remains a historical snapshot. T079 now passes with the fixture correction in
[its qualification record](fixtures/control-paths/qualifications/t079-full-test.json);
T028 regression also passes on baseline d9c5. Next control-path case: T100.

T100 fix commits: device `a53b1412a8c9774867e1a8463c1886bf9fb6274a` (BF4-PATCH-029) and fixture `40bc87f5fdbe70bddf6ed7bb22939931362f0f3e` (BF4-PATCH-030), both locally SSH-signed. The isolated staged device source passes race, ConnectX-9, frontend and vet checks. Runtime qualification remains the precommit candidate9 package, including earlier pending fixes recorded in its source snapshots; these commits do not imply a postcommit package rerun.
