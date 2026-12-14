<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# BlueField-3 FRU inventory device

This read-only device supplies per-DPU inventory to stock BlueField-3 BMC
firmware. It has two independently attached I²C ports:

| Port | Placement | Contents |
| --- | --- | --- |
| `fru` | Bus 2, address `0x50` | A 16 KiB EEPROM with checksummed IPMI FRU board/product areas and an optional bootloader management MAC at offset `0x79`. |
| `ipmb` | Bus 9, address `0x30` | IPMB device identification, SDR locators, FRU 18 (`bf_fru`) base-MAC inventory, optional FRU 1 (`fw_info`) firmware inventory, and FRU 20 (`dmidecode_info`) card identity. Replies are controller writes to requester address `0x20`. |

The IPMB inventory advertises an Ethernet-only BlueField-3 with 256 MACs and no
GUIDs. It implements the inventory operations used by the BF-26.04-8 firmware;
it is not a general IPMI controller, writable FRU store, or power controller.
The fixed manufacturing date is 2026-10-03 UTC. There is no dependency on vendor
firmware files or a live DANTE deployment to build this device.

## Requirements

Use a Core build with native I²C targets and `device.I2CResponder`, introduced
by [vmctl MR 368](https://github.com/dsx-ai-factory/vmctl/pull/368). The library's
`deps/vmctl` pin supplies those SDK APIs for checkout builds.

Real VM operations require a client, daemon, and managed QEMU frontend from a
compatible Core build. Install its native-device and device-build dependencies
through `vm host setup`. The receiving controller must support asynchronous
I²C target writes. Both ports attach to the `bluefield3-bmc` board profile.

## Build and bind

From the library checkout, build a local device package with the installed,
compatible `vm`:

```sh
vm devices build ./devices/bluefield-fru --tag bluefield-fru:dev
```

Alternatively, declare the source in a stack. The following fragment adds both
ports to an existing BMC VM configured with the `bluefield3-bmc` board profile:

```yaml
devices:
  inventory:
    build: ./devices/bluefield-fru
    parameters:
      serial_number: VMCTL-BF3-001
      management_mac: "02:00:00:02:00:01"
      pf0_mac: "02:00:00:02:00:02"
vms:
  bmc:
    devices:
      eeprom:
        source: inventory
        port: fru
      ipmb:
        source: inventory
        port: ipmb
```

These are existing stack fields. Bus/address placement is fixed in the package;
do not set `pci_address`. Only one attachment can claim each target on a BMC.
Attach the two ports of one logical device to the same BMC, and create a separate
device instance with its own inventory parameters for every DPU.

| Parameter | Contract |
| --- | --- |
| `serial_number` | Optional; defaults to `VMCTL-FRU-01`. Use 2–63 printable ASCII characters. For NICo inventory, match the DPU's SMBIOS serial. |
| `management_mac` | Optional; nonzero unicast six-byte MAC used by the BF-26.04-8 bootloader. Match the BMC management NIC. Omitting it leaves the EEPROM's bootloader MAC bytes erased. |
| `port0_mac` / `port1_mac` | Optional physical uplink MACs. Exported as BlueField IPMB FRUs 13 (`eth0`) and 14 (`eth1`). |
| `oob_mac` | Optional DPU OS out-of-band interface MAC. Exposes the oob0 IPMB FRU for system Ethernet inventory. |
| `pf0_mac` | Required when `ipmb` is attached; nonzero unicast six-byte base MAC for the DPU. Match the paired mlx5 device's `mac` parameter. |

For IPMB diagnostics, set `probe_bmc_device_id=true` on one test board. On its first
inventory request the FRU uses the STOP callback to send Get Device ID back
to the BMC at address `0x20`. It returns the deferred inventory reply when
the BMC returns a matching response, including an error completion. If the
BMC retries inventory first, it answers the retry normally. The VM runtime
log records the probe result. After receiving a matching response, the probe
stays complete for the lifetime of the attachment.

The board area starts at 0x100 and the product area follows it, reserving the
bootloader MAC slot for every serial length. This changes the EEPROM image
digest from the original DANTE firmware trial.

Reset clears the EEPROM cursor and pending IPMB request/reply state while
preserving configured inventory. EEPROM data writes are NACKed after the
two-byte offset. Repeated START reads preserve that offset, and reads wrap at
16 KiB. FRU reads return at most 247 inventory bytes per response so the count,
headers, and checksums fit the native ABI's 255-byte reply limit.

The frontend permits one reply queued or in flight per attachment. It can skip
reply callbacks while busy and discard replies on invalid destinations, address
NACK, reset, or close. There is no delivery acknowledgement to the model or
automatic retry. Requesters must use timeouts and retries. I²C checkpointing is
unsupported. See Core's [I²C interface contract](https://github.com/dsx-ai-factory/vmctl/blob/09202a8416a3cca8f8d3fd99bb2408a25ecc0117/docs/device-interfaces.md#i²c-targets).

The IPMB port accepts optional string parameters `uefi_version`, `bsp_version`,
`atf_version`, `nic_version`, `os_version`, `ofed_version`, `psid`,
`node_guid`, and `system_image_guid`. It advertises the `fw_info` record when
at least one value is supplied. The `bf_fru`, `dmidecode_info`, and `fw_info`
areas end at their text terminator so the BMC does not have to read unused bytes
over IPMB. The BMC firmware supplies its own version and power and task state.

## Validation

```sh
go -C devices/bluefield-fru test -race ./...
go -C devices/bluefield-fru vet ./...
```

The tests cover EEPROM image bytes, FRU checksums, distinct MAC and
serial parameters, EEPROM transactions and wraparound, malformed IPMB requests,
SDR/FRU discovery, clipped reads, reply sizes, and reset. The native test builds
and opens the actual shared library through its C ABI, exercises both ports,
and verifies that a missing `pf0_mac` fails attachment. It needs Go with cgo and
a C compiler; it creates no VMs.

These checks do not boot the stock firmware or exercise QEMU's asynchronous
I²C reply scheduler. DANTE MR 191 records the original firmware acceptance
scope. The extracted library device needs its own firmware acceptance before
claiming end-to-end deployment coverage.

## Provenance and licensing

Adapted from the NVIDIA-authored, MIT-licensed `bluefield-fru` assets in
[DANTE MR 191](https://github.com/NVIDIA/dante/pull/191), at revision
`eb4f1279666a9afb2135d37afbedf79ee20258b2` under
`orchestration/blueprints/dsx/lib/nico_vm/assets/adapter/bluefield-fru/`.
The library adds reset handling, bounded reply chunks, parameter diagnostics,
packaging, and standalone validation. Original copyright and MIT licensing are
preserved; see [LICENSE](LICENSE).
