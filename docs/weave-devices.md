<!-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved. -->
<!-- SPDX-License-Identifier: MIT -->
# BF4 and ConnectX-9 Weave qualification

These device frontends select independent BF4 and CX9 profiles of the common
model in `devices/mlx5/shared/model`. The sources derive from the two-node Spark4
Weave qualification fixture. Common HWS, packet, RDMA, queue,
subfunction, VSC, PCC and firmware mechanisms live once under `devices/mlx5/shared`;
the firmware transport worker lives in its `firmwareworker` package.
Both devices and the existing mlx5 model use the common rewrite adapter in
`devices/mlx5/shared/hws`, which calls the existing `devices/mlx5/docaflow` executor.
The mlx5 model retains its cached rewrite plans and detailed diagnostics.
Peer transport, capacity constants and the RDMA fault injector also live under
`devices/mlx5/shared`; device frontends retain their PCI declarations and
attachment wiring. All shared mechanisms belong to one Go module under mlx5. Staging makes private build copies
because the native builder packages one device module directory.

## November 11 Spark4 checkpoint

Native shared-FDB multiport mode remained active on both ports of both BF4
DPUs under the official drivers. All four HBN uplinks established without the
previous p0-only routing workaround. Both hosts installed the 3.322-GB tenant
image and booted from disk. All 16 Weave attachments reached phase 2.

Custom probes passed HTTP and 1500-byte ICMP in both directions across eight
CX9 rail pairs. Cold forward probes saw startup loss; a subsequent warm run
received 320/320 packets. Host 2 passed 16 one-MiB BF4 TCP transfers and one
32-MiB transfer in 11.129 seconds. The tested local BF4 build digest was
`sha256:500b1292e7a1041ded10cdc5375c23e884e953d4b01ecbeb522d9a254990713b`.

RDMA, isolation, GPU direct memory and throughput targets were not qualified
on this build. This was a recovered lab with local companion Core changes;
no upstream WeavePhysical rerun, public artifact publication or unattended
exact-pin deployment is claimed. Earlier results below remain historical.

## Build prerequisite

Use Go 1.26.10 or newer, matching main’s shared docaflow module.

This is a draft integration. The current Core submodule pin does not provide
`pkg/device/firmware` required by the tested firmware worker, or the
`native.Setup.BAR64` entry point required for the BF4 and CX9 SF BARs. Use a compatible
Core source checkout explicitly; the staging tool refuses a checkout without
that API. The tested runtime also includes the in-place device update support
used by the fixture. This PR does not change the Core pin or claim a clean
build against that pin. The dependency pin must be reconciled with the compatible Core APIs before
claiming a build against the pinned dependency.

```sh
python3 scripts/stage-weave-device.py bf4 --core /path/to/compatible/core
python3 scripts/stage-weave-device.py connectx9 --core /path/to/compatible/core
vm devices build build/bf4/cmd/bf4
vm devices build build/connectx9/cmd/connectx9
```

BF4/CX9 staging also prepares the pinned public FlexIO 26.01.3154 CP library
for embedding through `devices/mlx5/shared/dpalibrary`. Package and extracted
payload checksums are verified before building. The resulting device packages
contain the library selected by `dpa_libraries: libflexio-al-cp.so`; fresh stacks
need no file imports. For an offline build, first run the shared package's
`prepare.py --package /path/to/flexio-sdk_26.01.3154-1_arm64.deb`.
The installed runtime's embedded SDK must include `pkg/device/firmware` as well
as the native API, even when a full Core checkout is staged alongside the device.

The staging tool also accepts `mlx5` and returns `build/mlx5/cmd/mlx5-direct`.
It includes the shared dependency in the module-scoped native build input.

## Shared-model regression tests

```sh
bash scripts/test-weave-devices.sh /path/to/compatible/core
```

This runs shared tests, both device profiles, race checks, staged native tests
and all three C-shared builds. It uses a temporary Go workspace and leaves the
Core pin unchanged. Common model and peer tests are stored once and run twice;
`-tags connectx9` selects the CX9 test constructors and profile-specific test
files. The tag never changes production code: BF4 and CX9 constructors coexist
in one binary. Different privilege policies, VF support, SF geometry, firmware
identity and peer port names remain explicit profile decisions. Tests check
those boundaries and child-function profile inheritance.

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

## Nico ASTRA integration checks, 2026-11-07

The BF4/CX9 shared model now distinguishes independent forwarding planes in
`system_image_guid` (Linux `phys_switch_id`), while preserving board/node GUIDs
and firmware base-GUID inventory. Host functions and SFs retain their plane's
switch identity across reset. The regression failed with the previous common
switch identity and passes for both model profiles after the change.

The Nico ASTRA fixture verified the BF4 change with the stock DPU software:

- Both hosts fetched the real Nico boot script and downloaded the 228,883,968-byte
  Scout EFI image with SHA-256
  `7524df1d46505dd36763ec21770c5388855ef9ecc685b36d582db4d06c9f1ed4`.
- Six additional small downloads per host passed with both uplinks available.
  Another six per host passed with the primary BGP peers withdrawn; both peers
  were restored and routing reconverged after the test.
- The real Weave API lifecycle checks passed on both DPUs, including attachments
  on both CX9 planes, duplicate rejection, in-use deletion rejection and cleanup.

The fixture also needed HBN uplink service MTUs aligned with their OVS SF
representors. MTU 1500 on a representor dropped larger BGP updates from an MTU
9216 HBN interface. Its HBN startup watchdog additionally needed working log
rotation: the host AppArmor profile blocked the bundled rotation helper, and
the container lacked the `killall` command used by its postrotate script.
Scoped enforcing-profile additions and PID-file signaling restored logging;
the unmodified startup validator then observed a successful configuration apply.

These checks do not establish complete hardware offload: cross-plane forwarding
can use the software path. They also do not establish a passing Nico s-VPC suite.
Those provisioning records were subsequently recovered and the lab upgraded to
clean public Nico source. At the last integration checkpoint, its fixed ASTRA
PCI layout required domains unavailable in the lab's ARM QEMU machine. The full
Nico s-VPC traffic and isolation suite has not passed. No Ready state was
fabricated.

## Four-plane CX9 qualification, 2026-11-07

CX9 supports four host/ECPF pairs with independent forwarding and ownership.
Plane zero retains board authority; secondary ECPFs use separate PCC sessions.
Plane-zero and plane-one MAC identities are preserved, while additional planes
use a collision-checked encoding. BF4 retains its two-plane limit.

Scaling to eight four-plane CX9s exposed two device defects. The SF BAR needed a
64-bit aperture to fit the guest PCI memory map. Per-SF initialization overlays
then exceeded QEMU's memory-section limit; SF reads now use the existing model
callbacks without creating those overlays. The SF fixture also derives `pfnum`
from the PCI function instead of always using zero.

Real nested x86 KVM validation established:

- Eight cards and 32 ECPF functions enumerated with `mlx5_core` bound and unique
  physical MACs. An active SF and separate representor were created on each.
- Two guests with 64 total ECPF functions carried bidirectional MTU-9000 traffic
  across all 32 paired links, with each neighbor MAC checked against its peer.
- Disabling one link made that pair unreachable while the other 31 remained
  reachable. Re-enabling it restored jumbo traffic.

Manager traffic required switchdev configuration. Namespace fixtures must move
whole devlink devices before enabling switchdev; moving only the netdev leaves
its devlink namespace behind. The initial legacy-mode fixture failed ARP and
was corrected before the successful run.

Shared-model tests and BF4/CX9 model/peer race checks passed. This validation is
separate from the earlier upstream WeavePhysical run: the complete upstream
suite has not been rerun against the final shared-model/four-plane candidate.
The fixture used PCI domain zero and asserted no throughput target.

## Default SF MAC identities

Default SF addresses are now derived from the complete parent MAC and SF function
number using a versioned SHA-256 identity, truncated to a locally administered
unicast MAC. This removes the overlapping address ranges produced by adding the
function number to the parent MAC: adjacent cards could share SF addresses, and
a four-plane CX9's plane-zero SF could match its plane-two ECPF.

Defaults are deterministic for a given parent and allocation slot, including
across SF deallocation/reallocation. Resetting a child retains its current MAC,
including an address explicitly programmed through devlink. Recreated SFs use
the new defaults after an upgrade; deployments needing a fixed address should
program it before activation. Physical host/ECPF MACs and board GUIDs do not
change. Derived addresses are not globally reserved, and explicit network
configuration remains responsible for avoiding duplicates.

Shared mechanism and BF4/CX9 command-path regressions cover adjacent cards,
all supported planes and SF slots, manager/child query agreement, reset, and
reallocation. The historical startup issue below has not been reproduced in a
live cold-start fixture with this change, so its workaround remains unqualified
for removal.

## Remaining limitations

- Startup can duplicate SF MAC addresses. The fixture applied a narrow,
  explicitly checked devlink update and child rebind; this is not fixed here.
- A previous run encountered an intermittent local RDMA completion error.
  It did not recur in the final run; diagnostics remain in the device model.
- Cold-start forwarding transients were observed in earlier runs.
- Earlier fixture-specific PCI placement and DPU console/power adapters do not
  establish general multi-domain PCI support.
- NIC firmware payloads are opaque modeled data; this does not execute vendor
  NIC firmware or establish full BF4/CX9 hardware compatibility.

The companion Weave example PR provides the pinned test adaptations, fixture
reuse runner, and a separate functional assessment that never relabels the raw
upstream result as passed. OCI artifacts, if published separately, belong in
`nvcr.io/0494871591892252/devtech-core`.

## Nico ASTRA follow-up (2026-11-09)

Resource rejection logging now emits full inventories only with explicit debug
tracing. This prevents a rejected command from synchronously dumping hundreds
of thousands of resources. SF read-only PFCC requests delegate to the physical
parent; writes and other ownership checks remain restricted. Regression tests
cover both boundaries.

The retained Spark4 Nico-managed fixture booted both tenant OSes and passed
bidirectional HTTP and full-MTU ICMP over BF4 and all eight CX9/Weave PF pairs.
A post-convergence check passed 48/48 packets. The fabric required separate
routing domains for each plane and a common gateway MAC across a card's planes.
Those are lab configuration changes, not DOCA Flow changes.

The live builds include staged fixes and are not claimed to be a clean rebuild
of this MR head. This was a custom functional probe, not a rerun of the upstream
physical suite. RDMA, isolation, performance, BF4 secondary-path redundancy,
and cold provisioning remain unqualified on this candidate.
