# CX9 remote vport lists and events, 2026-11-02

## Implemented

The host observation now includes all three bounded firmware address lists:
unicast MAC, multicast MAC and VLAN. Each list contains at most 64 entries,
matching the model's existing MODIFY_NIC_VPORT_CONTEXT limit. The shared
`functioncontrol` snapshot stays fixed-size and comparable, so updates coalesce
without retaining caller buffers. Its version-two wire format is 1816 bytes;
decoding rejects invalid counts, nonzero unused bytes, truncation and old-format
messages. Both attachments must run the matching device package.

ECPF QUERY_NIC_VPORT_CONTEXT can return the observed list selected by the
command. It reports the count actually returned within the output buffer, as
the existing local query does. It rejects invalid list kinds and partial entry
buffers. Disconnection invalidates context and lists together. The adapter still
authenticates the sender and handshake nonce; this grants no host DMA access.

The kernel manager can arm its own subscription through the change-event-only
form of MODIFY_NIC_VPORT_CONTEXT for host vport zero. UC, MC, VLAN, promiscuity
and MTU selectors are supported. This does not modify the host's subscription,
MAC, MTU, promiscuity or administrative policy. Other remote writes remain
rejected, as do userspace attempts to arm the manager subscription.

A selected observed change disarms the subscription and queues a one-shot
NIC_VPORT_CHANGE event (0x0d) containing host vport zero. Publication uses the
manager's own EQs, DMA and interrupts on its frontend thread. Full EQs retain
the event and use the existing completion retry timer. Delivery is tracked per
EQ so retrying one full queue does not duplicate a delivery to another. EQ
retirement and HCA reset discard their pending state.

This is an eventually consistent observation protocol. Changes that occur and
revert between coalesced snapshots are not individually reported. Disconnect
withdrawal is not a substitute for ESW_FUNCTIONS_CHANGED lifecycle events.
No switchdev capabilities are advertised by this change.

## Validation

Shared codec tests cover full-size lists and malformed counts/padding. Peer
tests cover authenticated transport of list bytes alongside context, coalescing,
reset and withdrawal. Model tests cover bounded/truncated list reads, every
event selector, unselected changes, one-shot behavior, rearming, independent
host subscriptions, full-EQ retry, no duplicate delivery across EQs, reset and
role/command restrictions.

Shared module race checks, complete BF3 and CX9 suites, CX9 model/function-peer
race checks and the three staging tests pass.

On fresh ARM64 KVM guests on spark4, stock Ubuntu 24.04/kernel 6.8.0-147-generic
and rdma-core passed local/remote UC/MC/VLAN list comparison. Adding
`01:00:5e:00:00:99` with stock `ip maddress` appeared in the ECPF's MC list;
removing it withdrew those bytes. MTU updates, host access denial, host
stop/restart, inventory and driver unbind/rebind also passed. The live VLAN list
was empty; nonempty VLAN lists and maximum capacities are covered by model tests.

Native package: `044b13a29499a2c43c361d992c75416861bc788bccd4c2cf7a03a898582da89d`.
Remote evidence: `/home/dt-admin/cx9-lists/evidence/`.
Local evidence: `/home/awrenn/tmp/cx9-lists/evidence/`.

All **384 stock RDMA WRITEs** completed (64 per direction at 256, 4097 and
65536 bytes), with all six destination byte comparisons passing. ECPF VM
stop/restart revoked and restored traffic. The full fixture, including temporary
VM/network cleanup, exited zero. These transfers still use the legacy forwarding
path and tmpfs mock-GPU buffers, not a programmed FDB or physical GPU memory.

The stock DEVX read-only probe now queries all three lists. The live script
adds/removes a multicast address using stock `ip`, compares local-host and
remote-ECPF bytes, then performs host restart, driver rebind, RDMA and ECPF
restart regression checks. Event delivery is currently model-tested; the live
fixture does not activate the stock eswitch manager or arm its subscriptions.

## Remaining work and papercuts

- The first live attempt passed its initial list comparison, then failed
  because the running fixture script was replaced during execution. This was
  an orchestration error, not a device failure. A fresh rerun with the finalized
  script passed; the failed attempt's evidence is preserved.
- Fresh Ubuntu guests repeatedly download the 123 MB modules-extra package.
  A reusable stock-RDMA test image would reduce this setup cost; no image was
  published as part of this change.
- Implement manager policy operations, including the distinction between HCA
  enable and eswitch administrative state, with host-side enforcement and
  observation. Do not acknowledge arbitrary remote writes without applying them.
- Finish the remote commands, lifecycle events, identity and resource capacities
  required by stock eswitch setup. Then enable the supported capabilities and
  test devlink representor discovery, OVS allow/drop/restore and steered RDMA.
- FDB routing is model-tested; live RDMA still uses the legacy forwarding path.
- The wire format intentionally rejects version one. Mixed device packages are
  unsupported; failure is an absent observation rather than fabricated lists.
- Captured driver logs still contain ACCESS_REG, MAD_IFC and CREATE_MKEY
  failures. Successful RC transfers do not qualify those separate paths.
- Full physical GPU registration/DMA, two RTX Pro cards, exact SPX9 PF/plane
  mapping and existing driver-log failures remain on `spectrum-x-todo.md`.
- No RC ordering/recovery algorithm changed. No new TLA+ claim is made.

The command selectors follow
[Linux 6.8 eswitch event arming](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/eswitch.c)
and [vport list queries](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/vport.c).

Changes are local and uncommitted; no Git commands or public writes were used.
