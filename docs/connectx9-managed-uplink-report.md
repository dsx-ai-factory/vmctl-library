# CX9 ECPF-owned uplink, 2026-11-02

## Boundary implemented

The `management: ecpf` profile now places the Ethernet uplink on the ECPF
attachment. The host PF has no direct Ethernet attachment: its Ethernet and
RoCE frames cross the authenticated native peer link to the ECPF-owned
forwarding path. Standalone CX9 still opens its own Ethernet uplink.

The ECPF forwards between the authorized host PF and Ethernet only while its
host-enable policy permits it. This is a bounded legacy forwarding path inside
the device model. It does not pass packets through the DPU guest network stack,
and does not yet implement FDB rules, switchdev, representor queues or DPA.
The host retains all guest DMA, queues and memory keys. The management frontend
never reads GPU-host memory directly.

`shared/mlx5/peerpacket` contains the packet wire codec harvested from BF3.
Both models use the same framing, function selector and jumbo limits; the
shared package depends on neither the device SDK nor either model. BF3 keeps
its existing routing, control channels and peer protocol. Legacy mlx5 and the
mock GPU are untouched.

CX9's existing function-control endpoint demultiplexes control and packet
messages on its frontend thread. It authenticates the runtime sender and
accepts only function zero. Packet receive storage is a 256-entry FIFO. Full
packet queues drop incoming Ethernet frames while the endpoint continues
processing control messages; they do not hold a control message behind a full
software packet queue. A pending control update takes precedence over new
packet transmission. Bounded receive batches explicitly re-notify the frontend
when there may be more input. Reset, revocation and peer disconnect discard
queued packets. Receive readiness does not suppress transmit eligibility.

Forwarding is bounded in both directions and releases every consumed packet.
A full destination drops Ethernet frames rather than retaining an unbounded
queue. Existing RC retransmission handles network loss. No RC ordering or
recovery algorithm changed; the new transport queue is not a new TLA+ proof of
RC, and future out-of-order recovery work still requires TLA+ validation.

## Validation

Local checks passed: full CX9 module tests; function-peer race tests; BF3 packet
and model suites. Tests cover simultaneous packet/control traffic, overflow
followed by revocation, forged peers, wrong function selectors, jumbo payload
integrity, receive readiness, disconnect cleanup and a congested uplink path.
BF3's existing packet ownership and allocation tests exercise the extracted
codec, including its consuming send path.

## Stock-driver result on spark4

A fresh ARM64 KVM stack completed setup, testing and automatic teardown using
the ECPF fixture wrapper, with names changed from `cx9-ecpf-*` to `cx9-owned-*`
to preserve the earlier lab. No host drivers or providers were patched.
Tested native package:
`sha256:1f6901437d9fe9880ad5c14bbbb023c8401e22977dd2a79dc548a8e928148fbf`.

- A separate runtime-topology check confirmed the ECPF and host share one
  device instance, only the ECPF has a native Ethernet attachment, and the
  standalone peer is another device on the same segment. This check was then
  added to the canonical wrapper; its hook was syntax-checked, and the check
  itself passed against the live stack.
- Stock DEVX inventory succeeded on the ECPF and was denied on the host, both
  before and after controller driver rebind.
- Controller driver unbind/rebind: 5/5 replies → 0/3 → 5/5.
- **384 RDMA WRITEs** after rebind: 64 operations each at 256, 4097 and 65536
  bytes, both directions, queue depth eight. All six destination byte checks
  passed across the host-peer/ECPF/uplink path.
- Controller VM stop/restart: 0/3 while stopped → 3/3 after restart. The host
  VM remained running throughout this test.
- The wrapper finished with `CONNECTX9_ECPF_CONTROL_AND_RDMA_VERIFIED`, exit 0,
  and removed its temporary stack. The earlier lab remains available.

The RDMA buffer is still tmpfs-backed host RAM (`/dev/shm/mock-gpu.bin`), not
physical GPU memory. No DPA, ASTRA service, representor or multi-plane capability
is claimed by these results.

Remote evidence: `/home/dt-admin/cx9-owned/evidence/`.
Local evidence: `/home/awrenn/tmp/cx9-owned/evidence/`.
Full wrapper log: `/home/awrenn/.local/state/codex-tmux/cx9-owned-live4.log`.

## Papercuts and remaining work

- SDK descriptor capabilities cannot depend on runtime parameters. Both native
  roles declare an optional uplink; runtime setup opens it only on the ECPF or
  standalone host. The first boot caught a conditional declaration mismatch.
- After that failed boot, `vm stop`, `vm inspect` and stack cleanup retried the
  failed start before accepting their requests. `vm kill cx9-owned-host`
  cancelled that lab machine's pending start; normal stack cleanup then worked.
  No runtime state files, cached packages or Core code were edited to recover.
- One fresh setup attempt failed on an unrelated `vm` process-discovery race
  while reading a disappearing PID for the stopped NICo lab. Cleanup completed;
  a fresh rerun passed. This remains a Core papercut, not a device fix.
- Existing managed stacks must move their device network attachment from
  `host` to `ecpf`. The current fixture reflects this topology. Merely updating
  a package on the old direct-host topology is insufficient.
- The fixed forwarding path has no vport policy, representor receive queues,
  FDB rule evaluation or packet-drop telemetry yet. Do not advertise
  eswitch-manager capabilities until those paths are implemented and tested.
- Next: remote host vport contexts, switch identity, representor queues and
  shared steering actions. Acceptance requires stock switchdev/OVS discovery,
  allow/drop/restore traffic through the FDB, then verified RDMA transfers.
- Exact PF/port/plane mapping and Xplane qualification remain open. The two
  RTX Pros, real GPU registration/DMA and full reset/quiescence are still TODOs.

Changes are local and uncommitted. No Git commands or public writes were used.
