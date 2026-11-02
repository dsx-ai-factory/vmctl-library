# Shared mlx5 cleanup report

Date: 2026-11-02. Scope: complete the common-mechanism extraction for the
current BF3 Ethernet and ConnectX-9 RoCEv2 WRITE models, and remove inactive
BF3 subsystems from ConnectX-9. Changes are local pending a separately
authorized commit and publication.

## Result and ownership

Both distinct models now consume shared mailbox transport, memory translation,
queue publication, Ethernet parsing/checksums/segmentation/RSS, and common
instrumentation. ConnectX-9 additionally consumes the existing RoCE codec and
RC sequencing library. The shared library has no device-SDK or model dependency.
Legacy mlx5 is unchanged (2,359 baseline file hashes verified), and the mock
GPU does not import the library.

Models still own capability advertisements, command dispatch and validation
policy, IDs, protection-domain ownership, resource lifetime, queue state,
interrupts, topology and reset. Shared functions take memory interfaces and
borrowed resource views. Command transport validates mailbox chains before
calling model dispatch; queue publication writes payload before the owner byte.
Memory helpers preflight ring geometry, key permissions and translations.
There is no shared whole-device implementation or BF3/ConnectX product flag.
Similar device-specific dispatch and resource code remains intentionally local.

ConnectX-9 now implements its single-host-PF profile directly. Inactive BF3
embedded-CPU/host control, subfunction/VF instantiation, HWS/eswitch and hairpin
execution paths were removed. Explicit unsupported-command rejection remains.
Stock kernel Ethernet, RC WRITE, firmware NIC flow tables, memory registration,
UMR and completion/event handling remain. This does not widen hardware ABI
compatibility claims or implement DPA, ASTRA, HWPLB or real GPU memory.

## Source size

Counts are physical Go lines, including comments and blank lines, excluding
staged builds. Before counts come from the local pre-cleanup snapshot.

| Area | Implementation before → after | Tests before → after |
| --- | ---: | ---: |
| BF3 | 18,711 → 17,435 | 34,171 → 33,889 |
| ConnectX-9 | 14,620 → 6,170 | 28,814 → 3,160 |
| Shared library | 2,053 → 3,618 | 176 → 669 |

Combined implementation falls from 35,384 to 27,223 lines, about 23%.
ConnectX-9 implementation falls about 58%. Its test suite is intentionally
narrower: copied BF3-only fixtures/tests were removed with their unsupported
subsystems, while the BF3 suite retains that coverage. Shared utility tests
moved with their code. New regression tests cover DMA preflight/bounds,
mailbox validation, CQ owner ordering/failure and single-PF capability rejection.
Ethernet integration remains covered by the model suites and live BF3 test.

## Validation

Final checks passed in `vmctl-shared-cleanup-final-check`:

- Shared library and ConnectX-9: `go test -race ./...` and `go vet ./...`.
- BF3: full `go test ./...`.
- BF3 staging (4), ConnectX-9 staging (3), source workspace (8), and
  dependency boundary (4) Python tests.
- Fresh BF3 stock-driver `dmfs` Ethernet forwarding: 60/60 regular/jumbo
  pings; `BF3_ETHERNET_FORWARDING_PASSED`.
- Fresh ConnectX-9 stock perftest: 256/4097/65536-byte WRITEs in both
  directions, 64 WRITEs per case, host depth 32, both clean and faulted.
  All 768 WRITEs completed. All 12 captured-buffer comparisons passed,
  including all 4,096 cyclic receive bytes for each 256-byte case.
- Fault counters demonstrated data loss, ACK loss, reordering and duplication
  on both endpoints. These are functional recovery tests, not performance tests.
- Fixture VMs were deleted; only the six pre-existing BMC lab VMs remain.

The TLA+ recovery/lifetime specifications are byte-identical to the pre-cleanup
versions. Their prior TLC evidence and implementation mapping remain in the
[recovery report](connectx9-recovery-report.md); TLC was not rerun for this
mechanism extraction. Bounded model checking is not a proof of all Go code.

Local evidence root: `/home/awrenn/tmp/shared-cleanup-evidence/`.
Qualified captures are `clean-qualified/` and `faults-qualified/`, each with
source/destination buffers, perftest output, runtime logs, versions and VM
inspection. `source-sha256.json` records final source hashes;
`line-counts.json` records counts. Durable logs reside under
`/home/awrenn/.local/state/codex-tmux/`, notably
`vmctl-shared-cleanup-live3.log`, `vmctl-shared-cleanup-bf3-live.log` and
`vmctl-shared-cleanup-final-check.log`.

## Papercuts and remaining work

- Initial extraction exposed a weaker BF3 physical-key extent check. Shared
  translation now retains the bounded ConnectX-9 check; regression tests pass.
  DMA diagnostic wrapping also needed correction to preserve the original
  operation/cause and return non-DMA dispatch errors unchanged.
- The first live rerun completed a WRITE but failed the varied-source gate:
  stock perftest payload-file parsing produced constant source bytes. Saved
  receiver bytes matched that source, but the run was correctly unqualified.
  A second attempt used defaults at both ends and failed because their initial
  contents matched. These failed runs remain in `clean/` and `clean-final/`.
- The final fixture uses stock default source initialization and a constant
  destination payload-file sentinel, resetting each backing file per case.
  It captures the actual source, requires varied bytes and a different initial
  destination, then compares the received data. No driver, provider or perftest
  binary was patched. The upstream payload parser itself remains unresolved.
- Live tests still download apt packages; image/package pinning and fully
  reproducible input acquisition remain outstanding. Local source qualification
  does not establish qualification against separately pinned Core/dependency
  revisions. Dependency boundaries and staging are tested, but publication and
  clean-checkout qualification are separate follow-up work.
- Registered file-backed host RAM remains the GPU surrogate. No mock-GPU data
  memory, CUDA, DMA-BUF/peer-memory or GPUDirect path was added. The two real
  RTX Pro attachments and GPU-selection/DMA-read investigation remain tracked.
- BF3 default HWS initialization, ConnectX-9 IPv6 capability mismatch,
  unsupported probes, QP resource pinning and full query/error/flush semantics
  remain compatibility work. Logical planes, congestion control, hardware
  out-of-order placement, DPA and ASTRA are outside this cleanup.

See [the tracker](spectrum-x-todo.md) for outstanding work and GPU questions.
