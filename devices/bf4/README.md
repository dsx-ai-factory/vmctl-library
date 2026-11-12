<!-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved. -->
<!-- SPDX-License-Identifier: MIT -->
# BF4 Weave device

This independent native device model was qualified with the two-node Weave
fixture. Common packet/HWS, RDMA, queue, memory, PCC and SF mechanisms are
provided by `devices/mlx5/shared`; firmware transfers use `devices/mlx5/shared/firmwareworker` and packet
rewrites use the existing `docaflow` module. The frontend and per-function
resource maps remain device-specific.

See [qualification and prerequisites](../../docs/weave-devices.md) for the
measured results, compatible Core requirement, remaining startup defects, and
exact tested package digests. This is a draft integration, not a claim of full
hardware compatibility. Vendor NIC firmware payloads are not executed.

```sh
python3 scripts/stage-weave-device.py bf4 --core /path/to/compatible/core
vm devices build build/bf4/cmd/bf4
```

The native descriptor is implemented in [cmd/bf4](cmd/bf4); model behavior
and regression tests are in [model](model). Local fixture definitions under
[tests](tests) record earlier focused probes; the companion `examples/weave`
workflow supplies the full upstream Weave reuse test.

The local `model` package selects this device’s profile of `devices/mlx5/shared/model`.
Run `scripts/test-weave-devices.sh` with compatible Core sources to exercise
both profiles, shared peer transport and staged native builds.

## ARM64 network boot

Before building BF4, generate its pinned open-source iPXE option ROM:

```sh
bash devices/mlx5/cmd/mlx5-device-uefi/build-rom.sh 15b3a2df
```

The primary `host` function exposes this driver-only ROM to stock AAVMF.
UEFI can then use the BF4 SNP interface for network boot. The ROM does not
change boot policy: arm network boot through the bound BMC before starting
the host. Ordinary disk-first starts may load the ROM without connecting its
network driver. Nico-managed resets use the BMC’s saved HTTP-first boot order.
The other host function and DPU functions do not expose a ROM. Building the
device without the generated ROM fails with the generation command. See the
[shared ROM workflow](../mlx5/cmd/mlx5-device-uefi/README.md) for the compiler,
firmware, source-distribution, and DHCP requirements.

The staging helper embeds the pinned public FlexIO 26.01.3154 CP application
library through `devices/mlx5/shared/dpalibrary`. It verifies both the Debian
package and extracted library hashes. `dpa_libraries: libflexio-al-cp.so` selects
these embedded bytes; no per-device filesystem provisioning is required.

### Optional packet telemetry

Set `parameters.profiling: "true"` to enable the shared mlx5 profiler and packet
counters (disabled by default). The device logs its loopback-only profiler URL
on attachment. `GET /debug/mlx5/stats` returns per-attachment counter groups;
`/debug/pprof/` supports the same bounded captures as mlx5, and
`/debug/mlx5/commands?seconds=1` captures a bounded firmware-command window.
The listener closes when its final attachment closes.

Compare counter snapshots immediately before and after a probe. Model groups
include receive queue/buffer failures and switch forwarding failures. `peer/pf`
and BF4 `peer/vf/<number>` groups add queue occupancy, overflow, readiness,
stale VF generation, and discard accounting. Send rejections/waits are distinct
from packet drops because callers may retry them. Counters are cumulative and
sampled independently; they are not per-packet traces or proof that every possible
drop in the external fabric is covered.
