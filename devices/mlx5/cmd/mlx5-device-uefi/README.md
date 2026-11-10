<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# mlx5 with stock ARM64 UEFI

This device package supplies the existing upstream iPXE `golan` Ethernet driver
as an ARM64 PCI expansion ROM on its `host` port. Stock EDK II/AAVMF firmware
loads that driver from the emulated NIC and uses its Simple Network Protocol
(SNP) interface for HTTP boot. The firmware image and guest disk do not contain
the driver. The `dpu` and `dpu-b` ports expose native PCI functions without a ROM.

From the Library repository root, build the ROM before building the device
package:

```sh
bash devices/mlx5/cmd/mlx5-device-uefi/build-rom.sh
```

For BF4 (`15b3:a2df`), pass `15b3a2df` to the same script; its ROM and
provenance are generated under `../../shared/optionrom/rom/15b3a2df/`.
The BF4 primary `host` port uses this ROM; its other host and DPU ports
do not advertise an option ROM.

The script downloads and verifies a pinned iPXE source archive. Building on
an x86 host requires the `aarch64-linux-gnu-` cross compiler; `CROSS` can override
that prefix. Standard iPXE build dependencies, curl, Python 3, make, tar,
and a host C compiler (`HOST_CC`, default `cc`)
are required. `IPXE_BUILD_DIR`, `IPXE_JOBS`, and `IPXE_DEBUG` are optional.
Generated ROM bytes, their hash and provenance (`../../shared/optionrom/rom/15b3a2dc/SOURCE.json`), and the iPXE
license are generated in `../../shared/optionrom/rom/15b3a2dc/` and kept outside Git.
The `cmd/mlx5-direct` entrypoint uses these generated files. The generated ROM is embedded by Go when the
device package is built. Keep the corresponding source archive with any
distributed ROM.

The build uses upstream `CONFIG=qemu`. This selects `EFI_DOWNGRADE_UX`, leaving
boot selection and the first HTTP download to UEFI's network stack instead of
installing iPXE's competing LoadFile boot service. An NVIDIA-authored build-time transformation binds each
successful NODNIC probe to its own removal callback. Upstream re-queries PCI
capabilities during removal; a failed query at `ExitBootServices` can select
normal-driver cleanup for NODNIC private state and crash the firmware.
The transformation avoids that teardown-time query, without changing normal-driver
cleanup. Its SHA-256 is recorded in `../../shared/optionrom/rom/15b3a2dc/SOURCE.json`, and prepared source trees
are cached separately by transformation hash. No proprietary NVIDIA option ROM is used.
`prepare-driver.py` verifies the exact upstream driver hash before changing
the customer-fetched source. No upstream context or removed code is stored
in a distributed patch. Generated source and ROMs retain the applicable iPXE
licenses, including GPL-2.0-or-later for the golan driver.
The generated ROM is unsigned;
the tested firmware has Secure Boot disabled.

To verify the source transformation before building a ROM, run
`python3 devices/mlx5/cmd/mlx5-device-uefi/test-prepare-driver.py /path/to/downloaded/golan.c`.
This reproduces the upstream failure, verifies the prepared driver and rejects
unexpected or already-prepared sources.

An additional patch preserves the upper 32 bits of the normal driver's command
queue DMA address. The pinned source writes zero to that register, so firmware
allocations above 4 GiB cannot initialize the NIC. `test-command-address.py`
compiles the actual queue setup function and checks addresses below and above
that boundary. Another patch applies big-endian conversions when updating the
normal driver's checksum flags and QP limit; `test-capability-byteorder.py`
checks the actual setter and verifies that unrelated capability bits survive.
The final patch registers BF4 PCI ID `15b3:a2df` with the same driver.
All patch hashes are recorded in the generated provenance.

The ROM build runs `test-driver-dispatch.py` with the host C compiler before
cross-compiling. It compiles the actual iPXE probe/remove dispatch with mocked
hardware operations and covers capability changes, mixed driver modes, and
failed probes. It fails on the unpatched pinned source. A live regression must
chainload an ARM64 Linux kernel and initramfs through the native NIC and reach
Linux past `ExitBootServices`; an iPXE banner alone does not exercise teardown.

Point the stack device build entry at `cmd/mlx5-direct`. A blank host
can use `firmware: /usr/share/AAVMF/AAVMF_CODE.fd`, `arch: aarch64`, and an
explicit `nics: []` under stack format `0.6`. Bind its sole native device to
the device's `host` port. Bind the DPU to its `dpu` port (and optionally `dpu-b`) and configure its existing software OVS forwarding to the PXE network.
Use the normal `vm stack up` workflow; configure native DPU forwarding
before booting the blank host. The private native QEMU frontend must include
PCI ROM support. Older frontends cannot run a device declaring `pci_rom_bytes`.

Arm network boot through the bound BMC. The ROM provides a driver, not a boot
policy override: an ordinary `vm start` or `vm restart` can select strict
disk-first boot and leave the network driver unconnected. A BMC-managed reset
reapplies its configured persistent boot order before starting the host.
Manual UEFI `connect -r` is a diagnostic, not a replacement for that policy.

The DHCP service should return an ARM64 EFI payload for the UEFI HTTP client
(architecture 19, vendor class `HTTPClient`). A downloaded `snponly.efi` uses
the same SNP interface; return its second script when DHCP user class is `iPXE`.
Stock firmware may try PXE IPv4 and IPv6 before reaching HTTP IPv4, so allow
those attempts to time out when only HTTP boot is provisioned.

The emulator implements the Ethernet NODNIC revision 1 register interface,
one port, UAR send doorbells, DMA receive descriptors, and polling completions.
Preboot traffic traverses the same DPU packet connection and port policy as
the Linux driver. DMA faults stop preboot queues; disabling the interface or
resetting the device releases their state. The firmware interface has a
4 KiB ring limit and a 1024-entry completion queue. Interrupt delivery and
InfiniBand preboot are not advertised as part of this interface.
