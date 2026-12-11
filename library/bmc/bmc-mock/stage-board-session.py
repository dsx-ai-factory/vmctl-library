# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Install the board operation in the checksum-verified libvirt actor."""
from pathlib import Path
import shutil
import sys

module = Path(sys.argv[1]) / 'crates/bmc-mock/src/libvirt/mod.rs'
source = module.read_text()
for anchor, addition in (
    ('struct LibvirtBackend {', '\n    board_child: Option<tokio::process::Child>,\n    board_boot_pending: bool,'),
    ('boot_pending: None,', '\n            board_child: None,\n            board_boot_pending: false,'),
    ('async fn refresh_power_state(&mut self) {', '\n        if !self.poll_board_completion() { return; }'),
    ('if let Some(boot) = boot {', '\n                self.board_boot_pending = false;'),
    ('enum SessionRequest {', '\n    BoardCycle { wait: std::time::Duration, reply: oneshot::Sender<Result<(), ActionError>> },\n    BoardPolicyReady { reply: oneshot::Sender<bool> },'),
    ('match request {', '\n            SessionRequest::BoardCycle { wait, reply } => { let _ = reply.send(self.board_cycle(wait).await); }\n            SessionRequest::BoardPolicyReady { reply } => { let _ = reply.send(self.board_policy_ready().await); }'),
):
    if source.count(anchor) != 1:
        raise SystemExit(f'unexpected libvirt actor layout at {anchor}')
    source = source.replace(anchor, anchor + addition)
shutil.copyfile(Path(__file__).with_name('board-session.rs'), module.with_name('board-session.rs'))
module.write_text(source + '\ninclude!("board-session.rs");\n')
