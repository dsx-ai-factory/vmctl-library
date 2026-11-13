# T081: device GTA completion status

The device now distinguishes a valid missing-match table-operation failure from a malformed or unauthorized WQE. The former returns a normal request CQE with byte count `0x80000002` (DISABLE_FLOW_FAIL), consumes the WQE and leaves the SQ ready. Malformed descriptors, unknown/foreign RTCs and PD mismatches retain fatal validation. The delete still reports failure: this patch does not fabricate success, track software handles in hardware, or add duplicate reference counts.

This follows the operation-status path consumed by [HWS send.c](https://kernel.googlesource.com/pub/scm/linux/kernel/git/torvalds/linux/+/c7decec2f2d2ab0366567f9e30c0e1418cece43f/drivers/net/ethernet/mellanox/mlx5/core/steering/hws/send.c). The source establishes the CQE status/transport distinction; physical hardware behavior for a missing-match delete has not been measured here.

## Validation

| Check | Result |
| --- | --- |
| BF4/shared model race tests, HWS/ethernet race tests | PASS |
| ConnectX-9 model tests and model vet | PASS |
| T081 unchanged original, two runs | 10/10 replies each; raw PASS |
| Native GTA validation and queue depletion on those runs | Zero each |
| Meter deletion callbacks | Three normal failure callbacks per run; supplemental FAIL |
| T028 CT and T079 illegal-offload originals | PASS |
| Original suite source audit | All 1053 files on all four guests match before/after every run |
| Installed OVS-DOCA | Original SHA256 on both DPUs |
| Retained VM identity, disk, root image and resources | Preserved |

Device digest: `sha256:97e36a3bd1a531f15adc555deaccc8653d25f8444215f569eed17ac01d4e95bc`.

T081 remains a functional failure. Queue poisoning and drain timeouts are fixed, while equal-tag activation/deactivation semantics remain unresolved. No acceptance policy or original test was changed, and no new unique tests were added. Qualification covers the exact source hashes in `source.json`; it predates the local fix commit. No post-commit runtime rerun or signature-verification claim is made.

## Scope correction

The provider candidate built earlier was withdrawn at the user's direction and never installed. Its temporary outer-VM build dependencies/artifacts remain separate from this device patch. `provider-attempt-withdrawn.json` records that boundary. The input trace of repeated provider initialization remains useful evidence for the command sequence the device must handle.

`source.json` hashes the exact three changed device files over the prior fix2 package. `candidate.patch`/BF4-PATCH-040 preserve the scoped change. Unit coverage checks a usable queue after failed deletion, signaled/unsignaled error reporting, unchanged strict ownership/descriptor validation, and atomic completion DMA failure followed by normal queue recovery. Raw run manifests and build logs retain both successes and the initial test expectation correction.
