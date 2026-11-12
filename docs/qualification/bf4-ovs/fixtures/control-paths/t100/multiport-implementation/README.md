# T100 multiport implementation progress

T100 passes all original functional assertions on candidate 9, twice. Both
required offload checks are2/2 and both pings have zero loss. The raw upstream
verdict remains FAIL solely for throughput, accepted under the existing policy.
The last complete inventory sweep used baseline package `d9c56fac330b399924675a0167a270fbe3ae11354e3e13af941ae06687119dfa`.
Isolated, uncommitted multiport candidates have now been built and deployed to
the retained VMs without reprovisioning. These candidate runs are distinct from
the historical inventory passes. Source/digest links, raw failures, update
identity checks and local validation logs are retained under `candidates/` and
`../../../../runs/t100-candidate*-case/`. T028/T079 original regressions pass; final health and VM identity/disk checks
pass. Device patch029 and fixture patch030 remain uncommitted. See the
[qualification record](../../qualifications/t100-full-functional.json).

The command controller implements the MPESW subset of CREATE_LAG, QUERY_LAG and
DESTROY_LAG. The model binds it explicitly before probe on BF4 PF0's manager.
Mutations require kernel UID zero; queries can use a valid local user context.
Malformed requests, duplicate creation, backend errors, reset and peer loss are
covered. Bonding and MODIFY_LAG remain unsupported. The configured coordinated backend
also handles CREATE_VPORT_LAG and DESTROY_VPORT_LAG with independent request/ACK
state. NIC aggregation returns slave manager traffic to master-owned receive
queues after eswitch egress; its activation token rejects stale queued frames.

The native peer adapter adds an optional channel between the unique `dpu` and
`dpu-b` attachments of one device. Hosts and ambiguous sibling membership cannot
use it. Each packet carries both current endpoint generations. Mode changes,
reset and disconnect revoke packet admission. Full native queues drop Ethernet
while retaining the control update for a later poll. Receiver callbacks run on
the owning event thread and must consume or copy packet bytes before returning.
No guest DMA address crosses this channel.

| Packet field | Contract |
| --- | --- |
| Operation | Continue at a receiver-owned table, or deliver to a receiver-owned vport |
| Vport | Source vport for continuation, destination vport for delivery |
| Table | Nonzero for continuation; zero for delivery |
| Metadata | 32 bytes of switch metadata, original source vport/VHCA and SQN |
| Register B / flow tag | 32-bit register B; 24-bit flow tag |
| Hop count / work budget | Maximum 8 PF crossings; up to 64 table visits shared across crossings |
| Target lease | Receiver-issued lifetime token; table-ID reuse and mode/reset transitions invalidate it |
| Packet context | Preserve FDB direction, explicit tag state, register B and flow tag |
| Ethernet | 14 through 9,722 bytes |
| Session | Both endpoint generations must match the current handshake |
| NIC aggregation | Manager-only delivery with a separate nonzero vport-LAG activation token |

The channel validates the envelope, sibling identity and both endpoint generations.
It publishes bounded, detached target inventories atomically, with retry under
queue pressure. The receiver checks each target's current lease, ownership and
mode before executing. Ordinary firmware and HWS destination actions can target
only the authenticated sibling's published vports. Source ingress runs once;
receiver-owned host, VF and uplink policy still gates delivery.

Eight new model integration checks cover foreign VF policy, receiver-only DMA,
source ingress DROP, shared-root metadata, session/mode revocation, table-ID
reuse, bounded cross-owner cycles, unknown owners/targets, HWS terminal
DROP/restore, flow tags and role changes. The native round-trip check exercises
actual `functionpeer` and `mpesw` serialization, inventory publication and
receiver callbacks with two separately owned models and guest memories.

The BF4 production setup now wires both manager PFs to the coordinated channel
when configured as a two-plane eswitch. Explicit complete wiring enables the
shared-switch identity and LAG/shared-FDB discovery. Unconfigured models and
CX9 preserve their existing capability profiles. The native integration test
uses actual inline CREATE_LAG/DESTROY_LAG command descriptors: ownership stays
with hardware until both owners acknowledge. Local coverage checks timeout,
reset, slot/queue reuse, DMA failure, command EQ signaling and EQ identity reuse.
These checks do not by themselves qualify Linux driver activation.

A subsequent review reproduced and fixed a rapid-restart handshake bug: a
restarted sibling with a lower random generation could remain disconnected when
membership polling missed its offline interval. Recovery now requires a fresh
local-generation echo. Packet admission pauses while the exchange completes;
old frames and target snapshots stay invalid. The before/after regression logs
and scope are recorded in `restart-recovery-finding.json`.

The staged mode coordinator sends one session-bound request from PF0 to PF1 and
waits for the matching acknowledgment. Both callbacks run on their owner event
thread. Queue pressure retains requests and acknowledgments; repeated requests
reuse the cached result without activating twice. Teardown revokes the local
owner immediately and completes only after sibling revocation. Reset, disconnect
and recovery discard mode authority and require explicit reactivation. A new
regression reproduced an acknowledgment/reset race: reset must invalidate a
successful result that firmware has not yet consumed. Its failing-before and
passing-after evidence is in `mode-lifecycle-finding.json`.

Driver integration findings:

- Candidate 1 stalled before guest boot because repeated unchanged transport
  admission updates re-notified the owning event thread. A failing regression
  reproduced the busy loop; transition-only notification fixed boot in candidate 2.
- Candidates 2 and 3 fail the unchanged test at multiport enable. Kernel tracing
  confirms general prerequisites pass and the installed driver's shared-FDB
  filter rejects zero paired eswitch peers. The driver installs peer slow-path
  and cross-PF representor output rules before creating the LAG.
- Kernel setup rules can be programmed while inactive and execute only in the
  next explicitly authorized activation. The fixed physical host port may be
  configured before a host frontend connects; its current detached target lease
  is resolved on activation. Rules remain subject to owner, session, activation
  and receiver-lifetime checks. Unknown VF targets and userspace setup authority
  remain rejected.

Candidate 6 reaches single-FDB mode and then fails at the previously unsupported
CREATE_VPORT_LAG command. Candidate 7 implements its coordinated lifecycle and
packet path. Local tests verify native command ownership, NIC aggregation,
master-only receive DMA and rejection after teardown/reactivation. Candidate 9 additionally implements the native NIC demux layout captured from
the driver: `lag_master_next_table_id` hands off to an owner-local NIC table.
Demux objects and copied NIC traffic are bound to the vport-LAG activation.
Candidate 9 completes the original functional qualification.

Qualification is complete for this scope. Review the two local patches and
commit mappings when Git operations are separately authorized. Both original
T100 runs retain their raw throughput-only FAIL; no upstream assertion was
changed. The historical157-test sweep and failures from earlier candidates remain
intact. No full new sweep or physical hardware qualification is implied.

`progress.json` records source hashes and validation logs. The full local checks
cover race-enabled MPESW, peer and BF4 model tests, CX9 peer/model regressions,
BF4 frontend tests and vet. These are implementation checks, separate from the
157-test upstream inventory.

Wire references:

- [Linux v7.0 LAG command layouts](https://github.com/torvalds/linux/blob/v7.0/include/linux/mlx5/mlx5_ifc.h)
- [Linux v7.0 multiport activation](https://github.com/torvalds/linux/blob/v7.0/drivers/net/ethernet/mellanox/mlx5/core/lag/mpesw.c)
- [Linux v7.0 LAG prerequisites](https://github.com/torvalds/linux/blob/v7.0/drivers/net/ethernet/mellanox/mlx5/core/lag/lag.h)
