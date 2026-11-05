<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# mlx5 DOCA Flow qualification

Development and execution took place on `spark5-shared` (ARM64 KVM), with the
installed `/usr/local/bin/vm` matching the running daemon (both SHA256
`10c8e4ad016e4bd8ac9d3b83380f7d14e2010991d376332146f68db6e639da39`). Library and Examples
changes are on `codex/dca`; Core requires no changes. Library's starting revision
is `b0b6a075b21dc28b52f711d3cf62d6c14184a12c`.

## Shared DOCA Flow packet actions

The shared [docaflow library](../../devices/mlx5/docaflow/README.md) owns the packet
header rewrites added for DOCA Flow: MAC SET, IPv4 TTL SET/ADD, TCP/UDP
port SET, and their checksum handling. IPv4 address SETs compose with these
actions. Its public API accepts packet bytes and logical fields.

The existing mlx5 implementation stays under `devices/mlx5`, including `model/`,
packet transport, command capture, statistics, and device limits. The model
retains mlx5 PRM/HWS decoding, queues, DMA, steering tables, rule ownership,
counters, and forwarding. New routing patterns use `devices/mlx5/model/hws_rewrite.go` to
translate commands to `docaflow` operations. Existing patterns keep their
original executor and tests. No shared-library source or test imports mlx5.

The mlx5 device retains `devices/mlx5/go.mod` and its original module path.
The shared library has a separate `devices/mlx5/docaflow/go.mod`; mlx5 declares it
as a dependency with `replace ... => ./docaflow`. The nested location lets the
existing native builder stage and hash both modules without changing core.
External local replacements remain unsupported; the [library documentation](../../devices/mlx5/docaflow/README.md)
records this limitation. The existing mlx5-doca example remains the live SDK
and performance workflow.

```sh
go -C devices/mlx5/docaflow test ./...
go -C devices/mlx5 test ./...
go -C devices/mlx5/docaflow test -race ./...
go -C devices/mlx5 test -race ./model/...
go -C devices/mlx5/docaflow vet ./...
go -C devices/mlx5 vet ./...
vm devices build devices/mlx5/cmd/mlx5-direct
```

With the nested modules, all commands above and `go mod tidy -diff` for both
modules passed on Spark5 on 2026-11-05 using the installed vm client. The native
package is `sha256:55854ee48f9fc7468a853ee3a13004f66d14b02ca49110e9803fa02adc2498e4`.
Logs and resolved module/dependency lists are under
`/home/dt-admin/dca/artifacts/doca-nested/`. Core is unchanged. Live SDK and iperf
tests were not repeated for this directory and module correction.

Before the module separation, Go tests, race tests, vet, and the native build
passed on Spark5 on 2026-11-05 with both packages in one module and the library
named `flowactions`. Dependency inspection also
confirmed that the library imports neither the mlx5 implementation nor the
vmctl device SDK. The native build returned
`sha256:1cc362586aafd882de1ed914f67f61e081e8f2667717cab939ca523cf947e81b`.
Go, race, vet, regression, and build logs are under
`/home/dt-admin/dca/artifacts/flowactions-minimal/`.

A disposable `flowactions-minimal-live` stack passed the unmodified vendor sample and
two complete direct-SDK runs against that package. Both runs verified exact
forwarded/rewritten/routed packet bytes, drop, TTL/checksums, counters, output
updates, entry deletion, recreation, and resource reuse. Process maps verified
the expected package in the host and DPU QEMU processes. All three disposable
VMs were removed. Logs, packet captures, and validation results are under
`/home/dt-admin/dca/artifacts/flowactions-minimal-live/`; the adjacent
`flowactions-minimal-live.log` is the runner log. The iperf results below precede this
library extraction; iperf was not repeated for the minimal-diff correction.

The shared library is now named `docaflow`, with its implementation in
`devices/mlx5/docaflow/actions.go`. This naming change preserves executable behavior.
Those checks passed again on 2026-11-05, before the module separation. The native package is
`sha256:d4f554e4994d60bc3d24de558a40108a38fe26af6c835d269d479308d81b7205`;
logs are under `/home/dt-admin/dca/artifacts/docaflow-naming/`.
Live SDK and iperf tests were not repeated for this naming change.

## Device change and packet evidence

Direct DOCA Flow 3.4.0112 rejected a routing pipe because the emulator rejected
its CREATE_GENERAL_OBJECT / MODIFY_HDR_PATTERN command with status 3. The
captured command is `devices/mlx5/model/testdata/doca-route-pattern.bin`. It requests Ethernet
source/destination SET and IPv4 TTL ADD. The model now executes these patterns
and TCP/UDP port SET, composing them with its existing IPv4 address rewrites.

`TestDOCARouteCapturedPatternQueued` failed before the fix (`opcode a00: status
3`) and passes after it. Other new tests cover checksum residual preservation,
disabled UDP checksums, protocol mismatch atomicity, and TTL wrap/downstream
matching. The Go suites cover both the action library and mlx5 implementation.

The real vendor SDK runs in the DPU VM with OVS stopped. No library shim or
software packet-forwarding loop is involved. The peer's packets enter the
native device, and independent AF_PACKET receivers capture host PF/SF1 output.

| Check | Observed result |
| --- | --- |
| Unmodified SDK `flow_switch_single` | Three byte-identical TCP packets to host PF and three to native SF1 |
| Direct forward/drop | Three unchanged packets delivered; drop delivers zero and counts three |
| MAC/IPv4/UDP rewrite | Exact expected Ethernet bytes, addresses, ports and checksums |
| Exact-destination route action | Ethernet rewrite, TTL 64→63, correct IPv4 checksum |
| Counters | Forward 3/174, drop 3/165, rewrite 3/174, route 3/168 (packets/bytes) |
| Entry output update | Packets move from host PF to SF1 |
| Entry deletion | Matching traffic stops |
| Entry recreation | Traffic resumes; replacement counter starts at zero |
| Repeated SDK execution | Same emulator accepts a new pipeline after cleanup |
| Optional DOCA OVS compatibility | Bidirectional ping, native `dp:doca` counters, drop and recovery |

The SDK workload reserves a spare entry slot because updates temporarily require
replacement storage. Its pipe miss chain ends in DROP. Counter checks poll for
asynchronous SDK refresh and still require exact totals.

Fresh-start testing also exposed an SF setup race: its sysfs directory exists
before the driver's devlink registration. `mlx5-flow-prepare` waits for the
actual devlink device; `library/mlx5-doca/tests/test_prepare.py` covers that wait
and timeout. Example startup tests cover VM-name consistency and failure cleanup.

## Initial functional qualification image

The qualified parent `library/mlx5-doca:latest` image is SHA256
`7dd6a07c66b2a621a5b3def282541635b9e077dfd33a5fbafe74b10572a39ead`. The normal Example `build.sh`
resolved this image from cache. A clean `test.sh` deployment passed the vendor
sample, two complete direct-SDK runs, and OVS compatibility without guest-side
patches; its VMs were removed. A separate `up.sh` deployment was retained as `mlx5-doca` for manual use.
The benchmark extension below subsequently updates that lab with child images.

The README's interactive application/tcpdump/send workflow also passed on that
final deployment: three rewritten UDP packets had valid checksums and the SDK
reported exactly three packets / 174 bytes. The live visualization loaded the
stack without browser errors and captured those same rewritten addresses and
ports on the host's native mlx5 attachment. Capture polling must remain active
during long workloads because idle visualization sessions expire.

[Open the live Spark5 visualization](http://spark5-shared:8787/?editor&stack=72d1ab3920cdb75c). The screenshot and capture records
are `artifacts/mlx5-doca-topology.png`, `artifacts/viz-check.json`, and
`artifacts/traffic-check.json`. The live URL requires access to Spark5 through
Tailscale. Qualification scripts closed their capture sessions and SDK processes;
the retained lab is ready for the next manual or automated run.

## Software-forwarding versus DOCA bandwidth benchmark

The 2026-11-04 Spark5 run completed **24 measured cases**: three repetitions of
four tests in each mode, 30 measured seconds per test after a three-second warmup.
Mode order alternated software/DOCA, DOCA/software, software/DOCA. The prior demo
was stopped and the disposable benchmark stack was not opened for network
capture. That stack was removed after successful qualification.

Both modes used the same mlx5 device, host PF, wire network, peer virtio NIC,
1500-byte MTU, and VM allocations (DPU 4 vCPUs / 8 GiB; endpoints each 2 vCPUs /
2 GiB), with native ARM64 KVM and host CPU passthrough. Endpoint iperf3 is 3.20.
The workload is plain bidirectional L2 forwarding, not NAT/TTL modification or
physical BlueField performance.

The software baseline uses Linux TC ingress redirects with `skip_hw`. Captured
TC JSON confirms `skip_hw=true`, `not_in_hw=true`, and advancing packet/byte
counters in both directions. DOCA uses the real SDK to install two source-MAC
rules, forwarding peer→host PF and host PF→wire; native DOCA counters advance in
both directions. OVS is stopped in both modes. No alternate network bypasses
the emulated device.

Receiver throughput in decimal **Mbit/s**, median (minimum–maximum):

| Test | Software | DOCA | Median ratio |
| --- | ---: | ---: | ---: |
| TCP peer → host, 1 stream | 950 (943–986) | 1908 (1903–1910) | 2.01× |
| TCP host → peer, 1 stream | 642 (640–644) | 1786 (1749–1827) | 2.78× |
| TCP peer → host, 4 streams | 633 (592–638) | 2398 (2050–2401) | 3.79× |

All six UDP runs, offered 100 Mbit/s with 1400-byte datagrams, received about
100 Mbit/s with zero reported loss. This is a fixed-rate loss check, not a UDP
capacity limit. TCP retransmissions occurred in both modes; the raw results
retain them. Four-stream DOCA throughput varied noticeably, so the range is
included rather than reporting only its peak. These results include the guest
stacks, virtual I/O, host scheduling and emulator, and apply to this configured
Spark5 lab.

Image identities:

- Qualified DOCA parent: `7dd6a07c66b2a621a5b3def282541635b9e077dfd33a5fbafe74b10572a39ead`.
- Benchmark child (`library/mlx5-doca-benchmark:latest`): `f9574a6a0b7e3a28c08a58197bcd18e33f80f0f246c2696ac96c3b339a5c64d9`.
- Endpoint (`mlx5-doca/endpoint:latest`): `824d3fa6000da42b12809ef4f8dce3f3d119806ea9636c142d5a5228f62adb15`.

The original direct-SDK functional test passed after changing between software
and DOCA modes, including rewrite/checksum, TTL, output update, deletion and
recreation. The software setup saves/restores promiscuous flags, rejects foreign
TC filters, and removes only its own filters. Unit checks cover ownership,
restoration, receiver-side metrics and rejecting an occupied iperf3 server port.
The occupied-port regression failed before the runner fix and passes with it.

Reproduction from the Examples checkout:

```sh
python3 examples/mlx5-doca/benchmark.py --duration 30 --omit 3 --repeats 3
```

Read `examples/mlx5-doca/BENCHMARK.md` for the equivalent commands directly in
the VM shells. Raw evidence on Spark5 is under
`/home/dt-admin/dca/vmctl-examples/examples/mlx5-doca/.artifacts/benchmark-qualified/`:
client/server JSON for each test, TC/DOCA counters, metadata, `results.csv`, and
`summary.json`. `/home/dt-admin/dca/benchmark-qualification.log` records the
whole workflow. The live `mlx5-doca` stack uses the benchmark child and endpoint
images. An ordinary peer-VM netcat run also passed all four functional rules,
with valid rewritten UDP checksums and TTL 63 on the routed packet. The final
lab check confirmed standard iperf3 transfers, refusal to use an existing
server, preservation of that server, and successful runner use after the port
became free. Evidence is in `native-nc-check.log`, `benchmark-final-check.log`,
and `artifacts/benchmark-final-check/`. The retained lab is left in software
mode with no iperf3 server or DOCA application running.

## Pinned NICo software suite

User-selected NICo pin: **`5bd234db9575ebb88bcc0b12a37c1c7c1e072575`**, from
`library/nico/source.env`. The upstream checkout remained unmodified.

The official Core task completed successfully:

```sh
REPO_ROOT=/code DATABASE_URL=postgresql://postgres:postgres@127.0.0.1:5432 \
RUST_TEST_THREADS=8 CARGO_BUILD_JOBS=8 \
cargo make --no-workspace --env CARGO_MAKE_CARGO_BUILD_TEST_FLAGS=--locked correctly-execute-tests
```

Result: **9,045 passed, zero failed, 29 upstream-ignored tests/doc examples**
across 296 test executables/doc-test groups. Four ignored tests concern the
upstream secure machine-validation/RBAC work; the other 25 are ignored Rust doc
examples. No additional test filters were applied. This included the
machine-a-tron, metrics, rack, database, firmware-policy and controller suites.

The ARM64 container used Rust 1.97.1, PostgreSQL 15, Kea 2.2.0-6, Vault 1.14.1,
TPM/IPMI dependencies, and the official prerequisite binary build. PostgreSQL
used `max_connections=300` and eight test threads after the first environment
attempt exhausted the default connection limit. The test-only PostgreSQL
settings disable fsync/synchronous commits/full-page writes, matching the
upstream isolated test database convention.

REST qualification uses the official `make rest-test` target, with its database
and mock servers, Go 1.26.10, and the existing environment overrides:

```sh
COCKROACH_VERSION=v23.1.30 KEYDB_VERSION=arm64_v6.3.1 make -k rest-test
```

The default CockroachDB 22.1 and KeyDB Alpine images are amd64-only; native ARM
images are required on Spark5. This changes the CockroachDB test backend version
and KeyDB OS/architecture variant, not NICo source or tests. The official target completed with exit status 0:
**219 packages with passing tests, zero failing packages**. Its PostgreSQL container, mock services, and
testcontainers were removed after execution.

## Qualification boundary

These NICo tests retain their upstream mock fixtures (`BmcMockRegistry`,
`machine-a-tron`, and REST mock Core/Flow services). They establish the pinned
controller software baseline. They do **not** establish that a complete deployed
NICo/HBN/DPF system passes against this emulator. The direct SDK tests above are
the actual hardware-facing evidence.

The next system gate is the Examples `nico-local/test.sh` workflow, including
PXE installation, DPF/HBN scheduling, tenant traffic, power cycles and restart
recovery with the updated device. In the current split Examples checkout its
`prepare.sh` still references absent `library/nico/...` and
`scripts/require-library-kvm.sh` paths; that workflow needs its repository paths migrated before it can qualify this branch.
Full NICo-on-emulator acceptance therefore remains open.

This change qualifies bounded HWS modification patterns, not every possible
DOCA action encoding. IPv4 edits support unfragmented packets without options,
with at most one VLAN tag. TTL arithmetic wraps; expired-TTL policy, general
longest-prefix routing, DPA/FlexIO program execution, and SimX testing are not
claimed.

## Reproduce and inspect

Use `vmctl-examples/examples/mlx5-doca/test.sh` for disposable device acceptance,
or `up.sh` followed by `verify-flow.py` for a persistent manual lab. The example
README includes direct SDK stdin commands, tcpdump instructions, and vmctl-vis.

Remote evidence remains under `/home/dt-admin/dca/`: `route-before.log`,
`route-after.log`, `mlx5-tests-final.log`, `nico-tests.log`,
`nico-rest-tests.log`, `fresh-acceptance.log`, `manual-check.log`,
`traffic-check.log`, and `artifacts/`. Raw SDK/capture artifacts for the example
are under its ignored `.artifacts/` directory. Historical failed environment
attempts have separate logs; they are not counted as passing qualification.
