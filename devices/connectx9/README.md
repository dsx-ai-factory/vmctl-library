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

The model is a single host PF. BF3 embedded-CPU control, subfunctions,
eswitch/HWS engines and hairpin execution have been removed. Unsupported
commands remain explicitly rejected; this is a deliberately bounded profile.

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
