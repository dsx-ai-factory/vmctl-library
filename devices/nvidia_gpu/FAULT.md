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

The tray tool fails and recovers GPUs. Build it from the Library repository
root, with the pinned Core submodule initialized, and run it as the user that
owns the stack:

```sh
go -C devices/nvidia_gpu/tool build -o nvidia-gpu-tray .
```

The tray is named as `vm device inspect` names it, `STACK/DEVICE`, and the GPU
by its index in the tray, `0` to `3` (port `gpu0` to `gpu3`, module ID 1 to 4):

```sh
# The tray is the device named `tray` in the stack `lab`.
nvidia-gpu-tray fault set lab/tray 1     # fail GPU 1 of that tray
nvidia-gpu-tray fault clear lab/tray 1   # clear the fault
nvidia-gpu-tray fault list lab/tray      # failed GPU indexes, one per line
```

| Command | Result |
| --- | --- |
| `fault set [--state-dir DIR] STACK/DEVICE GPU` | Fails the GPU. Succeeds without change if it is already failed. |
| `fault clear [--state-dir DIR] STACK/DEVICE GPU` | Clears the fault. Succeeds without change if there is none. |
| `fault list [--state-dir DIR] STACK/DEVICE` | Prints the index of each failed GPU, one per line in ascending order; prints nothing and succeeds when none is failed. |

Every tray is a separate device with its own faults. The tool exits `2` for a
usage error and `1` for any other failure, such as an index outside `0` to `3`.
Options come before the tray. `--state-dir DIR` names the vm state directory
that holds the stack; without it the tool uses `VM_STATE_DIR`, else the
default state directory of the user. It does not follow a state directory
chosen by a project's `.vm.cfg` or by `vm state default`; name that one with
`--state-dir`.

A change reaches the register within about a second and the guest's uevent
within another half second.

### Underneath

The tray declares [device storage](../../deps/vmctl/docs/device-filesystem.md),
shared by its four GPU functions. A GPU is failed exactly while an empty
marker file `fault-gpu0` to `fault-gpu3`, named after its index, exists in the
root of that storage; any other name fails nothing. Each attached GPU looks
for its own marker once a second from a worker. Creating and removing a file
are each atomic, so no partial state is ever read. If the storage cannot be
read, the GPU keeps its current health and the device logs the error once.
The tool only creates and removes these markers: it never creates the
storage, and it refuses a symbolic link or anything but a regular file in a
marker's place.

Core has no command that writes a device's storage, so the tool finds it
through `vm device inspect`, in one function, `trayStorageDirectory` in
`tool/fault.go`. It prefers a `files_directory` field in the inspect output,
an absolute path to the device's storage. Core does not report that field at
the pinned revision; the tool uses it as soon as Core does. Without it the
tool falls back to the tray's device id under the state directory, where
Core keeps device storage today. That layout is not a documented Core
interface, and the fallback is the only place that depends on it.
`--storage-dir DIR` in place of `STACK/DEVICE` names the storage directly,
should the layout change first.

## Lifetime

The marker is the whole state, and the device never creates or removes one.

- **Guest reboot, VM restart, PCI reset, `vm stack up`:** the fault persists.
  A marker left in place fails the GPU again as soon as it attaches, as a
  broken part stays broken across a power cycle. The device logs
  `fault injected` each time this happens.
- **Clearing:** only `fault clear`, which removes the marker, clears a fault.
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
`vm stack up`. The tool reports such a tray as having no device storage.
