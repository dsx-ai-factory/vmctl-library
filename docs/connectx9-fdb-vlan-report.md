# CX9 FDB VLAN actions and rule counters

Stock Ubuntu mlx5 rejected even plain TC hardware redirects because
`mlx5_eswitch_add_offloaded_rule()` requires both FDB VLAN push and pop
capabilities before creating any offloaded rule. The `cx9-tctrace` experiment
used stock function-graph tracing to locate that early return; full firmware
tracing showed no rejected steering command for those attempts. This is
separate from the vport metadata requirement for Linux bridge attachment.

[Exact Ubuntu source](https://git.launchpad.net/~ubuntu-kernel/ubuntu/+source/linux/+git/noble/plain/drivers/net/ethernet/mellanox/mlx5/core/eswitch_offloads.c?h=Ubuntu-6.8.0-147.147).
Evidence: `/home/awrenn/tmp/cx9-tctrace/evidence/`.

The ECPF FDB now advertises and implements up to two VLAN pushes and two pops per rule,
plus rule counters. Push prepends an 802.1Q or 802.1ad header; pop removes the
outer tag and leaves untagged packets unchanged. Combined pop/push replaces the
outer tag. Inner tags and payload are preserved. Malformed tag chains,
unsupported TPIDs, reserved VID 4095 and frames exceeding the model frame bound
are rejected or dropped. Second-action capability bits are now set; the second push becomes the outer
tag and second pop requires the first pop.

Packet editing lives in `shared/mlx5/ethernet`, with CX9 policy/command handling
in its model. Rules reparse outer matching fields after edits while preserving
source-port/SQ metadata for subsequent tables. Inputs are never modified in
place. FDB counters count matched packets and ingress frame bytes, including
matched packets subsequently dropped by an edit or unavailable destination.
Kernel FDB ownership and existing counter reference/lifetime checks remain.
NIC tables and DEVX users do not gain FDB VLAN authority.

## Validation

Shared mlx5 race tests, BF3/CX9 suites, CX9 model/peer race tests and staging
checks passed. Focused tests verify wire bytes for push/pop/replacement and
stacked tags, preservation of input and payload, bounded failures, FDB hit
counters, rejected-update preservation, reset cleanup and a two-table
push/match/pop path that requires both header reparse and source-port retention.

Stock hardware redirects now install in both directions: `tc flower skip_sw`
returns zero and reports `in_hw in_hw_count 1` for both rules. Controller-only
probe evidence: `/home/awrenn/tmp/cx9-vlantc/evidence/`. The first two-host hardware run passed 384 stock WRITEs and six buffer
comparisons, plus rule withdrawal/restoration. Driver rebind then failed on
busy counter resources. Evidence: `/home/awrenn/tmp/cx9-hwrdma/evidence/`.
After the corrections below, `cx9-hwfixed` passed all **768 stock RDMA WRITEs**
and twelve destination-buffer comparisons, including 384 after driver rebind.
Stock VLAN push/pop delivered 5/5 replies through the peer VLAN interface;
plain forwarding was restored before RDMA. Hardware-rule withdrawal produced
0/3 replies and restoration produced 5/5. Both final rules report `skip_sw`,
`in_hw`, zero software packets, and 4728 hardware packets / 4764380 bytes.
The counter-output assertion also passed against the archived evidence.
Wrapper exit zero includes VM/network cleanup. Evidence:
`/home/awrenn/tmp/cx9-hwfixed/evidence/`.
Native package: `e8dee30c362ef585a4f82b275c9c025649adfb4e53d986201eb8325aff2c61c5`.
 Previous stock switchdev software-path
RDMA results are documented in `connectx9-representor-profile-report.md`.

## Counter sampling and VLAN parser corrections

The exact stock driver's counter worker aligns query bases to four IDs. The
model advertised `log_max_flow_counter_bulk=0` while implementing up to 128.
With allocated IDs 1 and 2, the worker repeatedly queried only ID 0 and never
advanced to its deletion work. Teardown inventory showed exactly those two
kernel counters and no remaining queues, tables or other resources. The
profile now advertises log 7 and its real 32768-counter capacity. Regression
coverage queries aligned ranges, checks bounds, and verifies that teardown
still rejects live counters and succeeds after explicit deallocation. No
teardown resource checks were weakened. Evidence:
`/home/awrenn/tmp/cx9-counterlife/evidence/`.

[Ubuntu counter worker](https://git.launchpad.net/~ubuntu-kernel/ubuntu/+source/linux/+git/noble/plain/drivers/net/ethernet/mellanox/mlx5/core/fs_counters.c?h=Ubuntu-6.8.0-147.147).

The first VLAN probe failed before firmware with `firmware vlan actions is
not supported`: this driver's VLAN parser passes a zero-based action index to
the helper whose one-tag branch checks for value 1. Consequently even its
first action requires second-tag capability bits. Two-tag edits are now
implemented and tested before advertising those bits; the driver is unchanged.
Evidence: `/home/awrenn/tmp/cx9-vlanrdma/evidence/`.
[Ubuntu VLAN action parser](https://git.launchpad.net/~ubuntu-kernel/ubuntu/+source/linux/+git/noble/plain/drivers/net/ethernet/mellanox/mlx5/core/en/tc/act/vlan.c?h=Ubuntu-6.8.0-147.147).

## Remaining work and papercuts

- Stock TC hardware redirects, one-tag VLAN edits, counters and post-rebind
  RDMA are qualified in this fixture. Two-tag edits are model-tested only.
- Linux bridge still needs ingress ACL/register C0 metadata support.
- Remote vport statistics, full host startup ordering, real GPU DMA and
  DPA/ASTRA/BF4 remain separate outstanding work.

Changes remain local and uncommitted.
