<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Pinned NICo `bmc-mock`

This directory builds the VM BMC application: the [`vm-bmc-mock`](../adapter/)
adapter on NVIDIA's public [`infra-controller`](https://github.com/NVIDIA/infra-controller)
`bmc-mock` library. [`source.env`](source.env) pins the commit, immutable
archive URL, and SHA-256. The NICo controller and Scout retain their separate
default in [`library/nico/source.env`](../../nico/source.env); advancing this
BMC pin does not advance their revision.

The pinned profile registers the HPE auxiliary reset action. The VM adapter uses that route for attached board controllers.

The adapter and upstream replace the former downstream patches and their Rust
regressions (`tests/command_line.rs`, `tests/contracts.rs`):

| Former patch | Now |
|---|---|
| `persistent-libvirt-boot-order.patch` | Upstream restart-semantics flag (`restart_loads_persistent_definition`), which the adapter sets |
| `once-libvirt-boot-override.patch` | The same upstream flag: a completed reset or reboot consumes a one-time override |
| `dpu-config-media.patch` | Upstream; the adapter configures the DPU's `ConfigCd` |
| `boot-once-virtual-media.patch` | The adapter's `Oem.VM.MediaId` and `#VM.BootOnce` |
| `nvswitch-tray-profiles.patch` | Upstream gives trays power callbacks; the adapter's CLI accepts the tray profiles |

| `hpe-warm-reset.patch` | The adapter's opt-in `--hpe-ilo5-legacy-graceful-restart` (below) |

Assembly adds a board-cycle request to the pinned libvirt actor. The actor applies the effective boot order, waits up to 195 seconds for the board shim, and reports a confirmed cold boot through its normal power-state refresh. Before the actor runs any other power command, it forgets a board cycle whose request timed out, so that cycle's late result answers no later cycle request. On request the actor runs the shim's reporting form of the cycle and returns the host's power generation the shim printed with the cycle's result. A late result answers one request; the adapter remembers it from then on.

### HPE iLO 5 legacy `GracefulRestart`

With `--hpe-ilo5-legacy-graceful-restart`, a BMC whose Redfish service root
reports vendor `HPE` runs a `ComputerSystem.Reset` with `ResetType`
`GracefulRestart` as `ForceRestart`. That is what HPE iLO 5 firmware before 2.90
did; HPE documents it as a defect fixed in 2.90 (advisory a00133982en_us).
Current iLO firmware restarts gracefully, and the result depends on the
operating system, so a host still in firmware may never restart.

The option is off by default. Enable it only for a controller that sends
`GracefulRestart` to HPE BMCs and relies on the old forced restart. It has no
effect on BMCs of other vendors, including a BlueField DPU's BMC in an HPE host,
or on other reset types. The launcher passes it when
`BMC_HPE_ILO5_LEGACY_GRACEFUL_RESTART=true`. Adapter test:
`hpe_ilo5_legacy_graceful_restart_is_opt_in`.

### Host serial number

bmc-mock derives a host's serial number from its BMC's MAC address. With
`--chassis-serial SERIAL`, the BMC reports `SERIAL` instead as the host's
Redfish system and chassis `SerialNumber`, for example the serial in the host
VM's SMBIOS, so that a client comparing the two finds the same host. The host's
DPUs keep their serials. Only a host-role BMC with the
`hpe_proliant_dl380a_gen11` profile accepts it, because that profile's system
and chassis both report the host's serial; other profiles, and DPU BMCs, whose
serial must match their host's inventory, refuse it at startup. A serial is
letters, digits, `.`, `_` and `-`.

The launcher passes it when `BMC_CHASSIS_SERIAL` is set; unset or empty keeps
the MAC-derived serial. Adapter test:
`chassis_serial_replaces_the_mac_derived_serial`.

## Upstream firmware and persistence

The launcher passes these upstream options, which the adapter accepts with
upstream semantics:

```text
--dpu-bmc-firmware VERSION
--dpu-uefi-firmware VERSION
--dpu-bsp-firmware VERSION
--dpu-cec-firmware VERSION
--dpu-nic-firmware VERSION
--state-file /var/lib/vm-bmc-mock/accounts.json
```

The guest directory remains mode 0700 and is mounted into each replacement
container. Upstream reads the old patch's version-1 account document, including
previously renamed usernames, without conversion. The adapter test
`state_file_loads_a_legacy_account_snapshot` loads that legacy document and
verifies that its accounts survive an upstream save.
Deploy the new launcher and new mock image together: `--account-state-file` is
no longer supported.

Password updates persist asynchronously, with retries after failed saves and a
final save during orderly shutdown (`SIGINT` or `SIGTERM`). A successful Redfish PATCH does not promise
that storage is already durable. Invalid or unreadable state fails startup.
The state file contains plaintext simulator credentials and belongs to the
guest disk; deleting the VM deletes that state.

New username updates are not supported. Upstream rejects a username-only PATCH;
when a password is also supplied, it updates the password and ignores the
username. Do not rely on the retired patch's username or strict-field validation.

For a reboot check, copy [`probe.py`](../tests/account-persistence/probe.py) into
a disposable host BMC guest. Run `sudo python3 probe.py prepare`, reboot with
`vm restart <bmc>`, then run `sudo python3 probe.py verify`. Preparation waits for
the changed password to appear in the saved snapshot. Verification checks a
changed guest boot ID and uses session creation to check the new and old
credentials. Remove the disposable VM after testing; the probe leaves its
password changed.

## Build and test

[`assemble.sh`](assemble.sh) verifies the archive digest, extracts it, applies
the carried patch with fuzz disabled, copies the adapter to
`crates/vm-bmc-mock`, and applies the adapter's `Cargo.lock.patch`.
[`build.sh`](build.sh) builds the OCI image from that workspace with
[`Containerfile`](Containerfile), whose entrypoint is
`/usr/local/bin/vm-bmc-mock`. [`image-reference.sh`](image-reference.sh)
derives the default tag from the commit with a fixed `-vm` suffix:

```sh
./library/bmc/bmc-mock/image-reference.sh localhost:32000/nico
./library/bmc/bmc-mock/test.sh
```

The test runner assembles the same workspace, then runs the adapter's tests and
clippy, and upstream `bmc-mock`'s own tests with the carried patch. It skips
only the real-IPMI integration when `ipmitool` is unavailable. No VM or OCI
publication is needed for these tests.

To advance the pin, update its commit, URL, and digest together, port the
carried patch, regenerate the adapter's `Cargo.lock.patch` if upstream's lock
moved under it, and run the tests. The library build derives its local container
reference from this pin. Rebuild the parent image that packages the BMC, then
its children; building a child does not rebuild changed parent source.
Adapter-only changes retain the same tag, so existing guests may still hold an
older locally cached image.

The BMC VM build uses `build.sh IMAGE_REFERENCE --local`, and other builds can
use `build.sh IMAGE_REFERENCE --archive OUTPUT.tar`. These verify the same
source pin, assemble the same workspace, load the result locally, and, for
`--archive`, save a Docker archive without a registry push. The one-argument
registry build remains available for existing controller builds; its image now
runs the adapter.

Builds that cannot reach Docker Hub, Debian or crates.io directly can set
`BMC_MOCK_RUST_IMAGE` and `BMC_MOCK_RUNTIME_IMAGE` (the same digests through a
registry mirror), `BMC_MOCK_DEBIAN_MIRROR` (a bookworm mirror URL) and
`BMC_MOCK_CARGO_REGISTRY` (a sparse registry URL, `sparse+https://...`).
`build.sh` passes each one that is set to [`Containerfile`](Containerfile);
unset, the build uses upstream's images and sources.
