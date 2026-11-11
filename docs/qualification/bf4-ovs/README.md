# BF4 OVS-DOCA qualification inventory

`inventory.json` records the pinned upstream suite, immutable baseline, later runs,
functional investigations, device patches and source/commit mappings. Run
`python3 scripts/bf4-ovs-inventory.py` from the repository root to validate evidence
hashes and regenerate `tests.csv` and `issues.csv`. The command also prints
latest acceptance and attempted coverage separately from the immutable baseline.
Full upstream PASS, accepted throughput-only FAIL, functional FAIL, skip, and
unrun tests remain separate counts; the inventory is one pinned OVS-DPDK suite,
not a total across every OVS or DOCA test suite.

`tests.csv` reports both the latest upstream verdict and the acceptance verdict.
The authorized throughput exception applies only when functional checks complete
successfully and every traffic stream has a positive completed transfer. Packet
loss, missing offloads, setup failures and lifecycle failures remain open. A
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
