# T083 physical-uplink LLDP qualification

**Original T083 passes twice, 10/10 LLDP frames captured by the kernel while OVS owns the DPDK port.** This is fixture correction BF4-PATCH-041, not a device patch or an acceptance exception.

| Run profile | TX wire | RX wire | Kernel capture | Original result |
| --- | ---: | ---: | ---: | --- |
| System Scapy2.7.01, LLDP forwarding enabled | 10 | 0 | 0 | FAIL |
| Unmodified Scapy2.5.0, LLDP forwarding disabled | 10 | 0 | 0 | FAIL |
| Unmodified Scapy2.5.0, LLDP forwarding enabled | 10 | 10 | 10 | PASS |
| Same profile, repeat | 10 | 10 | 10 | PASS |

The original bare Ether expression generates source00:00:00:00:00:00 under system Scapy. The older dependency falls back to a valid interface MAC52:54:00:12:34:56. Its upstream distribution is hash-pinned in `requirements-scapy25.txt`; installed module sources on both DPUs match the archive. No dependency code was patched and system Scapy remains installed.

The test runs on suite-a-dpu, with suite-b-dpu as the external physical-uplink sender. Its SR-IOV setup request is delegated to the attached host through the original helper, resolving sysfs paths on that owner. The dedicated PF0 outer bridge forwards LLDP using bit14, with existing learning/flood flags preserved. No firmware classifier bypass or special packet injection is installed.

All1053 original suite files on all4guests match before/after each control and qualification run. Fixture hashes are also frozen per run. `checks.json` verifies both tap pcaps, matching frames, raw original verdicts and kernel counts. The original upstream script and provider binaries are unchanged. The package remains97e36a3b. `final-health.json` verifies retained identities/disks/resources, package, original provider hashes and representors.

Initial missing-SR-IOV-sysfs setup attempts are preserved under `setup-attempts/` and excluded from qualification. Upstream cleanup logs its host VF name missing on the DPU; this remains visible. The upstream test passes with no ERROR assertions and healthy fixture postconditions.

## Repeat on the retained lab

Install the supplied runner, wire helper, owner adapter and node-specific profiles at their recorded paths. Select the isolated dependency only through the scapy25 profile. With unique evidence labels, run on the outer VM:

```bash
python3 /home/vm/configure-t083-lldp-wire.py apply /home/vm/fixture-checks/t083-wire-UNIQUE
python3 /home/vm/run-t083-uplink.py test-ovs-dpdk-lldp.sh t083-UNIQUE scapy25
```

Reapply LLDP wire forwarding after device/network recreation. `configure-lldp-wire.py restore` accepts `--restore-from` with its saved before.json. The qualified retained wire is left with LLDP forwarding enabled. `run-matrix-v3.py` preserves the complete historical control/pass sequence and paired captures; its paths/labels must be made unique for a new matrix run.

No commit or push was performed. Commit linkage remains empty until separately authorized.
