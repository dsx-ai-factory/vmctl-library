# ConnectX-9 host PF / ECPF ownership, 2026-11-02

The later [managed-uplink follow-up](connectx9-managed-uplink-report.md) moves
the Ethernet attachment to the ECPF. The initial results below describe the
earlier host-direct topology.

## Implemented boundary

A single CX9 device instance can now expose distinct `host` and `ecpf` native
attachments. `management: ecpf` makes the host depend on the management function;
the default standalone host profile remains available. The stock driver detects
the ECPU initialization bit on the ECPF. Its ordinary ENABLE_HCA / DISABLE_HCA
commands address either its own HCA or the paired host, using the embedded
function selector. Page ownership also uses that selector. Unsupported function
IDs remain rejected.

Each attachment owns its own model, DMA capability, mailbox, queues, and keys.
They share device identity and exchange only bounded host-enable control
messages. The controller cannot borrow a host DMA pointer. The ECPF has a
distinct VHCA ID, does not advertise RoCE/RC, and does not yet advertise eswitch
management. This is a minimal management function, not a full ASTRA interface.

The shared protocol and stale-grant state are in `shared/mlx5/functioncontrol`.
The native membership adapter is CX9-specific, in `internal/functionpeer`;
SDK authentication identifies the authorized sender independently of message
contents. New challenges revoke old grants. Disconnects, manager reset and
ambiguous manager membership close access. An unavailable/full transport cannot
manufacture a successful grant. Runtime callbacks handle all state on the
frontend thread; no cross-VM blocking RPC or shared guest memory is used.

Both Ethernet and RoCE transport pass through the host-enable gate, including
retransmits and ACKs. This does not change RC ordering, retransmission, or DMA
registration algorithms. It is not full HCA reset/quiescence emulation: host
resource state is retained while the management grant is revoked.

## Live result

Separate ARM64 KVM fixture on spark4:

- `cx9-ecpf-control`: ECPF, stock mlx5_core.
- `cx9-ecpf-host`: paired host PF, stock mlx5_core/mlx5_ib.
- `cx9-ecpf-peer`: standalone CX9 transfer peer.

All run Ubuntu 24.04, kernel 6.8.0-147-generic. Packages: rdma-core/verbs 50.0,
perftest 24.01.0+0.38-1build2. No host binaries or drivers were modified.
Native build digest:
`sha256:8017ae492308e6358692a4cee7af799cb3bf679cb153596f31a9a4487af49ef4`.

The ECPF stock driver probe enables the paired host. A normal driver unbind
revokes connectivity; rebind restores it:

| Stage | Actual replies |
| --- | --- |
| Before ECPF unbind | 5/5 |
| ECPF unbound | 0/3 |
| ECPF rebound | 5/5 |

A separate full ECPF VM stop/restart test also passed: 0/3 replies while
stopped and 3/3 after restart, without restarting the host.

After driver rebind, stock `ib_write_bw` completed 64 WRITEs at each of 256, 4,097 and
65,536 bytes, in both directions, with queue depth eight: **384 WRITEs total**.
All six destination-buffer comparisons passed against varied source bytes and
a distinct receiver sentinel. The 256-byte cases verify the complete 4-KiB
cyclic receive region. The other cases verify the full message.

Mock GPU data remains registered host RAM, now explicitly tmpfs-backed. Neither
GPU memory registration nor GPUDirect was tested.

## Validation and evidence

- CX9 `go test ./...`: passed.
- `go test -race ./internal/functionpeer ./model`: passed.
- Shared `go test ./functioncontrol`: passed.
- `python3 scripts/test-stage-connectx9.py`: three tests passed.
- New shell fixture syntax checks: passed.
- Live stock-driver control and transfer checks: passed as above.

Tests exercise stale grants, incorrect sender roles, unauthorized senders,
ambiguous authority, disconnect/reconnect, queue backpressure, embedded-function
selection, host-versus-local HCA effects, and Ethernet/RDMA transport gating.

[Fixture](../devices/connectx9/tests/ecpf/README.md) records commands and scope.
Its stages were exercised individually on spark4; the assembled automatic
create/cleanup wrapper has not yet been rerun as one end-to-end command.
Remote evidence: `/home/dt-admin/cx9-ecpf/evidence/`.
Local evidence: `/home/awrenn/tmp/cx9-ecpf/evidence/`.
Durable logs: `/home/awrenn/.local/state/codex-tmux/cx9-ecpf-*.log`.
The three VMs remain running; the previous Weave lab is unchanged.

## Papercuts and remaining features

1. Ubuntu names the verbs device `rocep1s0`, not necessarily `mlx5_0`. The first
   test attempt failed before transfer; the fixture now discovers the name.
2. Ext4-backed `/tmp/mock-gpu.bin` caused registration to return EFAULT on both
   managed and standalone NICs. `/dev/shm/mock-gpu.bin` registers and transfers
   successfully. This matches Linux 6.8's rejection of writable long-term pins
   on mappings requiring filesystem dirty tracking; see
   [kernel GUP checks](https://github.com/torvalds/linux/blob/v6.8/mm/gup.c).
3. The base Ubuntu image needs `linux-modules-extra-$(uname -r)` for mlx5_ib.
4. Stock logs still report unsupported optional VSC, clock/SyncE, registers and
   GSI/MAD functionality. Those were not advertised or fabricated to silence
   warnings; the bounded RC transfer path passes despite them.
5. The ECPF presently has no packet uplink, host representors, FDB/HWS resources,
   multi-plane mapping, or remote vport context inventory. Consequently it
   cannot yet satisfy DPF ASTRA interface discovery or Xplane startup.
6. Management disconnection currently revokes host connectivity. Full hardware
   reset, in-flight DMA quiescence, manager-independent forwarding persistence,
   and lifecycle semantics still require explicit modelling and qualification.
7. The shared peer-control helper is first consumed by CX9. The inventory
   command encoder is shared with BF3, which retains its richer peer protocol; this change does not merge whole device models
   or create a dependency on legacy mlx5.

Next: implement the real management-side port/host-function inventory and
representors, with shared steering mechanisms and enforced ownership, before
adding the firmware-profile-specific PF/port/plane mapping. A successful ECPF
probe alone must not be treated as an ASTRA- or Xplane-compatible NIC.

## Host-function inventory follow-up

`QUERY_ESW_FUNCTIONS` (0x740) now reports the ECPF's host PF enable policy,
zero active VFs and zero VF capacity. Counts exclude the PF. The disabled bit
tracks the same policy sent by ENABLE_HCA / DISABLE_HCA and is set on
manager reset. It describes firmware policy, not whether the host VM or driver
is connected. This does not yet provide remote vport contexts, representors,
PCI BDF discovery, or eswitch-manager capability advertising.

The response encoder is shared in `shared/mlx5/functioncontrol/inventory.go`
and used by BF3 and CX9. BF3 retains its discovery acknowledgements, VF-count
barrier and function-change events. The legacy mlx5 model is untouched.

The CX9 command dispatcher permits this read-only query from a valid DEVX
context on the ECPF. Unknown or destroyed contexts are rejected, and the host
PF still receives unsupported-command status. The first live test caught that
DEVX's nonzero context ID had been rejected before the inventory handler;
a regression test now covers that dispatch boundary.

Validation uses a small read-only C probe through Ubuntu's unmodified libmlx5,
libibverbs and kernel DEVX interface. It is test instrumentation, not a driver
or provider replacement. ECPF verbs registration requires mlx5_ib even though
RoCE is disabled on that management function; its device name is `rdmap1s0`
on this lab, versus the host's `rocep1s0`. The fixture discovers both names.

Loading mlx5_ib on the ECPF exposed a second lifecycle bug: XRC SRQs and RMPs
were allocated independently starting at ID 1. Linux stores both kinds in one
SRQN-indexed xarray, so the second resource replaced the first entry. Driver
unbind then hit `mlx5_cmd_destroy_srq` warnings, leaked dependent CQ/PD/XRCD/EQ
resources, and failed TEARDOWN_HCA; a subsequent bind failed ENABLE_HCA.
The fix assigns disjoint bounded ranges through `shared/mlx5/queue`, consumed
by both BF3 and CX9. The lifecycle tests now keep both resource kinds alive at
the same time and destroy them independently. The old tests had created and
destroyed them sequentially, missing the collision. No kernel workaround or
relaxed teardown validation was introduced. See
[Linux SRQ create/destroy](https://github.com/torvalds/linux/blob/v6.8/drivers/infiniband/hw/mlx5/srq_cmd.c).

Unit validation covers malformed requests, short replies, role restrictions,
DEVX context lifetime, enable/disable/reset policy, and BF3 model regressions.

## Hardware contract sources

DPF explicitly selects E/W ASTRA NICs using a PCI address of one of their ECPFs
and a controller number for host-function representors:
[DPF DPUServiceInterface](https://networking-docs.nvidia.com/dpf/26.8.0/dpuserviceinterface).
Linux's ECPF driver uses host ENABLE_HCA/DISABLE_HCA even before eswitch-manager
support is enabled:
[Linux 6.8 ECPF lifecycle](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/ecpf.c).
These establish the implemented first boundary, not the full BF4/CX9 profile.

No RC recovery behavior changed; existing TLA+ recovery work was not expanded.
Any new out-of-order/plane recovery algorithm still requires TLA+ validation.
No Git operations or public writes were performed. Changes are uncommitted.

## Inventory follow-up validation on spark4

Native package:
`sha256:26a67334986f6607b45db6ae83cca7b845b634cf0527afe0faa4720af13566ea`.
The three existing lab VMs were updated through `vm stack up --force`; disks
were preserved. BF3's model regression suite passed locally; the BF3 live lab
was not updated by this follow-up.

- ECPF DEVX query: status 0, PF enabled, active VFs 0, total VFs 0.
- Host DEVX query: status 2 (unsupported), including after controller rebind.
- ECPF driver unbind/rebind with mlx5_ib loaded: 5/5 → 0/3 → 5/5 replies.
- No kernel WARNING, resource-busy teardown, or failed HCA-enable messages in
  the captured controller log after rebind.
- 384 stock RDMA WRITEs after rebind, 64 iterations each at 256, 4097 and
  65536 bytes in both directions, with all six destination byte checks passing.
- Full ECPF VM stop/restart: 0/3 while stopped, 3/3 after restart, without
  restarting the host PF. The three VMs remain running for inspection.
- Shared helper tests, complete CX9 module tests, BF3 model tests, staging tests
  and fixture shell syntax checks passed.

Evidence on spark4: `/home/dt-admin/cx9-ecpf/inventory-evidence/`.
Local copy: `/home/awrenn/tmp/cx9-inventory/evidence/`.
Complete run log: `/home/awrenn/.local/state/codex-tmux/cx9-inventory-live3.log`.
The saved failure log `srq-collision-dmesg.txt` documents the pre-fix SRQ
collision; `control-after-rebind-dmesg.txt` records the clean teardown/rebind.
The new C probe uses the stock DEVX API; it adds no driver or provider patch.

## Next management boundary

Before enabling CX9 eswitch-manager capabilities, move the managed profile's
Ethernet uplink ownership to the ECPF and transport host packets over the
native peer link. Keep guest DMA, queues and memory keys on their owning PF.
Extract the bounded packet/control multiplexing mechanism from BF3 into the
mlx5-specific shared library; do not import the BF3 model into CX9. Control
messages must remain serviceable under packet backpressure, and peer identity
must be checked before applying either kind of message.

Then add the host vport context, shared switch identity and real representor
queues, followed by the minimum shared FDB forwarding actions. The acceptance
check is stock switchdev/OVS discovery plus an actual allow/drop/restore traffic
test through that FDB, followed by verified RDMA transfers. Only then proceed
to the chosen multi-plane profile and Xplane. This preserves a measurable
boundary between management inventory and management-controlled forwarding.
