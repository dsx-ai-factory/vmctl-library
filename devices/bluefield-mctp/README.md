<!-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved. -->
<!-- SPDX-License-Identifier: MIT -->

# Experimental BlueField MCTP device

Build against the Core SDK pinned in `deps/vmctl`. The device uses
`I2CTarget` and `I2CResponder` for SMBus transactions and `ArmPlatform`
with platform-bus placement for the DPU boot-control interface. Rebuild the
native QEMU runtime from the same Core revision before deploying on Arm KVM.

This experimental model implements single-packet MCTP discovery over SMBus at
I²C bus 5, seven-bit address `0x32`, for the stock DPU BMC. It handles Set/Get
Endpoint ID, Get Endpoint UUID, and Get Message Type Support. It accepts the
NC-SI Clear Initial State and Select Package for package 3, as observed in
stock BMC traffic. It also answers the observed NVIDIA OEM host-privilege
query with an all-default value for this virtual model. It does not enforce DPU host
privileges and does not support changing them. Other NC-SI commands are unsupported.
Unsupported OEM replies retain the manufacturer ID and available OEM header.
The observed strap-options query returns an empty validity mask, and the
single management channel reports no optional NC-SI capabilities.
The observed host RShim access query returns disabled, matching the earlier
prototype; it does not inspect or control the separate BMC-side RShim device.
The model also reports DPU mode and accepts an idempotent host-RShim disable;
it does not enforce access control or support enabling host RShim.
The host privilege configuration query likewise reports host RShim disabled
and other modeled fields at zero; it does not enforce those settings.
Its bit ordering is inferred from the firmware's field list and still needs
validation against the BMC's decoded value.
The current and pending ATF, BMC, CEC, and NIC version queries report the
synthetic inventory value `0.0.0`. UEFI queries return the version recorded in
the pinned stock BFB metadata. These values do not measure running firmware or
imply a real firmware update. The DPU VM
executes QEMU firmware, not BlueField ATF. The response layout and the BMC's
interpretation of this value still need live validation.
The DPU-side `boot` port exposes the MLNXBF04 ACPI device and four MMIO
resources using Core's ArmPlatform SDK. The stock mlxbf-bootctl driver verifies
the firmware UUID and issues the OS-up call when bfup writes to sysfs. That
call publishes NC-SI OS state 5 (OS up) to the BMC. A DPU VM reset publishes 0
(booting), and a BMC reset requests the current state. The endpoint starts at
0xff (unknown) until it receives a state from the DPU. A kexec that skips the
VM reset can retain state 5. The device reports OS state only. The stock BMC
owns its Redfish power state and its translation of NC-SI values into
Redfish boot progress. Earlier lifecycle results used the guest hook.

## Stack configuration

Add this fragment to the existing BMC and DPU VM definitions. The build path
is relative to the stack file and assumes it lives at the library root.

```yaml
devices:
  nico-mctp:
    build: ./devices/bluefield-mctp
    parameters:
      uuid: "af03ea16-877c-40c0-aee9-cc5c50b38508"
vms:
  bmc:
    devices:
      mctp:
        source: nico-mctp
        port: ncsi
  dpu:
    devices:
      bootctl:
        source: nico-mctp
        port: boot
```

The BMC VM must expose SMBus 5. The Arm KVM DPU VM must run a guest image
whose `mlxbf-bootctl` driver binds to MLNXBF04 and whose userspace signals
OS-up through that driver. Verify both in the installed BFB when changing
guest images.

Each logical device requires a stable, non-nil canonical `uuid` parameter;
use distinct UUIDs for distinct DPUs. The `uefi_version` parameter supplies
the pinned BFB inventory value (1–24 printable ASCII bytes). EID assignment is volatile and clears
when the device resets. Invalid lengths, PECs, source addresses, fragmented
messages, and unsupported message types are dropped. The device does not yet
implement multi-packet MCTP, full NC-SI channel setup, or checkpointing.

The stock BF-26.04-8 BMC was tested with the current vmctl I²C ABI.

Run `go test -race ./...` and `go vet ./...` here. The tests include the exact
Set Endpoint ID request captured from the stock BMC, invalid PEC rejection,
response delivery, EID reset, UUID validation, and captured Select Package and host
privilege, host RShim access, host privilege configuration, and modeled ATF
and BMC version query requests.

The optional `bios` port exposes current and staged HostPrivilegeLevel and
InternalCPUModel settings over I²C bus 9 at address 0x52. A new boot identity
from the DPU applies staged settings. The companion stock BMC overlay publishes
these attributes through its BIOS manager. The optional erase register stores request bytes only. The stock BMC recipe
uses the vendor environment writer. Disk erasure remains unimplemented.
