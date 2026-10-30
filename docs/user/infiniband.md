<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# InfiniBand device

The experimental InfiniBand component models a direct connection between two
single-port ConnectX-5-compatible HCAs (`15b3:1017`, PCI class `0207`). Each HCA belongs to a separate VM. The device
uses vmctl's authenticated attachment transport for IB traffic; a separate
Ethernet network carries test coordination.

This is an experimental direct-link implementation. The ARM64 standalone
workflow has passed with stock Linux drivers, OpenSM, RC/UD transfers, selected
memory-protection checks, and endpoint restart. See the
[recorded validation](#recorded-validation) for the tested profile and the
[implementation and acceptance contract](../../devices/infiniband/README.md)
for the broader qualification gates, including isolation and fault injection.

## Source ownership

- `vmctl-library/devices/mlx5` owns the device, including the `cmd/mlx5-ib`
  entrypoint with fixed attachment ports `a` and `b`.
- This repository owns the device documentation and acceptance contract.
- [vmctl-examples/examples/infiniband](https://github.com/NVIDIA-dev/vmctl-examples/tree/main/examples/infiniband)
  owns the guest image, two-VM stack, and executable acceptance workflow.
- vmctl core owns the native PCI/DMA/interrupt SDK and lifecycle facilities.

The example declares one logical cable device and binds one port to each VM.
There is no Ethernet `network` binding on either HCA. The stack adds no schema
fields, and the initial fixture does not need a DPU or RShim.

The firmware profile retains the XRC capability bit because the stock driver
uses reserved XRCD handles during initialization. XRC data QPs remain explicitly
unsupported. Likewise, the driver's default shared-receive resources exist for
initialization; this does not provide application SRQ data traffic.

The data path supports RC SEND/RECV, RDMA READ/WRITE, and UD unicast, including
local delivery between QPs on one HCA. RC messages are limited to 1 MiB and
segmented at the QP's MTU; UD messages must fit the active port MTU. Supported
MTUs are 256 through 4096 bytes. The device advertises 64 QPs, including kernel
and management reservations, and bounds buffered requests and read replies to
8 MiB per HCA, with separate bounded packet queues. Application capacity is
therefore lower than the total resource limits.
Global routing headers, multicast, immediate-data operations, remote atomics,
IPoIB, and RDMA CM are outside this profile.

## Prepare the host

Use an amd64 or arm64 Linux host with readable/writable `/dev/kvm`, the managed native
device frontend, Go and the device build prerequisites, and the installed `vm`
in `PATH`. Confirm that this client matches the running user daemon. If the
service specifies `VM_STATE_DIR`, export that same value for the workflow. The fixture
checks that identity and runs `vm doctor`; it refuses TCG and does not replace
the host daemon. Changes to core or its SDK must use the disposable nested-KVM
development workflow described by vmctl's repository guidance.

Build or import the native parent `library/ubuntu-26.04-amd64:latest` or
`library/ubuntu-26.04-arm64:latest` image first. The scripts select the matching
`infiniband/guest-amd64:latest` or `infiniband/guest-arm64:latest` fixture from
the host architecture. ARM hosts also need `/usr/share/AAVMF/AAVMF_CODE.fd` and
the matching variable-store firmware file. Each image installs stock
`mlx5_core`/`mlx5_ib` kernel support, rdma-core/libmlx5, OpenSM, InfiniBand
diagnostics, and perftest. OpenSM is masked as a boot service so the fixture can
observe a fresh subnet before starting an SM. No driver or verbs-provider
substitute is installed.

The current image recipe follows the Ubuntu archive and records the installed
package versions inside the image. It is a development fixture, not a frozen
compatibility baseline. Before publishing acceptance results, freeze the chosen
parent image and package inventory and record their exact hashes/versions.

## Build and run the standalone fixture

Use the examples repository's source workspace with explicit checkouts while
these changes are unmerged. The wrapper composes core, library, and example
sources without changing their recorded dependency pins:

```sh
cd /absolute/path/vmctl-examples
VMCTL_LIBRARY_SOURCE=/absolute/path/vmctl-library \
VMCTL_CORE_SOURCE=/absolute/path/vmctl \
./source-workspace -- bash -ceu '
  bash examples/infiniband/build.sh
  bash examples/infiniband/test.sh
'
```

Image builds reuse valid caches. Before invoking `vm image build`, `build.sh`
copies the single authored `guest/conformance.c` into the selected build
context's ignored `inputs/` directory. Each context then contains all its own
inputs, and its image recipe compiles the probe against stock libibverbs inside
the guest. No host-built probe binary is substituted.
The wrapper holds its source-workspace lock for the whole command so concurrent
runs cannot replace sources during an active test. The commands use the default
user state directory or the caller's `VM_STATE_DIR`.

The fixture refuses to reuse an existing `infiniband` stack or either VM name
(`infiniband-a`, `infiniband-b`). It owns the VMs it creates and removes them on
success, failure, or interruption, including partially completed startup. A
cleanup failure makes the run fail and appears separately in its report.

## What the acceptance workflow checks

1. Verify real sysfs, uverbs, and umad interfaces with the IB link layer, distinct
   port GUIDs, and a cold-start state that is not ACTIVE. Capture kernel module
   and userspace versions, PCI discovery, and `ibv_devinfo` output.
2. Start stock OpenSM on HCA A's discovered port GUID. Wait for it to report
   `SUBNET UP` and for both ports to become ACTIVE with distinct usable LIDs.
   Both conditions share a 90-second deadline: OpenSM can activate ports before
   completing the sweep and writing its success record.
3. Run stock `ibv_rc_pingpong -c` in each direction, in polling and completion
   event modes, for 1, 1024, 4096, and 4097-byte messages. Both processes must
   exit successfully and report all 1,000 iterations and the expected bytes.
   TCP over management Ethernet exchanges connection metadata; payloads use
   the emulated RC QPs.
4. Run the compiled `ib-conformance` probe in both directions. RDMA WRITE and
   READ verify all 8 KiB of the registered buffers after a 1 KiB transfer at an
   unaligned offset crossing a page boundary. UD verifies the payload, receive
   length, and 40-byte reserved prefix with `IBV_WC_GRH` clear; this profile does
   not generate a valid GRH. Negative scenarios exercise invalid lkey/rkey,
   stale rkey, missing remote read/write permission, cross-PD access, an
   out-of-range write, and an incorrect UD Q_Key. Each requires the expected
   error completion or drop and verifies that unauthorized memory is unchanged.
   The stale-key case attempts access while the MR is deregistered, then creates
   fresh QPs and verifies a new registration using its returned rkey. A stock
   driver's MR cache can reuse the same full key after re-registration; the test
   records both keys without assuming they differ.
   Each scenario uses fresh resources and bounded waits. The harness verifies
   that the image's recorded probe source matches the working source, and that
   its installed binary matches the recorded build hash.
5. Save the old native and guest logs, stop only endpoint B, and require A to
   observe a non-ACTIVE port with its physical link down within 30 seconds.
   Start B again with KVM and allow up to five minutes for a guest command over
   SSH to succeed, retaining connection-attempt logs. Both node and port GUIDs
   must remain stable. The existing OpenSM in A must restore both ACTIVE ports
   and record a new successful sweep within 90 seconds. Fresh bidirectional RC
   polling/event tests and RDMA WRITE/READ/UD payload checks must then pass.
   Preserve native logs from both sides of the restart.
6. Query each HCA's standard and extended performance-management counters
   before and after traffic. Extended transmit/receive packet and data counters
   must increase. Each guest also queries its peer's discovered LID and requires
   nonzero extended counters. The firmware MAD handler supplies complete PMA
   replies from the model's counters; counter-clear SET requests are unsupported.
7. Retain kernel/SM/native/serial logs and the structured report, then remove the stack and
   check that both VM names are absent.

The workflow covers parts of discovery, subnet bring-up, messaging, remote
memory, and protection. It does not claim the full IB-01 through IB-08 acceptance
contract. Injected loss, resource exhaustion, reset during in-flight transfers, coexistence,
independent-fabric isolation, and the remaining boundary/concurrency cases still
require their own guest tests. IPoIB/RDMA CM and higher-level applications are later
milestones; perftest throughput is not a physical performance claim.

Each run writes `examples/infiniband/output/<UTC timestamp>/report.json` in the
composed workspace and the exact command logs. `source-snapshot.json` records
fresh SHA-256 hashes of the device and fixture working source used by the run;
`workspace-composition.json`, when present, records the starting repository
revisions separately. The composition file alone does not identify later staged
source edits. Pass `--output /absolute/new-directory` to `test.sh` to choose a
different artifact directory. Keep failures and their logs when investigating.

The component accepts attachment parameter `log_level` with values `off`
(default), `error`, and `debug`. Debug records firmware command metadata and a
bounded request prefix in the native runtime log; it does not record RDMA payload
buffers. The harness reads the current runtime log path from `vm ps --format
json`, saves at most the last 16 MiB of each fixture VM's log, and records any
truncation before removing the stack. `vm logs` supplies the separate serial
console log.

The example's host-safe harness checks can run without KVM:

```sh
python3 examples/infiniband/tests/harness/test.py
```

They verify cleanup ownership, result validation, safe native log collection,
and source snapshot behavior; they do not
execute a VM or establish guest compatibility.

Run the device module's regression checks from `vmctl-library/devices/mlx5`
on Linux with the repository's pinned SDK dependency initialized:

```sh
go test ./...
go test -race ./model ./ib/...
go vet ./...
```

These include the existing Ethernet model tests and deterministic IB tests for
segmentation, retries, keys and permissions, stale sessions, queue limits,
completion ordering, local delivery, and reset behavior. They complement the
guest workflow; live Ethernet coexistence and the remaining qualification gates
still need separate runs.

## Recorded validation

On 2026-10-30, both stack manifests passed `vm stack validate` on an ARM64 Linux
host. Seventeen harness tests passed on macOS and Linux. The fixture's host
preflight confirmed the matching managed client/daemon and native KVM. The
ARM64 guest image built successfully; the amd64 image has not been built or
guest-tested. The installed client/daemon revision was
`6f782dc600f4777a46efe732d93037df6eca3d6a` (state schema 51); the device used the
library's pinned SDK dependency `e220a9ae17b443f68403ebcab3ebf473c27ce655`.

The final standalone run, `probe-08`, passed all 36 reported checks and cleanup:

- Stock HCA discovery, cold-start non-ACTIVE state, and OpenSM `SUBNET UP` with
  distinct LIDs 1 and 2.
- Twenty content-checked RC ping-pong runs, including polling and completion
  events in both directions and four runs after restart.
- Twenty-eight paired verbs scenarios: RDMA READ/WRITE and UD integrity,
  selected protection failures, and fresh positive transfers after restart.
  Revoked-key checks also verified successful access after re-registration.
- Increasing local PMA counters and valid counter queries to each peer's LID.
- Endpoint A observing link-down when B stopped, stable node/port GUIDs,
  OpenSM resweep and reactivation, and successful fresh transfers.
- Complete native/kernel/SM/serial log collection and removal of both fixture
  VMs and their stack. The original 14 host VMs remained unchanged.

The full Linux device-module tests, `go vet ./...`, and model/IB race checks
passed. All 451 device source files in the successful run match the local
implementation. The composed device/fixture source snapshot SHA-256 is
`e0babef30f45a6df3b049825476e530ad13653452c2cbde9c2a6f836cabc728a`;
the `probe-08/report.json` SHA-256 is
`4e1b566fff38d755fc985e12bd6d6b189e0b67fab6cbabaa7d1f6b5818663ae2`.
Firmware debug tracing was enabled for this run. Earlier failed probes and their
diagnostics are retained separately; a later success does not rewrite them.

OpenSM receives explicit unsupported-attribute replies for optional vendor MADs
such as `MLNXExtendedPortInfo`; standard discovery and subnet activation pass.
These results qualify the stated smoke cases on this ARM64 profile. They do not
complete all IB-01 through IB-08 gates or establish physical performance.

The ARM64 development image has identity
`sha256:b6b1675c45fce546a86caf378d56ddc319b453f77fcaf02492e3beec04c9622a`.
Its parent image identity is
`901da90e024596ebeffc8a39ffe486892689ac6bff6eb493b55547650200d973`.
The build verified the four required kernel modules with `modinfo` and recorded:

| Component | Version |
| --- | --- |
| Guest kernel | `7.0.0-38-generic` |
| Kernel modules | `7.0.0-38.38` |
| rdma-core, libmlx5 provider, verbs tools, IB diagnostics | `61.0-2ubuntu3` |
| OpenSM | `3.3.23-3.1build1` |
| perftest | `25.01.0+0.80-1build1` |
| GCC metapackage | `4:15.2.0-5ubuntu1` |

The probe compiled with `-std=c11 -Wall -Wextra -Werror`. Its source SHA-256 is
`db60d7c9255310637a7e2f161ef0da3ba35d336e74cdbb21c0a0868ac3968f9f` and its
ARM64 binary SHA-256 is
`1e96575b538aa1674d52b8af876d39798384c09860be1acd1e90056c4dbe1017`.
The image stores both hashes under `/usr/local/share/infiniband-fixture/`.

The build log is `infiniband-guest-build-5.log` in the isolated test workspace.
The provisioner installs the distribution's `linux-modules` package and verifies
the required modules before publishing the image.
