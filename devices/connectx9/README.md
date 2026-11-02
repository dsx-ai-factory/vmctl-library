# Preliminary ConnectX-9 SuperNIC model

This independent device uses the stock Linux mlx5 driver and rdma-core provider
for a bounded IPv4 RoCEv2 reliable-connected RDMA WRITE example. Each VM has
one NIC attached directly to a managed Ethernet segment. No DPU VM is required.
PCI identity alone does not establish full ConnectX-9 hardware compatibility.

The entrypoint is `cmd/connectx9`. Shared wire fields and RoCE packet encoding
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
runs five WRITEs at each of 256, 4097, and 65536 bytes in both directions,
compares destination bytes with the source, saves evidence, and deletes its
stack on exit. Run from a detached session for durable logs.

`--mmap=/tmp/mock-gpu.bin` supplies registered host memory standing in for GPU
data. The existing mock GPU does not implement data memory, and this fixture
does not attach it or demonstrate CUDA/GPUDirect. Perftest initializes the
source from a patterned payload file; the verifier compares the actual bytes
because the stock tool's payload parser can alter the requested pattern.

See [the validation report](../../docs/connectx9-validation-report.md) and
[the task tracker](../../docs/spectrum-x-todo.md) for capability gaps, GPU
migration questions, and remaining shared-library extraction work.
