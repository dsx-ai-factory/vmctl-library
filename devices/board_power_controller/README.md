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
after completion, every cycle request receives the same result, including
failures. Wait until that window expires to request another cycle, or send any
other host reset request first: once the BMC accepts one, for example
`ForceOff`, the window ends and the next cycle request runs a new cycle. A
`VM.BootOnce` that starts or resets the host, and a restart through bmc-mock's
IPMI stand-in, end the window the same way. A request that did not reach the
host leaves the window open: a reset or IPMI restart the BMC answers with a
client error status (4xx), an IPMI restart answered with a success status but
not `"success": true`, a
repeated `VM.BootOnce` for a boot that was already accepted, and a `VM.BootOnce`
whose start or reset failed while the shim still holds the armed boot selection
with no attempt recorded. A `VM.BootOnce` whose start or reset failed in any
other way may have reset the host and ends the window. So does a reset or IPMI
restart answered with a server error (5xx): it may have reached the host.
bmc-mock's IPMI reply folds every backend error into `"success": false`; the
pinned bmc-mock returns those errors only before it queues the restart, and
the adapter relies on that. A request counts from
the moment the BMC passes it on until its outcome is known, and as accepted
from then: the BMC runs it after a cycle that started in between, so that
cycle's result answers no later request either. A request whose handling is
abandoned, for example by a client that disconnects, counts as accepted.

The BMC only sees the requests it accepts itself. The vm daemon carries out
every change to the host's power, also one from a `vm` command, another BMC, a
native device, or a guest that powers itself off, and counts them in the
host's power generation. With a shim and a daemon that report the generation,
the BMC reads it when a cycle ends, and before a later cycle request is
answered from that cycle it reads it again: the request joins the cycle only
if the value is unchanged, and runs a new cycle if it differs or cannot be
read. The rules above still apply at an unchanged generation, because a
request the BMC has accepted may not have reached the daemon yet. With a shim
or a daemon that does not report the generation, the cycle runs as before and
only the rules above decide.

A host BMC keeps its last successful cycle in
`/var/lib/vm-bmc-mock/board-cycle.json` (the adapter's `--board-cycle-file`):
the generation the cycle ended at and the time. After a restart of the BMC
service, a cycle request within the 65 seconds joins that cycle if the daemon
still reports its generation. The file is removed when the BMC accepts another
host power request or starts another cycle, and a request that turns out not
to have reached the host does not bring it back. A failed cycle and a cycle
that ended at no known generation are not kept, so a restart forgets them and
the next cycle request runs a new cycle. The window of a restored cycle is
measured with the guest's clock.

If the file cannot be removed, the BMC empties it, and an empty file restores
nothing. If it can be neither removed nor emptied, a cycle kept there could
answer a request after a restart although the host's power has changed, so
the BMC then answers a cycle request that would run a new cycle, and every
other host power request, with HTTP 500 and passes nothing on, until the file
can be cleared. The file must not be the BMC's `--state-file`: the adapter
refuses to start when both options name one file. The file is written
through a staging file beside it, created under a name of its own
(`.board-cycle.<process>.<time>.<count>.staging`, whatever the file is called), so writing it never
opens another existing file. A staging file left by a crash is never read.

The shim reads the generation after the board has acknowledged the cycle, in
a separate request to the daemon, so a change to the host's power between the
two is in the value it reads. The read returns the power state with the
generation. If the state is not `on`, the BMC still answers the cycle request
with success, since the cycle completed, but does not remember or keep that
cycle: the next cycle request runs a new one. A change in that interval that
leaves the host on again cannot be told from the cycle's own steps, and its
generation is taken as the cycle's. Closing the interval needs the generation
from the daemon's own answer to the board device's power-on, which the daemon
does not return today.

A reset request accepted while a cycle runs does not disturb it. The BMC runs
that request after the cycle, and the cycle's result then answers no request
that arrives after the cycle has ended. A
successful cycle records the completed reset in bmc-mock’s integrated event
log on profiles that expose it.

The Redfish request waits up to three minutes. The BMC watches for
acknowledgement for up to five minutes from the start of the cycle. If the
device confirms the cold boot after the request times out, the BMC accounts
for the applied boot policy even if the host has since powered off. The retry
window starts when the BMC observes that late result, and another host reset
request ends it too. If the BMC runs such a request while it still watches for
the late result, that result answers no later cycle request. A late result
carries the generation its cycle ended at like any other, and the first
request after it is answered with it only if the daemon still reports that
generation; otherwise that request runs a new cycle. PATCH requests that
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
