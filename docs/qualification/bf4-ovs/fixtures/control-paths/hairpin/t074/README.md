# T074 VLAN/Geneve/CT hairpin

The original T074 creates an OVS internal `vtap-br-phy` on the DPU, then configures
its IP from the test host. Its space-containing physical-bridge OpenFlow rules
also cross a remote shell through a wrapper that loses argument boundaries.
The baseline consequently has no completed traffic or required offloads.

Fixture036 recognizes that vtap as a DPU-owned software interface specifically
for T074, routes its ifconfig operation to the owner, propagates configuration
failures, and scopes intact OpenFlow argv transport to this test. The upstream
script and assertions are unchanged; the candidate9 device package is retained.

Both corrected original runs pass5/5required DOCA flows and complete positive
TCP traffic. Captured Geneve zone5 established-flow counters are positive. Only
the allowed throughput threshold fails; raw FAIL remains explicit.

The upstream `__ovs_using_ct` helper matches only `-ct-`, so the `-ct.sh` suffix
does not run its optional CT-count check. The read-only observer in the repeat
independently samples `dpctl/offload-stats-show` and `br-int` OpenFlow counters.
It observes6bidirectional CT connections (expected at least5) and3890packets
on established CT rules. The first run has flow evidence but no CT-count sample.
The harness observer does not replace or modify an upstream assertion.

See `qualification.json`, `source.json`, `local-checks.log`, the archived observer
and regression driver, and raw run manifests. Fixture036 is committed. This
is retained emulated-BF4 qualification, not physical hardware qualification.

Local fix commits: `BF4-PATCH-036` → `11dc3291b99d274aa093f3ea8c0fda1d54a9990a`. Qualification used the exact precommit source.
