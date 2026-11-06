# BF4 and ConnectX-9 Weave qualification

These independent device frontends and resource models are the sources used to
qualify the two-node Spark4 Weave fixture. Common HWS, packet, RDMA, queue,
subfunction, VSC, PCC and firmware mechanisms live once under `shared/mlx5`;
the firmware transport worker lives under `shared/firmware`. Both devices use
the existing `devices/mlx5/docaflow` executor. There are no checked-in duplicate
shared modules inside the device trees. Staging makes private build copies
because the native builder packages one device module directory.

## Build prerequisite

Use Go 1.26.10 or newer, matching main’s shared docaflow module.

This is a draft integration. The current Core submodule pin does not provide
`pkg/device/firmware` required by the tested firmware worker, or the
`native.Setup.BAR64` entry point required for the BF4 SF BAR. Use a compatible
Core source checkout explicitly; the staging tool refuses a checkout without
that API. The tested runtime also includes the in-place device update support
used by the fixture. This PR does not change the Core pin or claim a clean
build against that pin. The Core API/runtime changes need their own review.

```sh
python3 scripts/stage-weave-device.py bf4 --core /path/to/compatible/core
python3 scripts/stage-weave-device.py connectx9 --core /path/to/compatible/core
vm devices build build/bf4/cmd/bf4
vm devices build build/connectx9/cmd/connectx9
```

Source modules use repository-relative replacements. For tests, use a Go
workspace containing the two devices, both shared modules, and
`devices/mlx5/docaflow`, with a version-specific replacement of
`github.com/nvidia-dev/vmctl v0.0.0` to the compatible Core checkout.

## Observed validation, 2026-11-06

The public DOCA Platform source was pinned to
`e79ad3078c9a9051ec41d3512d57c66ceab585ff`. The full WeavePhysical selection
executed 28 of 450 specs: 24 passed and four failed only throughput. Both pings,
all four TCP directions, both RDMA directions and all four isolation checks
completed. RDMA measured 0.39 and 0.41 Gb/s. Original TCP 8 Gb/s and RDMA
300 Gb/s assertions were retained; the raw upstream result is FAIL.
Final OVS audits had no DOCA flow errors. VM identities/disks and DPF resource
identities were preserved; 27 unrelated VMs stayed stopped.

The deployed snapshot package digests were:

- BF4: `sha256:a2b94d3a6c44d3f415b49d1ed2efbb7bdfa0a1a02be8ed5d85de18687f2019f4`
- CX9: `sha256:9c17ec82b4e3b57ea1f2a7d19a0b2b71512de3de7a35db6e0f29d718d4d3ae6d`

These identify the tested staged snapshot, not packages rebuilt from this PR's
normalized shared-module layout. Main's mlx5 HWS port was reviewed in PR #42.

## Remaining limitations

- Startup can duplicate SF MAC addresses. The fixture applied a narrow,
  explicitly checked devlink update and child rebind; this is not fixed here.
- A previous run encountered an intermittent local RDMA completion error.
  It did not recur in the final run; diagnostics remain in the device model.
- Cold-start forwarding transients were observed in earlier runs.
- Two PCI domains and DPU console/power integration used fixture adapters.
- NIC firmware payloads are opaque modeled data; this does not execute vendor
  NIC firmware or establish full BF4/CX9 hardware compatibility.

The companion Weave example PR provides the pinned test adaptations, fixture
reuse runner, and a separate functional assessment that never relabels the raw
upstream result as passed. OCI artifacts, if published separately, belong in
`nvcr.io/0494871591892252/devtech-core`.
