<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# Firmware control

`cmd/mlx5-direct` exposes host and DPU physical functions with firmware BAR0,
control BAR1, and a PCI vendor capability for MFT. All physical functions expose
the same persistent board identity through PCI VPD; VFs do not declare VPD.
The primary `dpu` function owns firmware authority. Its own requests use bounded
in-process queues; `host` and `dpu-b` use authenticated device peers. Caller roles
come from peer membership, never guest request bytes.

## State and process lifecycle

Every attachment declares `Setup.UseFilesystem()` and obtains `VMD.FS()`
in `OnAttach`. A worker resolves shared boot parameters and identity locally
under an advisory filesystem lock. Host enumeration never waits for a firmware
socket. The primary DPU worker owns later management writes to `firmware.json`.
Storage remains outside VM disks and immutable packages. Missing previously
initialized or corrupt state fails closed. Metadata generation performs no I/O.

The shared `privilege_mode`, `num_vfs`, and `sriov_enabled` parameters own these
settings for every attachment. Both clients may query them; contradictory guest
writes are denied, including DPU writes. An authorized write of the already
configured value is idempotent. Parameter changes use `vm stack up`, which stops
all attachments before applying the new values and restarting them. See
[device boot parameters](README.md#device-boot-parameters).

Each accepted persistent change writes a complete snapshot, syncs it, atomically
renames it, and syncs its directory before replying. A persistence failure is
terminal and cannot become an ACK. Storage I/O runs outside frontend callbacks.
Snapshots are limited to 1 MiB. Version 4 records parameter ownership; older
version 3 snapshots migrate after checking any omitted non-default settings.

PCI capacity is resolved from parameters before enumeration, including deliberate
zero or disabled configurations. Firmware current, next-boot, and factory queries
report the same configured values. Reset does not depend on the firmware peer
and does not change parameter-owned settings. Internal CPU mode remains stored but does not
change CPU topology.

Other saved NV settings take effect when the device authority starts on the
primary DPU's function, that is, when the DPU VM starts and the device attaches.
A reboot of the host VM alone, or an OS reboot inside a running VM, does not
apply them. On the legacy path, saved SR-IOV and VF settings take effect at the
next host reset instead. MNVDA's CURRENT access mode reads the applied values
and NEXT reads the saved ones, so `mlxconfig q` and `mlxfwreset status` list
only the settings changed since. Internal CPU mode always reads its factory
value as current, so a saved non-factory CPU mode stays listed as pending. The
state file records the applied values; builds without this record cannot open
it.

MFRL offers only the warm-reboot reset level. A SET of that level, alone or with
the PCIe link trigger that `mlxconfig set` sends, is accepted and has no effect.
While a saved PF_TOTAL_SF, SR-IOV or VF count change is pending (CURRENT differs
from NEXT), a GET sets `pci_rescan_required`, and `mlxfwreset status` reports
"Reboot external host is required". The bit clears when the change applies:
at the device authority's next start for PF_TOTAL_SF, and at the next host reset
for SR-IOV and the VF count on the legacy path. A reboot of the host VM alone
does not clear it for PF_TOTAL_SF.

Core device storage survives removal of a VM binding. `vm stack down` removes
the logical device and its state; it is not an OS-only replacement operation.
Guest forwarding services do not own firmware state.

## Guest commands

With the pinned Core submodule initialized, build the control CLI from the
Library repository root:

```sh
go -C devices/mlx5 build ./cmd/mlx5-control
```

Install `mlx5-control` in the simulated guest and enable its native PF before
mapping the control BAR. BDFs depend on the guest topology.

On an enabled client function, query the configured privilege mode:

```sh
mlx5-control query --bar /sys/bus/pci/devices/0000:01:00.0/resource1
```

Change privilege mode with the device's `privilege_mode` parameter. The existing
`set-mode` wire operation remains available for compatibility, but contradictory
requests are denied. The role comes from the attachment and cannot be selected
with a CLI option. BAR access holds an advisory exclusive lock to serialize
cooperating guest control processes.

A timed-out request may have been committed. The client abandons its local
mailbox state, and later responses cannot complete another request because
request IDs are random and matched exactly. Query state after recovery before
retrying a mutation. A client killed without cleanup may leave an outstanding
mailbox; reset that client function before using it again. The authority retains
an applied response while its outgoing queue is full, without applying the
mutation again. Reconnect/crash recovery provides current-state queries, not
durable replay of historical response IDs.

## Client control BAR version 1

Registers and 32-byte messages are little-endian. Register accesses use aligned
64-bit reads/writes; input/output buffers additionally accept aligned 1/2/4-byte
accesses. Invalid accesses are inert. These are polling mailboxes with one
outstanding operation per attachment, separate from mlx5 DMA command queues.

| Offset | Register | Meaning |
|---|---|---|
| `0x00` | Identity | Read-only `0x000000014d4c5835` |
| `0x08` | State | Idle=0, busy=1, ready=2, fault=3; reading polls bounded peer queues |
| `0x10` | Doorbell | Submit=1; client acknowledge=2; client abandon=3 |
| `0x18` | Caller | Client's own role |
| `0x20` | Result | Last local peer-queue result; queued is not remote delivery |
| `0x28` | Attachment | Read-only host=1, DPU=2 |
| `0x100` | Input | Client writes request |
| `0x200` | Output | Client reads the authority response |

Messages contain version at byte 0 (u16), operation at 2 (u16), status at 4
(u32, zero in requests), request ID at 8 (u64), generation at 16 (u64), mode at
24 (u32), and reserved zero bytes at 28. Query=1, set-mode=2. Query requests have
zero mode/generation. Mode is trusted-host=1 or zero-trust=2. Response status is
OK=0, denied=1, conflict=2, invalid=3, unavailable=4. Source and destination
identity are carried by the framework, outside guest messages.

## Vendor management compatibility

Stock-driver initialization, MSI-X, SR-IOV, and PF/VF packet forwarding are
implemented and tested by the [standalone workflow](standalone/README.md).
Official MFT tools use a separate PCI VSC/ICMD interface that reaches the same
device worker through authenticated peers. Their privilege TLV reports the configured mode, and conflicting writes are
denied, so both interfaces observe one mode and generation.
The [MFT workflow](standalone/MFT.md) documents the implemented register subset,
permissions, persistence checks, and parameter updates and remaining limitations.
