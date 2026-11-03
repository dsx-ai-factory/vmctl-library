# Stock Xplane controlling two modeled CX9 planes

## Result (2026-11-03)

Stock Xplane 3.5.0041 accepted two genuine modeled uplinks in one topology group
and its maintenance API selected the packet path. Stock `ib_write_bw` completed
768 RDMA WRITEs: 64 operations × three sizes (256/4097/65536 bytes) × two
directions × two selected planes. All twelve destination-buffer comparisons
passed. This runs below the firmware interface without a BF4 BFB.

DOCA OVS 3.5.0052-1 runs the system/software datapath. Neither `doca-init` nor
`hw-offload` is enabled in this qualification. No host driver, RDMA provider,
Xplane binary or OVS binary was patched. This is not hardware PLB, DPA execution,
real BF4 qualification or live RC connection failover.

## Model and topology

`planes: "2"` adds an explicit second host/ECPF pair to one native instance.
The first pair remains `host`/`ecpf`; the second is `host1`/`ecpf1`. Native ports
are 1/2 and VHCA IDs are host 1/3 and ECPF 2/4. Every frontend has its own DMA,
queues, keys, capabilities and function-control authority. Peer discovery filters
by the exact paired port; a valid nonce from another plane grants no authority.
All four functions retain a common system GUID. Plane 1 toggles final MAC bit
`0x40`; manager defaults additionally toggle `0x80`. Cross-plane MAC collisions
are rejected. Single-plane operation remains the default.

The controller sees `ens18np0` and `ens19np1`, with external-host representors
`ens18nc1pf0` and `ens19nc1pf1`. Xplane reports planes 0 and 1 in group `cx9`.
OVS connects host representor 0 through a patch-port downlink to the Xplane
bridge. The second host PF exists but is not the RDMA endpoint in this test.
Two separate Ethernet segments terminate on independent peer NICs, each in its
own Linux network namespace. This deliberately tests separate new connections
per plane; the peer QPs are not a shared remote multipath endpoint.

## Evidence

- 768 stock RDMA WRITEs and twelve byte comparisons passed, using Ubuntu 24.04
  ARM64, Linux 6.8.0-147-generic, rdma-core 50 and perftest 24.01.
- Plane 0 active: 5/5 pings, five requests captured on plane 0, zero on plane 1.
- Plane 1 active: 5/5 pings, five requests captured on plane 1, zero on plane 0.
- Both maintenance flags true: 0/5 replies. Both restored false: 5/5 replies.
- Xplane restart preserved plane 0's maintenance flag; topology was rediscovered
  and 5/5 pings passed through the remaining active plane. Flags restored after.
- CX9 and shared mlx5 race suites, BF3 tests and three staging tests passed.
  Plane tests cover identity/reset, owner rejection and authority isolation.

Maintenance changes OVS CFM liveness; the fast-failover groups need not change
structurally. Static flow dumps alone therefore do not establish whether a
maintenance request affected forwarding. Packet captures and byte verification
provide the actual datapath evidence.

Evidence is at `/home/dt-admin/cx9-planeprobe/evidence` on spark4 and
`/home/awrenn/tmp/cx9-planeprobe/evidence` locally. Durable job logs are in
`/home/awrenn/.local/state/codex-tmux/cx9-planeprobe-*.log`.
The checked-in fixture is [tests/xplane](../devices/connectx9/tests/xplane/README.md).
Changes remain local; no Git commands, commits or pushes were performed.

## Papercuts and remaining work

- Changing the peer's Linux MAC does not update the MAC checked by the modeled
  RDMA receive path. An initial common-MAC fixture reached TCP negotiation but
  failed RDMA completion. Restoring configured MACs and refreshing neighbor
  discovery fixed the test. Qualify mutable RDMA MAC/GID identity separately.
- Bridging both peer planes reflected broadcast traffic. Separate peer network
  namespaces avoid that loop and make captures unambiguous.
- SDK descriptor discovery visits all registered ports without runtime params.
  Parameter-dependent port validation must happen on attachment, not metadata
  generation; otherwise adding opt-in ports breaks the build descriptor.
- Start Xplane after OVS. Restarting OVS under an already-running Xplane left a
  disconnected backend in the initial setup; restarting Xplane recovered it.
  Automatic OVS reconnect still needs its own qualification.
- Plane summary can remain UP while maintenance is enabled. Use maintenance
  readback and packet evidence rather than interpreting health as admin intent.
- The fixture's service setup is currently a documented multi-step procedure;
  dependency downloads and ARM64 binary extraction are not fully packaged.
- Hardware DOCA datapath, shared cross-VHCA FDB, hardware multipath selection,
  remote-failure protocol and DPA programs remain unqualified. Cross-plane FDB
  owner selectors still reject; no unsupported shared-FDB capability is claimed.
- Existing-connection failover requires a common remote RC endpoint and an
  explicit recovery model; use TLA+ for any out-of-order recovery change.
- Buffers are perftest-populated host RAM mapped from `/dev/shm/mock-gpu.bin`.
  Attach the two RTX Pro GPUs later and qualify real GPU registration/DMA,
  memory ownership, peer addressing and stock CUDA/GPUDirect software.
