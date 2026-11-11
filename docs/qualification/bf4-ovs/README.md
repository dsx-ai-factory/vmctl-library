# BF4 OVS-DOCA qualification inventory

`inventory.json` records the pinned upstream suite, immutable baseline, later runs,
functional investigations, device patches and source/commit mappings. Run
`python3 scripts/bf4-ovs-inventory.py` from the repository root to validate evidence
hashes and regenerate `tests.csv` and `issues.csv`.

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
