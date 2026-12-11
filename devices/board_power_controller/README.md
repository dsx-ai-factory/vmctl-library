<!-- SPDX-License-Identifier: MIT -->
<!-- Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved. -->

# Board power controller

Bind one instance per board. The daemon must include vmctl #382 (included in the pinned core revision) to authorize power operations when sibling ports are unbound. Before changing power the device checks the configured target bindings and rejects missing or additional bound targets. To control one to eight arbitrary VMs, set
`parameters.host_count` on the device instance (for example, `host_count: "4"`).
Attach the controlling BMC to `management` and each target VM to a consecutive
port from `host1` through the configured count. A full cycle powers off in
descending order and powers on in ascending order. Each power-on waits for
vmctl to acknowledge the previous VM start. Guest services may still be booting.

Omitting `host_count` selects the original NICo wiring. Bind the host BMC to `management`, the compute
host to `compute`, the DPU to `dpu`, and its BMC to `dpu_bmc`. Only the host
BMC gets a PCI function (1234:11f2). The other three attachments are daemon
power handles and have no guest-visible registers.

A host Redfish `FullPowerCycle` submits one 32-bit command (5 at BAR0 offset
zero). On a board-attached HPE host BMC, `AuxCycle` on the OEM
`HpeComputerSystemExt.SystemReset` action runs the same full-board cycle. It
accepts a running host and powers the host on at the end of a successful
cycle. The device owns both halves of the
cycle. It attempts ordered restoration even if a power-off fails or the caller
disconnects. A target start failure stops the sequence before dependent targets
start. Concurrent Redfish cycle requests share the operation. For 65 seconds
after completion, a cycle request is that cycle's retry and receives the same
result, also when the cycle failed, as long as the BMC has run no other host
power command since the cycle started. A request that failed before the device
was asked to cycle, for example while the boot order was applied, ran no cycle
and has no retries: the next cycle request is tried in full. Wait until that window expires to request
another cycle, or send any other host reset request first: once the BMC has run
one, for example `ForceOff`, the next cycle request runs a new cycle.

The BMC runs its power commands one at a time, and the order in which it runs
them decides this, not the order or time in which the requests arrived. A
command it ran before a cycle, even one that was still running when the cycle
was requested, leaves that cycle's retries alone. A command it accepted while a
cycle ran does not disturb the cycle. It runs after the cycle, and the cycle
then has no retries. Every host power command counts: a Redfish reset, the
start or reset of a `VM.BootOnce`, and a restart through bmc-mock's IPMI
stand-in. A command that fails counts too, because it may have changed the
host's power. A request the BMC refuses runs no command and changes nothing,
and neither does a repeated `VM.BootOnce` for a boot that was already accepted.
One failed command does not count: the start or reset of a `VM.BootOnce` that
failed while the shim still holds the armed boot selection with no attempt
recorded, which shows that it did not run. A
successful cycle records the completed reset in bmc-mock’s integrated event
log on profiles that expose it.

The Redfish request waits up to three minutes. The BMC watches for
acknowledgement for up to five minutes from the start of the cycle. If the
device confirms the cold boot after the request times out, the BMC accounts
for the applied boot policy even if the host has since powered off. The retry
window starts when the BMC observes that late result, and the same rule
applies: a host power command the BMC ran after that cycle started, also while
it still watched for the late result, ends its retries. PATCH requests that
change boot settings wait during the initial request and receive HTTP 409
while the BMC is still watching for a late result.

A standard `ForceOff` powers off the host. For a subsequent `On` or `ForceOn`, or a Redfish `ForceRestart`, the shim first issues command 6 to ensure the
preceding targets are on, then bmc-mock resets the host normally. For numbered
ports, wire the host being reset last. This also applies to an HPE legacy
`GracefulRestart` that the adapter maps to `ForceRestart`. An in-guest reboot
does not call the Redfish adapter.

The original BAR0 level commands (1 for off and 2 for on) remain available. Each accepted level request reapplies that level to the rails.
Readback 0 means unknown, 1 off, 2 on, 3 busy, 4 failed, and 6 reset
dependencies ready. Readback 7 means the host completed its cold boot but an
auxiliary rail failed to power off. The shim exits with status 7 so the BMC can
consume the one-time boot override and still report the board failure. An acknowledgement confirms the VM power operation.
Guest services may still be booting.
