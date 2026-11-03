# CX9 ingress metadata for stock bridge setup

Stock Linux bridge requires vport metadata matching. CX9 now models per-vport
kernel-owned ingress ACL tables with ALLOW/DROP and a bounded SET-C0 action.
A missing ACL or a table miss permits traffic; an explicit DROP or invalid walk
blocks it. Each vport selects its own root. Host, manager and uplink identities
remain distinct, and host DMA is never accessed by the controller model.

The firmware metadata SET/COPY parser has moved from BF3 into
`shared/mlx5/steering`. BF3 retains its existing policy and HWS-only action
extensions. CX9 accepts only kernel ingress SET-C0 contexts, bounded to 64,
with reference-safe deletion and reset cleanup. FDB and NIC receive tables can
match C0. ESW context explicitly controls C0 passage into manager receive
steering; host/uplink metadata transport cannot be enabled.

## Model validation

Tests cover independent vport roots, metadata-only FDB matching, explicit DROP,
root reset, foreign-vport rejection, DEVX rejection, context capacity and
lifetime, and receive DMA that succeeds only after manager C0 passage is enabled.
Shared parser tests check masked SET/COPY and malformed actions. BF3 and CX9
suites passed after extraction; CX9 race checks and staging tests also pass.

The first stock probe exposed an incorrect MISC2 enable bit in the initial
implementation. The corrected bit is bit 3 (0x8). The captured stock send-to-vport
group combines MISC and MISC2 (0xa); its exact request is retained in
`devices/connectx9/model/testdata/stock-send-to-vport-metadata-group.hex` and
replayed by a model regression test. No driver changes were made.

## Live qualification and papercuts

The `cx9-metabridge2` experiment initialized stock switchdev with metadata, but
bridge attachment failed before a firmware table command: the stock driver
requires a 2^20-slot ingress FDB and a 2^19-slot egress FDB. The model now
advertises and accepts a sparse 2^20-slot FDB index range while retaining the
4,096 installed-rule limit per table and 64-table limit. NIC and ingress ACL
limits remain unchanged. A regression installs and forwards through the last
valid FDB index, rejects an out-of-range index, and checks NIC isolation.

The `cx9-metabridge3` experiment passed the size check, then exposed the
stock bridge table reformat-permission flag. Kernel-owned FDB tables now accept
that permission; unsupported packet-reformat actions still fail atomically.
The exact stock request is replayed in a regression alongside rejected NIC
permission and unsupported flags/actions. Default VLAN attachment still warns
that packet reformat INSERT/REMOVE_HEADER is unsupported. VLAN-aware bridge
forwarding is not qualified; the completed bridge test is untagged.

`cx9-metabridge4` attached both ports but failed all five pings. Guest dmesg
reported host packets arriving with the bridge uplink’s own source MAC. Both
frontends had inherited the same `mac` parameter. The native frontend now
derives a distinct ECPF identity (or accepts `ecpf_mac`), while preserving the
host MAC and shared system GUID. Tests cover role separation, explicit override
and invalid/colliding ECPF addresses. The reusable `bridge` mode in the
switchdev fixture qualifies this fix with withdrawal, rebind and 768 WRITEs.
The earlier hardware-TC/VLAN/RDMA baseline is recorded in
`connectx9-fdb-vlan-report.md` and predates this metadata capability change.

The first wrapper launch lacked a scratch directory; it failed before booting
VMs. The wrapper now stages that directory explicitly. Its bridge setup also
fails immediately on a rejected attachment rather than masking shell errors.

## Completed live qualification

On spark4, unmodified Ubuntu 24.04 ARM64 / Linux 6.8.0-147-generic:

- `cx9-bridgefixture`: stock Linux bridge, 768 WRITEs, all twelve destination
  comparisons; both learned host MAC entries marked `extern_learn offload`.
  Host port detachment gives 0/3 pings; restoration and controller driver
  unbind/rebind recover connectivity and the second 384-WRITE batch.
- `cx9-metasoftware`: stock TC software redirects, the same 768 WRITEs and
  twelve comparisons, rule withdrawal/restoration, driver rebind and nonzero
  forwarding counters.
- Both fixtures explicitly restart networkd and retain host addresses. Both
  exit zero and remove their temporary stacks. Captured dmesg has no kernel
  WARNING/BUG, failed HCA teardown/enable, or duplicate-source-MAC warning.
- Both use native package
  `d123ba9a6079a6ca40f7d1acab5d8b7664946c5be6ab52a460f4083e8ef88c04`.
  Evidence is in `/home/awrenn/tmp/<fixture>/evidence/`, mirrored from
  `/home/dt-admin/<fixture>/evidence/` on spark4.
- `cx9-metahardware` qualified the metadata profile before the MAC fix:
  768 WRITEs, twelve comparisons, VLAN push/pop, rule withdrawal/restoration,
  rebind, and 4,728 hardware packets / 4,764,380 bytes on each TC rule with zero
  software packets. Package
  `75b49b434353656b0d0b61029f95c12d4292f039799d3125fe6e0c8b0a22f8c6`.
  The identity-fixed `cx9-metahwidentity` repeat also exits zero with the
  current `d123ba9a...` package: 768 WRITEs, twelve comparisons, VLAN push/pop,
  withdrawal/restoration, rebind and nonzero hardware counters.
- `cx9-metaecpf` passes the original non-switchdev lifecycle fixture with
  package `d123ba9a6079a6ca40f7d1acab5d8b7664946c5be6ab52a460f4083e8ef88c04`:
  capability/vport checks, host restart, controller driver rebind, 384 WRITEs
  and all six comparisons, plus full controller VM stop/restart. Cleanup exits
  zero; captured dmesg has no kernel WARNING/BUG or HCA teardown/enable failure.

These buffers are registered host RAM (`/dev/shm/mock-gpu.bin`), not physical
GPU memory. No host driver/provider patches or RC recovery changes were made.

Pending: VLAN-aware bridge packet reformat, remote vport statistics, real GPU
DMA, DOCA OVS/ASTRA integration and the actual BF4/CX9 multi-plane profile.
Stock Ubuntu OVS qualification is now complete in the
[OVS and ASTRA boundary report](connectx9-ovs-and-astra-boundary-report.md).

Changes remain local and uncommitted.
