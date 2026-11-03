# CX9 host vport administrative policy, 2026-11-02

## Implemented

The ECPF now accepts kernel-owned MODIFY_VPORT_STATE (0x751) for host vport zero,
`other_vport=1`, with the eswitch selector (`op_mod=1`). QUERY_VPORT_STATE with
that selector reports the desired administrative state independently of the
host's NIC administrative state (`op_mod=0`). Unknown functions, malformed
commands, unsupported modifiers and userspace policy writes are rejected.

The policy is separate from ENABLE_HCA/DISABLE_HCA. DOWN immediately blocks the
host ingress/egress paths and discards buffered peer packets, while the host's HCA
readiness, firmware inventory, queues and memory registrations remain intact.
Both legacy forwarding and the model's programmed FDB honor this gate. UP and
AUTO allow admission subject to the HCA grant and the existing local port/link
conditions. Full physical forced-carrier semantics are not qualified by this
single-uplink profile.
Manager/uplink forwarding and manager receive DMA remain available while the
host vport is DOWN. Tests explicitly verify this distinction and reject
manager injection into the DOWN host.

The shared function-control State message now carries the HCA grant and vport
policy together (version two, 26 bytes). The endpoint authenticates membership
and the current handshake nonce before applying either. Manager publication is
nonblocking and coalesces under transport backpressure. The host applies the
two fields together on its own frontend and generates its own port-change EQ
notification when carrier changes. All host Ethernet/RoCE data, ACK and retry
traffic passes through the same transport gate; manager code never borrows
host DMA.

Administrative DOWN does not change the host-HCA ready bit. Host resource reset
cannot erase the applied policy. Host reconnect republishes the manager's policy;
HCA grant disable/re-enable preserves it. ECPF HCA resource reset returns policy
to AUTO, and full ECPF reset revokes the HCA grant. A desired policy can be set
while the host is absent; the eswitch-state query then reports operational DOWN.

The command acknowledges acceptance of manager policy, not a synchronous host
application acknowledgement. The manager-side DOWN gate is immediate; host
carrier and observed context converge asynchronously. Intermediate updates may
coalesce. No per-update delivery or persistent policy across manager reset is
claimed. Version-one control messages are rejected rather than treated as an
implicit grant; both attachments must use the matching package.

## Validation

Model tests issue the firmware commands and check DOWN/UP/AUTO, immediate
legacy and FDB enforcement, inventory/HCA separation, policy query, publication,
reset and malformed/unauthorized writes. Host tests check carrier and transport
while the PCI HCA-ready bit remains available, and policy survival across host
resource reset. Peer tests cover full transport queues, immediate queue discard,
reconnect, stale/forged grants, policy restoration and HCA re-enable while DOWN.

The complete shared module race tests, BF3/CX9 suites, CX9 model/peer race tests
and staging tests pass.

The fresh ARM64 KVM fixture on spark4 passed with stock Ubuntu 24.04 kernel
6.8.0-147-generic, rdma-core and perftest. The eswitch-state DEVX query returned
AUTO with operational UP. Inventory, local/remote lists, multicast add/remove,
MTU updates, host stop/restart and ECPF driver unbind/rebind passed.
All **384 stock RDMA WRITEs** completed (64 per direction at 256, 4097 and
65536 bytes), with all six destination byte comparisons passing. ECPF VM
stop/restart revoked and restored traffic. The final full fixture exited zero,
including temporary VM/network cleanup. These transfers use the legacy path
and tmpfs-backed mock-GPU buffers, not an installed FDB or physical GPU memory.

Native package: `48a8bb5b5b88d290cd987383c5c8fec466f37ef4168ab7475c4fc2afa1f64062`.
Remote evidence: `/home/dt-admin/cx9-policy/evidence/`.
Local evidence: `/home/awrenn/tmp/cx9-policy/evidence/`.

The live probe now reads the eswitch-state selector through stock DEVX in
addition to context, lists, inventory and normal NIC state. It does not issue
policy writes: Linux's general DEVX path does not admit MODIFY_VPORT_STATE.
Policy changes are model/transport-tested until stock eswitch setup is enabled.
Do not describe this run as live policy-write or switchdev/OVS validation.

## Remaining work and papercuts

- Follow-up: general host capability queries and the host-only HCA gate are
  now implemented; see [the capability report](connectx9-host-capabilities-report.md).
- At the time of this policy slice, remaining prerequisites included host function capability queries
  (`QUERY_HCA_CAP other_function`), manager/uplink selector handling, relevant
  ESW vport-context operations and ESW_FUNCTIONS_CHANGED lifecycle events.
  Linux eswitch setup reads the host's capabilities before programming its policy.
- Bound queue/table capacity for the representors, then validate stock devlink
  discovery, OVS allow/drop/restore and RDMA through the programmed FDB.
- The follow-up scopes HCA enable as well as vport DOWN to host ingress/egress.
  Live stock representor/FDB qualification is still required.
- Remote MAC/GUID/VLAN policy, spoof checking, trust, rates and full physical
  carrier behavior are not implemented by this administrative-state slice.
- ACCESS_REG/MAD_IFC/CREATE_MKEY failures remain present in captured driver
  logs and require separate work; transfer success does not qualify those paths.
- Physical GPU registration/DMA, two future RTX Pro cards and physical SPX9
  PF/port/plane mapping remain in `spectrum-x-todo.md`.
- No RC sequencing or out-of-order recovery algorithm changed; no new TLA+
  recovery claim is made.

Stock-driver reference:
[Linux 6.8 eswitch vport setup and administrative state](https://github.com/torvalds/linux/blob/v6.8/drivers/net/ethernet/mellanox/mlx5/core/eswitch.c).

Changes remain local and uncommitted. No Git commands or public writes were used.
