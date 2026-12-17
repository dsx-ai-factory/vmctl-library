<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: MIT
-->

# GPU fault injection

One GPU of a tray can be failed and recovered while its VM runs. The fault is
a state of the simulated device: the PCI function stays present and bound,
its identity and fabric registers keep working, and only its health register
changes. Guest software can read the health from the stub driver and react to
the `change` uevent. Nothing is failed unless an operator asks.

## Control

The tray declares [device storage](../../deps/vmctl/docs/device-filesystem.md),
shared by its four GPU functions. A GPU is failed exactly while a marker file
named after its index exists in the root of that storage:

| Marker | GPU |
| --- | --- |
| `fault-gpu0` | port `gpu0`, GPU index 0, module ID 1 |
| `fault-gpu1` | port `gpu1`, GPU index 1, module ID 2 |
| `fault-gpu2` | port `gpu2`, GPU index 2, module ID 3 |
| `fault-gpu3` | port `gpu3`, GPU index 3, module ID 4 |

The marker's content is ignored. Any other name fails nothing. Each attached
GPU looks for its own marker once a second from a worker, so a change reaches
the register within about a second and the guest's uevent within another half
second. Creating and removing a file are each atomic, so no partial state is
ever read. If the storage cannot be read, the GPU keeps its current health and
the device logs the error once.

The tray is selected by its device: every tray is a separate device with its
own storage. vmctl keeps the storage under the state directory of the user
that owns the stack, and that user can write it without further privileges.
vmctl has no command that writes a device's storage, so the operator writes
the marker directly:

```sh
# The tray is the device named `tray` in the stack `lab`.
state=${VM_STATE_DIR:-$HOME/.config/vm}   # or the --state-dir in use; see `vm state list`
id=$(vm device inspect lab/tray --format json | sed -n 's/^  "id": "\(.*\)",\{0,1\}$/\1/p' | head -n 1)
storage=$state/devices/$id/files

touch "$storage/fault-gpu1"   # fail GPU 1 of that tray
rm "$storage/fault-gpu1"      # clear the fault
ls "$storage"                 # list the tray's injected faults
```

The path below the state directory is how vmctl lays out device storage at the
pinned Core revision. It is not a documented vmctl interface; if Core gains a
command that writes device storage, prefer it.

## Lifetime

The marker is the whole state, and the device never creates or removes one.

- **Guest reboot, VM restart, PCI reset, `vm stack up`:** the fault persists.
  A marker left in place fails the GPU again as soon as it attaches, as a
  broken part stays broken across a power cycle. The device logs
  `fault injected` each time this happens.
- **Clearing:** only removing the marker clears a fault.
- **`vm stack down`:** removes the device and its storage, and with it every
  fault. A new stack starts with no faults.
- **Checkpoints:** health is not part of the GPU's checkpoint state. Device
  storage is, so a marker travels with the stack's files and a restored GPU
  takes its health from the marker in its own storage.

## Registers

The health block follows the fabric block (`README.md`). It is an addition
within register ABI 3, announced by bit 0 of the features word:

| Offset | Register | Value |
| --- | --- | --- |
| `0x1c` | features | bit 0 set: the health block is present |
| `0x80` | health | `0` ok, `1` failed |
| `0x84` | health generation | counts health changes since the GPU attached |

The features word was reserved and reads zero on a device without the health
block, as do `0x80` and `0x84` there. A guest must read the health block only
when bit 0 is set, so a device without it has no health rather than an `ok`
it cannot back. The health is a single word, so one read is consistent. The generation starts
at zero and wraps; a GPU that attaches with its marker present starts at one.
The fabric generation does not move on a health change, and the reverse.

## Guest

The stub driver reads the features word when it binds. For a GPU with the
health block it exposes `health` in the GPU's sysfs directory, read live:
`ok` or `failed`. It polls the health generation with the fabric generation
every 500 ms and emits one `change` uevent on the PCI device when either
changed. The uevent carries no extra variables; read `health` to learn the
new state.

## Compatibility

The register ABI stays 3, and every register the 0.1.0 stub driver reads is
unchanged.

| Stub driver | Device | Result |
| --- | --- | --- |
| this release | this release | Binds. `health` follows the markers, with a `change` uevent for each change. |
| this release | 0.1.0 | Binds. No `health` attribute and no health uevents; identity and fabric as before. Never reads as failed. |
| 0.1.0 | this release | Binds. Identity and fabric as before. The guest cannot see a fault: there is no `health` attribute and no uevent for a health change. |

A tray created from a package without device storage cannot be updated in
place to this one, since the storage declaration is part of the device
descriptor. Recreate the device, for example with `vm stack down` and
`vm stack up`.
