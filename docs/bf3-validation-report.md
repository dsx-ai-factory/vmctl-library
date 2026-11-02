# BF3 shared library validation report

## Implementation

The new `devices/bf3` module owns its BF3 model, firmware authority, native
frontend, capability policy, and lifecycle. It uses `shared/mlx5/protocol`
for wire layouts and field encoding harvested from the existing mlx5 device.
The existing `devices/mlx5` implementation remains independent and unchanged.
The mock GPU has no dependency on the new shared library.

This first extraction covers protocol encoding, not memory registration or
queue execution. Those mechanisms remain model-owned pending further extraction. The new
ConnectX-9 model currently has harvested copies; see its validation report.

## Validation on 2026-11-02

- Shared protocol tests passed, including the race detector and comparison
  with independent bit-by-bit field encoding.
- BF3's complete Go suite passed, including native C-loaded device tests for
  command DMA, identity, firmware readiness, authority, reset, and profiling.
- The complete Go suite also passed from the staged device build module.
- Source staging and workspace tests passed (12 tests).
- Dependency boundary tests passed (3 tests): BF3 imports shared protocol;
  legacy mlx5 and the mock GPU do not; shared protocol imports neither device
  models nor the vmctl device SDK.
- A file-hash comparison confirmed the legacy mlx5 tree was unchanged.
- Live Ethernet validation passed with exit code 0: all six ping runs
  received 10/10 packets (60/60 total), with zero packet loss.
- Cleanup is verified: `vm ps` contains no BF3 test VMs and `vm stack ls`
  contains no BF3 test stack. The unrelated existing BMC lab remains running.

## Live test configuration

The fixture is `devices/bf3/tests/ethernet/direct-test.sh`, with a BF3 host,
BF3 DPU, and Ethernet peer using `library/ubuntu-26.04-amd64:latest`.
The image digest is
`sha256:1390e2c3088d4f7dd41bfb4dc2aa6048a0446aa1a9025da5bc318ef3da6c11f6`.
The guest kernel observed during diagnosis is `7.0.0-30-generic`.
The passing run installed stock Open vSwitch `3.7.1-2` in the DPU guest and
uses the stock mlx5 driver with firmware-managed steering (`dmfs`).

Acceptance requires ten IPv4 pings in each direction at payload sizes 56,
1472, and 9188 bytes, with a 9216-byte interface MTU and fragmentation
disabled. This tests the new BF3 Ethernet path. It is not the planned
two-SuperNIC RDMA or GPU-memory test.

## Papercuts and missing features

1. **Inherited image-validation timeout prevented boot.** The development
   host's nearest `.vm.cfg` sets `timeouts.image-validation: 1s`. The first
   attempt timed out checking the image. The fixture now runs from its own
   directory with a five-minute image-validation timeout. The user's global
   configuration was not changed.
2. **Default hardware steering cannot initialize on this model.** With Linux
   7.0, switchdev initialization selected HWS and failed on
   `MODIFY_GENERAL_OBJECT`, operation modifier `0x40`, STC action type 8.
   The resulting devlink error was misleadingly reported as “No space left
   on device.” Kernel messages identify shared decapsulation STC allocation
   and HWS namespace initialization as the failure. The fixture explicitly
   selects the supported `dmfs` mode using stock devlink. Full HWS namespace
   initialization remains unsupported; this is not fixed by the workaround.
3. **Some stock-driver probes remain unsupported.** The diagnostic run logged
   rejected `ACCESS_REG`, `MAD_IFC`, and `CREATE_MKEY` operations during
   initialization. Their full coverage remains a TODO. The Ethernet fixture
   unloads/blacklists `mlx5_ib` in its disposable DPU guest; its success cannot
   establish stock RDMA-driver compatibility.
4. **BF3 RoCE and real GPU memory remain unimplemented.** BF3 retains its
   Ethernet-only transport. The separate ConnectX-9 model now has a bounded
   host-RAM RDMA WRITE example; see [its report](connectx9-validation-report.md).
   Physical RTX Pro attachment and GPUDirect acceptance remain outstanding.
5. **Separate local modules need explicit staging.** vmctl's device builder
   copies one module. `scripts/stage-bf3.py` includes shared sources beneath
   the generated module and rewrites the local replacement. Developers must
   restage after changes; direct builds from the unstaged BF3 source are not
   the documented device-package workflow.
6. **The boot ROM must be generated before full validation.** The ROM and
   provenance are generated inputs, not checked-in binaries. Some inherited
   tests skip when it is absent. It was built before both complete BF3 test
   runs so those checks were exercised.
7. **Profiling tests contained an old module-name assumption.** The harvested
   test looked for `mlx5/model` in CPU samples. It now checks `bf3/model`;
   the native profiling test passed after that correction.
8. **The live fixture depends on package mirrors.** Each fresh DPU installs
   OVS using apt. A prepared test image or pinned offline package inputs would
   improve repeatability and reduce test time.

## Local evidence

Logs are retained under `/home/awrenn/.local/state/codex-tmux/`:

- `vmctl-bf3-tests.log`: passing BF3 source-module suite.
- `vmctl-bf3-staged-tests.log`: passing staged-module suite.
- `vmctl-bf3-ethernet.log`: initial image-verification timeout.
- `vmctl-bf3-ethernet-diagnostics.log`: HWS failure and guest kernel messages.
- `vmctl-bf3-ethernet-dmfs.log`: passing live Ethernet acceptance run.

The live fixture removes its own VMs and stack on success or failure.

Subsequent shared-library extraction and fresh live validation are recorded in
the [shared cleanup report](shared-mlx5-cleanup-report.md).
