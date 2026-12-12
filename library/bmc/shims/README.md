<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# BMC guest shims

`vm-bmc-virsh` implements only the virsh command subset that `bmc-mock` uses
for target power state, lifecycle, boot-source override, and DPU configuration
media. It translates power commands to the vm daemon BMC protocol on host
AF_VSOCK CID 2, port 4051, and configuration-media commands to the daemon's
target-scoped media protocol on port 4052.

The domain argument is the fixed placeholder `power-target`. It is never sent
to the host. The vm daemon authenticates the calling guest by its kernel-
reported CID and resolves the only permitted target from the stack's durable
`power_target` binding.

Build the image payload with:

```sh
./library/bmc/shims/build-amd64.sh
./library/bmc/shims/build-arm64.sh
```

These commands are standalone developer builds. Library image builds use
`library/bmc/build-inputs.sh` to stage sources and pinned toolchain inputs inside
`build/inputs`. The image recipe compiles the shim with the pinned Go toolchain
inside the guest after cache lookup; it does not require host Go compilation.

The shim accepts `dumpxml [--inactive]` and `define` only for bmc-mock's bounded
disk/network boot-order sequence. The vm daemon keeps one definition, so the
live and saved definitions are the same. Both list bmc-mock's CD-ROM drives as
`<disk>` devices, `Cd` at `sdb` and `ConfigCd` at `sdc` (aliases
`ua-bmc-mock-vmedia-Cd` and `ua-bmc-mock-vmedia-ConfigCd`), so bmc-mock finds
them at startup and does not attach them. A DPU BMC configures only
`ConfigCd`. A network-first definition arms durable one-shot state on the bound
target; a disk-first definition disarms it. The daemon consumes the pending
override only after a successful target launch.
The shim also exposes `boot-once-media power-target MEDIA_ID`,
`boot-selection power-target`, and `boot-default power-target` as explicit
BMC extensions. They select one exact inserted medium, query pending and
reserved intent, and cancel pending selection over the authenticated power
vsock connection. See [BMC media boot once](../../../docs/bmc-media-boot-once.md)
for the protocol, recovery semantics, and firmware validation status.

## Power generation

`vm-bmc-virsh power-generation power-target` prints the bound target's power
state and the daemon's count of its power transitions as one JSON line:

```json
{"power_state":"on","power_generation":17}
```

`power_state` is `on`, `off`, or `unknown` while a transition is in progress.
`power_generation` only grows, survives daemon restarts, and changes whenever
the target's power changes, whoever asked: this BMC, a native device, a `vm`
command, or a guest that powered itself off. The BMC adapter answers a repeated
board cycle request from the cycle that just ended only while the number is
unchanged; see the
[board power controller](../../../devices/board_power_controller/README.md).
A daemon that predates the count rejects the request, and the command fails.

`vm-bmc-virsh board-full-power-cycle --power-generation power-target` runs the
board cycle and, once the device reports the board on, prints the same line.
The count is read after the cycle ended and before the command returns, so
every later change to the target's power is a change from the printed value; a
change made while the command was still running is concurrent with the cycle.
The cycle's own result is unchanged: a failed cycle fails as before and prints
nothing, and a completed cycle whose count cannot be read still succeeds,
prints nothing, and writes a warning to standard error. The count covers the
bound target only, not the board's other machines. Without
`--power-generation` the command behaves exactly as before.

## Configuration media

For DPU configuration media, the shim accepts only bmc-mock's
`domblklist --details`, `update-device`, `attach-device`, and `detach-disk`
forms for the fixed `power-target`. `update-device power-target FILE` with
`--config`, `--live`, or `--live --config` changes the medium in place: a raw
`ConfigCd` device at `sdc` with an HTTP(S) source inserts it, and the empty
drive ejects it. The daemon keeps one medium, at `sdc`, so `Cd` at `sdb`
accepts only the empty drive. `attach-device` with the same flags accepts only
an empty owned drive, which is always present, and changes nothing. The
earlier `attach-device ... --persistent` form validates a read-only raw
`ConfigCd` device at `sdc`. An insert fetches the HTTP(S) block image into a
bounded temporary file and composes daemon `list`, `create`, `insert`,
`eject`, and `destroy` operations. It still rejects general libvirt
inventory, other device forms, arbitrary disks, suspend, resume, and NMI
commands and never reports success for effects it cannot apply.
The media boot extensions do not map Redfish `Cd` or `UefiTarget` to an
arbitrary attachment.

`domblklist --details` reports the opaque identity as `vm-media://MEDIA_ID`.
Reinserting identical content (digest and size) retains the inserted volume and
its identity. Downloads finish before existing media is removed, so a failed
download cannot discard the attached provisioning medium.
