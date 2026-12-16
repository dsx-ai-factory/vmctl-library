<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# BlueField-3 FRU inventory device changelog

Release history for this asset. Versions are independent of other assets.
Source tags use `devices/bluefield-fru/vMAJOR.MINOR.PATCH`.

## [Unreleased]

### Added

- Read-only 16 KiB EEPROM with checksummed IPMI FRU board and product inventory and an
  optional bootloader management MAC.
- Independent IPMB attachment for device identification, SDR discovery, base-MAC and
  card identity, and optional firmware inventory.
- Per-device serial and MAC parameters, bounded inventory reads, and reset handling that
  preserves configured inventory.

### Known limitations

- Requires compatible Core native I²C targets and I2CResponder support, asynchronous
  controller writes, and the bluefield3-bmc board profile.
- Implements the inventory operations used by BF-26.04-8; it is not a general IPMI
  controller, writable FRU store, or power controller.
- Requesters must handle timeouts and retries; model-level delivery acknowledgement,
  automatic reply retry, and I²C checkpointing are unsupported.
- Historical firmware results do not qualify this release candidate; extracted-device
  firmware acceptance remains pending.
