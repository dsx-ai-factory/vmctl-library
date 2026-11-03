# Preliminary ConnectX-9 SuperNIC model

This independent device uses the stock Linux mlx5 driver and rdma-core provider
for a bounded IPv4 RoCEv2 reliable-connected RDMA WRITE example. Each VM has
one NIC attached directly to a managed Ethernet segment. No DPU VM is required.
PCI identity alone does not establish full ConnectX-9 hardware compatibility.

The entrypoint is `cmd/connectx9`. Shared command, memory, queue, Ethernet and RoCE mechanisms
live in `shared/mlx5`; the model owns its capabilities, resources, queues, and
DMA policy. BF3 is a separate model. Legacy mlx5 remains independent.

From the library root, run:

```sh
(cd devices/connectx9 && go test ./...)
(cd shared/mlx5 && go test ./...)
bash devices/connectx9/tests/rdma/run.sh /absolute/path/to/evidence
```

The live test requires the installed `vm` client/daemon, KVM, Internet access
for the Ubuntu image and apt packages, and unused `connectx9-a`/`connectx9-b`
VM names. It stages local sources, creates the two VMs, installs stock perftest,
runs 64 WRITEs at each of 256, 4097, and 65536 bytes in both directions,
uses eight outstanding requests by default, compares destination bytes with the source, saves evidence, and deletes its
stack on exit. Run from a detached session for durable logs.

`--mmap=/tmp/mock-gpu.bin` supplies registered host memory standing in for GPU
data. The existing mock GPU does not implement data memory, and this fixture
does not attach it or demonstrate CUDA/GPUDirect. Perftest initializes the
source using stock default initialization. The destination uses a constant
payload-file sentinel because default initialization can match at both ends.
The verifier requires varied source bytes, checks that the sentinel differs,
and compares actual captured bytes; payload-file parsing can alter a pattern.

See [the validation report](../../docs/connectx9-validation-report.md) and
[the task tracker](../../docs/spectrum-x-todo.md) for capability gaps, GPU
migration questions, and the [shared cleanup report](../../docs/shared-mlx5-cleanup-report.md).

The default profile remains a single host PF. An optional `management: ecpf`
profile now exposes a distinct management ECPF and gates host traffic through
its stock-driver enable/disable lifecycle. Its Ethernet uplink belongs on the
`ecpf` attachment; the managed host exchanges packets over the native peer link.
See the [managed-uplink report](../../docs/connectx9-managed-uplink-report.md).
The ECPF also exposes authenticated, read-only host vport observations; see
the [remote-vport report](../../docs/connectx9-remote-vport-report.md).
The ECPF now owns packet forwarding and a bounded kernel FDB path, including
manager queue delivery. See the [FDB packet-path report](../../docs/connectx9-fdb-packet-path-report.md)
for model tests and the remaining prerequisites for stock switchdev discovery.
Remote list observation and manager event subscriptions are described in the
[vport lists/events report](../../docs/connectx9-vport-lists-events-report.md).
Host vport administrative policy is separate from HCA enable; see the
[policy report](../../docs/connectx9-vport-policy-report.md).
It does not yet provide ASTRA
representors, multi-plane topology, eswitch/HWS engines, subfunctions or hairpin
execution. Unsupported commands remain explicitly rejected.

See the [ECPF report](../../docs/connectx9-ecpf-report.md) and
[ARM64 stock-driver fixture](tests/ecpf/README.md). The ECPF control protocol is
in `shared/mlx5/functioncontrol`; native peer authentication and model policy
remain in this device. BF3 and legacy mlx5 remain separate.

## Out of order recovery

The receive path now buffers up to sixteen reordered packets per QP and applies
DMA in sequence. The sender pipelines eight WQEs with a sixteen-packet window,
uses cumulative ACKs, and retries unacknowledged packets. The host queue may
hold more work; software batches refill as they retire. CQ completion order is
preserved, including under CQ backpressure. This is bounded RoCEv2 recovery,
not a hardware-specific Spectrum-X DDP or plane-balancing implementation.

Run the normal and fault-injected acceptance cases with a host queue depth of 32:

```sh
RC_DEPTH=32 bash devices/connectx9/tests/rdma/run.sh /absolute/path/clean-evidence
RC_DEPTH=32 RC_FAULTS=1 bash devices/connectx9/tests/rdma/run.sh /absolute/path/fault-evidence
```

Fault mode is opt-in through the `rdma-test-faults` device parameter in the
separate fixture manifest. It reorders, duplicates and drops data packets and
drops ACKs. Runtime counters must demonstrate all four injections before the
fixture passes. Normal device/stack operation has no injected faults.

The fixture requires at least 64 iterations to exercise all cyclic buffer slots.
It verifies 4096 receive bytes for each 256-byte case, and the full message for
the 4097-byte and 64-KiB cases. Allocation padding is excluded. The source
buffer remains the oracle because of the documented stock perftest parser issue.

See the [TLA+ model and mapping](../../shared/mlx5/spec/rc-recovery/README.md)
and [recovery report](../../docs/connectx9-recovery-report.md). QPNs are not
recycled within a model instance, and a retired RC QP must be replaced rather
than reactivated. Full hardware lifecycle, retry-parameter and IPv6 fidelity
remain outside this feature's qualification.

The ECPF can query the actual host PF’s current/maximum general HCA capabilities
through authenticated observations. See the [capability report](../../docs/connectx9-host-capabilities-report.md)
for validation and the remaining stock switchdev prerequisites.

Host inventory changes now queue ECPF EQ notifications; ESW context queries
cover manager, host and uplink selectors. See the [discovery report](../../docs/connectx9-eswitch-discovery-report.md)
for the distinction between model event tests and stock live query coverage.

Remote GENERAL_2 and explicit manager-NIC read selectors are implemented; see
the [follow-up report](../../docs/connectx9-general2-manager-report.md).

Manager ESW and uplink administrative states have independent packet-path
gates; see the [local state report](../../docs/connectx9-local-esw-state-report.md).

Port-change notifications retain bounded per-EQ DOWN/recovery state under
backpressure; see the [retry report](../../docs/connectx9-port-event-retry-report.md).

Host CVLAN policy supports insertion-if-absent and stripping in the managed
packet path; see the [CVLAN report](../../docs/connectx9-cvlan-report.md) for
command scope and model versus live validation.

Uplink NIC context queries expose local port MAC/MTU independently of host
observations; see the [uplink context report](../../docs/connectx9-uplink-context-report.md).

ECPF ESW/FDB capability queries describe the implemented bounded subset;
see the [capability and capacity report](../../docs/connectx9-switch-capabilities-report.md).
General management flags default to disabled. The managed device may opt in
with `eswitch_manager: "true"`; only its ECPF gains those capabilities.
The `mac` parameter identifies the host PF. The ECPF defaults to a distinct
locally administered MAC (toggle the final byte by `0x80`); `ecpf_mac` may
explicitly override it with a distinct nonzero unicast address. Both functions
retain the same system GUID derived from `mac`. This prevents a Linux bridge
from treating host traffic as locally sourced on its own uplink.

Host maximum capabilities describe the configured slot even before host boot;
current capabilities still require an authenticated live observation. See the
[boot-order report](../../docs/connectx9-boot-capabilities-report.md).

FDB levels now cover stock mlx5 slow-path table placement independently of NIC
levels; see the [FDB level report](../../docs/connectx9-fdb-level-report.md).

Stock FDB vport destinations may explicitly name the local ECPF VHCA owner;
foreign owners remain rejected. See the [owner report](../../docs/connectx9-vport-owner-report.md).

The ECPF profile omits a separate ECPF representor while preserving the external
host PF representor and physical uplink. Controller-first stock
switchdev initializes with the opt-in profile. Per-vport ingress metadata is
implemented; [stock bridge qualification](../../docs/connectx9-ingress-metadata-report.md)
passes 768 WRITEs with controller rebind and offloaded FDB entries. The [stock forwarding fixture](tests/switchdev/README.md)
exercises representor RDMA and controller driver rebind.
See the [representor profile report](../../docs/connectx9-representor-profile-report.md).

FDB VLAN push/pop and matched-rule counters support stock TC hardware redirect
installation. Packet editing is shared in `shared/mlx5/ethernet`; NIC/DEVX
authority remains unchanged. See the [FDB VLAN report](../../docs/connectx9-fdb-vlan-report.md)
for model and live qualification status.

The opt-in `planes: "2"` profile adds `host1`/`ecpf1` alongside `host`/`ecpf`
and requires `management: ecpf`. The second pair toggles MAC bit `0x40` in the
last byte, uses native port 2 and distinct VHCA IDs, while retaining the common
system GUID. Peer authority, DMA and queues remain isolated per pair. This
provides explicit uplinks for stock Xplane's software pipeline; it does not
claim hardware shared-FDB or multipath offload. See the
[two-plane fixture](tests/xplane/README.md).
