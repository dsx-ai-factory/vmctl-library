# CX9 host capability observations, 2026-11-02

## Implemented

The ECPF supports QUERY_HCA_CAP (0x100) with `other_function=1`, function zero,
for current and maximum general capabilities (group zero). Responses come from
the host model's actual capability arrays, including its host VHCA identity and
current SET_HCA_CAP settings. The manager's Ethernet-only profile is never
substituted for host capabilities. The existing stock mlx5 ABI is unchanged.

The shared VportSnapshot codec now carries these two 256-byte arrays and a
validity bit alongside the NIC observation. Its version-three wire format is
2328 bytes. Both attachments must use the matching package; old snapshot
versions are rejected. Peer membership and the current handshake nonce protect
all observations. Reset/reconnect withdraws observations until a fresh snapshot
arrives. SET_HCA_CAP wakes observation publication. Updates can coalesce under
backpressure; queries report the latest received observation, not a synchronous
cross-function transaction.

An absent host returns status 5, an observed disabled host status 4, invalid
selectors/host-side remote access status 3, and unsupported remote capability
groups status 2. No remote capability writes are added. The ECPF's own HCA must
be enabled for capability queries, as for existing local queries.

The older host-HCA packet gate is now restricted to host ingress and host
destinations. Manager/uplink forwarding and manager receive DMA can continue
with the host HCA disabled. Host packets cannot enter the uplink or manager
queue while disabled, and manager/uplink packets cannot reach that host.
The existing host transport grant and administrative gates remain enforced.

## Validation

The full shared module race suite, BF3 and CX9 suites, CX9 model/peer race tests
and three staging tests pass. Model tests compare local/remote capability
responses, distinguish host/manager identities, update current settings, and
exercise invalid selectors, role restrictions, unsupported groups, disabled
hosts and disconnected observations. Shared codec and peer tests cover the
new fields, wire validation and authenticated transport. Model FDB tests verify
manager/uplink DMA and completion while either host admin policy or host HCA
grant is disabled, including blocked manager-to-host injection.

The fresh ARM64 KVM fixture on spark4 passed using stock Ubuntu 24.04 kernel
6.8.0-147-generic, rdma-core 50.0 and perftest 24.01.0. Read-only DEVX probes
compared all 4096 capability payload bytes for both current and maximum queries
between the host and ECPF, before and after host restart. Remote access from
the host was denied; disconnected host capabilities were withdrawn. Inventory,
vport state/lists, multicast updates, MTU and eswitch-state query checks passed.

All **384 stock RDMA WRITEs** completed: 64 per direction at 256, 4097 and 65536
bytes, with all six destination byte comparisons passing. ECPF driver
unbind/rebind and ECPF VM stop/restart revoked and restored traffic. The full
fixture exited zero including temporary VM/network cleanup. These transfers use
the legacy forwarding path and tmpfs-backed mock-GPU buffers; no live FDB,
physical GPU or capability-write probe is claimed. Expected transient vsock
connection failures during host reboot were handled by the fixture retries.

Native package: `c0d7ff69ea4b24e7bae32f02c890a9def9fec9229c1ade2fc052b5786fb596bb`.
Remote evidence: `/home/dt-admin/cx9-caps/evidence/`.
Local evidence: `/home/awrenn/tmp/cx9-caps/evidence/`.
Local test and live runner logs are in `/home/awrenn/tmp/cx9-caps/`.
Changes remain local and uncommitted; no direct Git commands or public writes
were performed.

## Remaining work and papercuts

- This slice implemented remote general capabilities. A
  [follow-up](connectx9-general2-manager-report.md) adds GENERAL_2. Further
  groups must reflect actual host support if stock setup requires them.
- Stock switchdev remains disabled. A [follow-up](connectx9-eswitch-discovery-report.md)
  adds inventory-change notifications and read-only ESW contexts. Remaining
  manager/uplink NIC/state selectors, ESW context writes and representor
  resources still precede capability advertising and live devlink/OVS validation.
- Manager/uplink forwarding with a disabled host is model-tested; this is not a
  live stock representor/FDB qualification.
- Stock guest logs still need investigation for ACCESS_REG, MAD_IFC/GSI and
  asynchronous CREATE_MKEY/cache failures. Passing RC does not qualify them.
- Fresh guests repeatedly download/install kernel extra modules. A prepared
  test image would reduce test setup time.
- Mock GPU buffers remain host tmpfs RAM. Physical GPU registration/DMA,
  the two future RTX Pro cards, GPU selection/address translation, and the
  hardware PF/port/plane topology remain open in `spectrum-x-todo.md`.
- No DPA, ASTRA, Xplane or BF4 qualification is claimed. RC recovery behavior
  and its TLA+ models are unchanged by this work.
