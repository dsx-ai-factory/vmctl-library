# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Install the board operation in the checksum-verified libvirt actor."""
from pathlib import Path
import shutil
import sys

module = Path(sys.argv[1]) / 'crates/bmc-mock/src/libvirt/mod.rs'
source = module.read_text()
for anchor, addition in (
    ('struct LibvirtBackend {', '\n    board_child: Option<BoardCycleChild>,\n    late_board_completion: Option<BoardCycleCompletion>,'),
    ('boot_pending: None,', '\n            board_child: None,\n            late_board_completion: None,'),
    ('async fn refresh_power_state(&mut self) {', '\n        self.poll_board_completion().await;'),
    ('enum SessionRequest {', '\n    BoardCycle { wait: std::time::Duration, report_power_generation: bool, reply: oneshot::Sender<Result<BoardCycleOutcome, ActionError>> },\n    BoardPolicyReady { reply: oneshot::Sender<bool> },'),
    ('match request {', '\n            SessionRequest::BoardCycle { wait, report_power_generation, reply } => { let _ = reply.send(self.board_cycle(wait, report_power_generation).await); }\n            SessionRequest::BoardPolicyReady { reply } => { let _ = reply.send(self.board_policy_ready().await); }'),
):
    if source.count(anchor) != 1:
        raise SystemExit(f'unexpected libvirt actor layout at {anchor}')
    source = source.replace(anchor, anchor + addition)
# Intermediate power transitions remain visible during a board cycle. Only
# the shim's acknowledgement can confirm the cold boot while it is running.
condition = 'if observed == PowerState::On {'
if source.count(condition) != 1:
    raise SystemExit(f'unexpected libvirt actor layout at {condition}')
source = source.replace(condition, 'if observed == PowerState::On && self.board_child.is_none() {')
# Any other host power command ends the retries of a board cycle whose request
# timed out, so the backend forgets that cycle before it runs the command.
command = 'let result = self.send_power_command(reset_type, boot_order).await;'
if source.count(command) != 1:
    raise SystemExit(f'unexpected libvirt actor layout at {command}')
source = source.replace(command, 'self.forget_board_completion().await;\n        ' + command)
shutil.copyfile(Path(__file__).with_name('board-session.rs'), module.with_name('board-session.rs'))
module.write_text(source + '\ninclude!("board-session.rs");\n')
