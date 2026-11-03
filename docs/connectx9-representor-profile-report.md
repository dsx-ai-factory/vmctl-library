# CX9 stock representor profile correction

The ECPF profile no longer advertises `ecpf_vport_exists`. The physical uplink
netdev carries ECPF traffic, and the external host PF retains its own
representor. This does not remove the ECPF PCI function or its host-control
interface. General management flags default to disabled. The `eswitch_manager: "true"`
device parameter opts only the ECPF into stock manager discovery. Role and
reset tests verify that host PFs never gain these flags and configuration
survives reset without preserving host grants.

## Evidence

The exact Ubuntu 6.8.0-147.147 source explains the previous crash:
`mlx5_eswitch_vport_has_rep()` registers an additional ECPF representor when
this bit is set, but `mlx5_esw_devlink_port_supported()` does not allocate a
port for that vport. The representor health-reporter path then dereferences
the absent port. The external host PF is supported by both paths.

[Ubuntu devlink-port source](https://git.launchpad.net/~ubuntu-kernel/ubuntu/+source/linux/+git/noble/plain/drivers/net/ethernet/mellanox/mlx5/core/esw/devlink_port.c?h=Ubuntu-6.8.0-147.147)
and [representor source](https://git.launchpad.net/~ubuntu-kernel/ubuntu/+source/linux/+git/noble/plain/drivers/net/ethernet/mellanox/mlx5/core/en_rep.c?h=Ubuntu-6.8.0-147.147).

With only scratch-package general management flags enabled, the controller-only
`cx9-repprobe` experiment entered switchdev with devlink exit status zero.
Stock devlink exposed external controller 1 / PF 0 (`ens18nc1pf0`) and the
physical uplink (`ens18np0`). The health-reporter fault was absent.
Evidence: `/home/awrenn/tmp/cx9-repprobe/evidence/`.

The subsequent `cx9-switchrdma` experiment booted both hosts successfully after
the controller entered switchdev. However, both Linux bridge attachments
failed with `Error checking for existing bridge with same ifindex`. The exact
Ubuntu `mlx5_esw_bridge_ingress_table_init()` requires vport metadata matching;
our profile does not support it. No RDMA success is claimed for that run.
Evidence: `/home/awrenn/tmp/cx9-switchrdma/evidence/`.

[Ubuntu bridge source](https://git.launchpad.net/~ubuntu-kernel/ubuntu/+source/linux/+git/noble/plain/drivers/net/ethernet/mellanox/mlx5/core/esw/bridge.c?h=Ubuntu-6.8.0-147.147).

## Switchdev transfer validation

The `cx9-switchtc` experiment succeeded with stock `tc matchall skip_hw`
redirects between the host representor and uplink. All five pings passed,
followed by **384 RDMA WRITEs**: 64 in each direction at 256, 4097 and 65536
bytes, with all six destination-buffer comparisons passing. Redirect counters
confirmed traffic traversed both software rules. The test and cleanup exited
zero. This validates the representor software path, not bridge or TC hardware
offload. Evidence and reproduction scripts: `/home/awrenn/tmp/cx9-switchtc/`.

Shared mlx5 race tests, BF3/CX9 suites, CX9 model/peer race tests and all three
staging tests passed. Log: `/home/awrenn/tmp/cx9-repprobe/regression-tests.log`.

The new opt-in repository fixture also passed **768 WRITEs** (384 before and
384 after ECPF driver unbind/rebind), with twelve buffer comparisons, stock
switchdev reconfiguration and cleanup. Deleting the host-representor software
redirect produced 0/3 ping replies; restoring it produced 5/5, as did the
post-rebind connectivity check. This run used the real `eswitch_manager`
parameter without scratch model/capability edits. Evidence:
`/home/awrenn/tmp/cx9-switchfixture/evidence/`. The address-persistence follow-up also passed all 768 WRITEs, twelve buffer
comparisons, rule withdrawal/restoration and driver rebind. Both hosts retained
their static addresses through explicit networkd restarts before transfers.
Evidence: `/home/awrenn/tmp/cx9-switchpersist/evidence/`. Both runs used native
package `ba5922c9f37e8d73523e705bffee23b435c2e5ca4a2d200c22d2d4c91c2beed0`.
The follow-up changed guest setup/test scripts only.

## Remaining work and papercuts

- Stock TC `flower skip_sw` redirects return EOPNOTSUPP in both directions in
  the controller-only `cx9-tcprobe` experiment. Its full command trace has no
  rejected firmware steering command for these requests. Trace the driver's
  prerequisite checks before adding capabilities; hardware offload is not
  qualified. Evidence: `/home/awrenn/tmp/cx9-tcprobe/evidence/`.
- Implement ingress ACL metadata tagging, register C0 preservation and matching
  before advertising the capabilities required for stock bridge offload.
- Persist the test IP in stock systemd-networkd configuration: a package-
  triggered network-service restart removed the manual address during the
  first lifecycle run, preventing post-rebind RDMA. Do not count that run as
  a recovery success. The reusable guest setup now writes persistent policy.
- Fix the scratch bridge wrapper: semicolon-separated commands masked failed
  attachment until the later connectivity check. Future setup must fail fast.
- Remote vport statistics remain unsupported. The host MAC query before host
  boot also logs a missing-resource error; representor creation still succeeds.
- The normal profile remains unchanged unless explicitly opted in. Stock
  software still needs controller-first provisioning. A whole-stack startup
  experiment stalled the host in firmware initialization until an explicit
  controller switchdev command granted its HCA; this required intervention
  and is not evidence of unattended concurrent-boot success.
- Mock GPU buffers are tmpfs RAM. Real GPU DMA/address mapping, the two planned
  RTX Pro cards, and DPA/ASTRA/BF4 qualification remain outstanding.

Changes are local and uncommitted.
