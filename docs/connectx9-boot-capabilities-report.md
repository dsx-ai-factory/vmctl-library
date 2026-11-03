# CX9 host capability boot ordering, 2026-11-03

## Reproduced failure and fix

An isolated spark4 experiment enabled eswitch_manager and vport_group_manager
only in a copied package source tree. Stock mlx5 failed initial ECPF probe:
QUERY_HCA_CAP op_mod 0 returned bad resource (5), followed by "Failed to init
eswitch -22". This happened before the host frontend was available and before
the ECPF could grant host ENABLE_HCA.

Linux's mlx5_esw_sf_max_hpf_functions queries the host PF's maximum GENERAL
capabilities during eswitch initialization, even when the configured profile
has zero SFs. Requiring a running host observation for this query created a
boot-order dependency. See [Linux eswitch.c](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/eswitch.c).

The normal model now answers host MAX GENERAL and GENERAL_2 queries from the
configured physical host-slot profile, independently of host frontend presence
or HCA state. Both local host MAX and manager remote MAX use the same profile
definition. It includes the host VHCA identity and RoCE capabilities, never the
ECPF identity. The immutable all-zero GENERAL_2 definition remains shared.

CURRENT queries still require an authenticated host observation with valid
capabilities. An absent host returns status 5; a present but disabled host returns
status 4. Host NIC contexts/lists, administrative observations and host DMA
ownership are unchanged. Host-role access and unsupported groups remain denied.
A future configurable slot profile must update this shared definition rather
than infer hardware limits from a guest's current settings.

This corrects the earlier assumption that all remote capability queries require
live observations. Earlier reports describe the prior behavior. Peer snapshots
still carry maximum fields for protocol compatibility and current-query group
validation; these fields no longer determine the MAX replies.

The production profile still leaves general management capability flags off.
Experimental packages and their enablement edits are confined to scratch copies.

## Validation

Focused model race tests pass. Tests compare local-host and ECPF-host MAX across
never-booted, disabled, enabled, disconnected and reset states; check CURRENT
availability independently; reject malformed/foreign queries; and verify that
an arbitrary observed GENERAL_2 maximum cannot replace the configured maximum.
Existing observed current-capability update tests remain intact.

The shared mlx5 race suite, BF3/CX9 full suites, CX9 model/peer race tests and
three staging tests pass. The fresh normal-profile ARM64 KVM spark4 fixture
passed with stock Ubuntu 24.04 kernel 6.8.0-147-generic, rdma-core 50.0 and
perftest 24.01.0. Host absence now preserves MAX query availability while CURRENT
queries still fail; capability comparisons and host restart checks pass.
All **384 stock RDMA WRITEs** completed (64 per direction at 256, 4097 and
65536 bytes), with all six destination buffer comparisons passing. Driver
unbind/rebind and ECPF VM stop/restart passed. The wrapper exited zero including
VM/network cleanup. The earlier intermittent initial connectivity failure did
not recur; its cause remains unresolved.

The original and corrected management experiments both exit nonzero and clean
up their VMs; they establish the before/after probe behavior and remaining
failures below. No successful management-enabled RDMA run is claimed.

Normal native package: `c70a6ea41d0d95e966b8c63cfb9a41ff552ef07968dd0c85bd025de68e1833f5`.
Remote regression evidence: `/home/dt-admin/cx9-bootcaps/evidence/`.
Local regression evidence/logs: `/home/awrenn/tmp/cx9-bootcaps/`.
Original and corrected experiment scripts, logs and captured early serial/dmesg:
`/home/awrenn/tmp/cx9-managerprobe/` and `/home/awrenn/tmp/cx9-managerprobe2/`.
Their remote fixture evidence is under the corresponding spark4 directories.

## Remaining work and papercuts

- Corrected experimental ECPF probe succeeds and reports three vports. The host
  still waits 120 seconds for firmware readiness and fails probe with -16.
  Host grant/initialization ordering needs investigation; no cause is claimed yet.
- A manual stock `devlink dev eswitch show pci/0000:01:00.0` reports legacy,
  inline-mode none, encap-mode none. Switching to switchdev fails with EINVAL;
  controller dmesg shows CREATE_FLOW_TABLE (0x930), op_mod 0, bad parameter (3),
  followed by "Failed to create slow path FDB Table err -22". The failing command
  fields need capture before choosing a fix. ACL-unsupported warnings also occur.
  These are actual setup failures, not evidence of a table-count exhaustion.
- The corrected experiment does not qualify representors/switchdev or transfers
  with management discovery enabled. The successful RDMA regression uses the
  normal profile with general management discovery disabled.
- Complete representor queue budgeting, ACL/context requirements and stock
  devlink/OVS FDB installation remain open. A 64-table budget is not proof of
  sufficient queue resources.
- The failure occurred during early kernel probe, before fixture package setup.
  Capturing early controller dmesg was necessary while host readiness stalled.
- The earlier intermittent initial connectivity failure remains unresolved;
  bounded failure-time diagnostics stay enabled.
- Kernel-extra installation cost and ACCESS_REG, MAD_IFC/GSI and asynchronous
  CREATE_MKEY/cache failures remain tracked.
- Live regression uses tmpfs mock-GPU buffers and legacy forwarding, with CVLAN
  disabled. Physical GPU DMA, the future RTX Pro cards and GPU address selection
  remain open in `spectrum-x-todo.md`. No DPA/ASTRA/Xplane/BF4 qualification.

Changes remain uncommitted. No direct Git commands or public writes were used.
