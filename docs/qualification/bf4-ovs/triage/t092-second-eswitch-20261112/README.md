# T092: second-eswitch metering passes twice

The original upstream test now passes twice on unchanged package `3ae3905d`. It initializes an unused PF0 bridge first, then runs traffic through two PF1 meters on `br-phy2`. Both runs obtain 2/2 required offloads and meet the original 400 Mbps target within 10%: 387 Mbps first, 388 Mbps repeat. No device changes or acceptance exception were needed.

| Observation | First run | Repeat |
| --- | ---: | ---: |
| Reported bandwidth, Mbps | 387 | 388 |
| Required/actual offloads | 2/2 | 2/2 |
| Sampled meter 2 dropped packets | 13750 | 13673 |
| Original receiver average, Mbps | Not captured | 388.312 |
| Original received bytes | Not captured | 928907264 |

Both meters have positive packet/byte counters and one associated flow. Historical bare PF1 selectors failed attachment; existing fixture PATCH-028 (`664672c`) supplies explicit PF1 selectors. Existing IP-byte meter support PATCH-042 (`6ba7b21`) is exercised on the second eswitch. The historical T092 run stopped during attachment, so these runs do not isolate byte-meter programming as its original failure. Current PATCH-044 (`9e64de1`) is present in the package; no claim it caused this test's resolution.

The first observer missed transient original iperf JSON before upstream removal; the original rate assertion remains in the suite log. The repeat regular observer saved the original JSON. A supplemental descriptor probe started too late and was stopped once redundant; its nonzero collector exit is retained separately. It did not change the test, provider or traffic.

All 1,053 upstream files on four guests match before/after both runs. Exact device source hashes, retained VM identities/disks/images/resources, representors and original provider binaries pass final checks. Runtime follows the signed PATCH-044 commit using the identical precommit-built source-overlay artifact; no clean committed-tree rebuild or separate signature verification is claimed.

Repeat with fresh labels on the retained outer VM; start the read-only observer concurrently:

```bash
python3 /home/vm/run-control-case.py test-ovs-dpdk-meter-two-esw.sh t092-UNIQUE
python3 /home/vm/observe-t092.py t092-UNIQUE
```

This followup evidence and the latest inventory mapping remain local and uncommitted. PATCH-044 is committed locally with SSH signing; no push was performed. Next current functional failure in test order is T094 (`test-ovs-dpdk-misc.sh`).
