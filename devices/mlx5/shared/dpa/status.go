// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "fmt"

// ProcessExit records the public FlexIO exit syscall. Status is the byte exposed
// by DPA_PROCESS; 0x40 denotes flexio_dev_process_finish. It is not a CQ event.
type ProcessExit struct{ Status byte }

func (e *ProcessExit) Error() string {
	return fmt.Sprintf("DPA process exited with status %#x", e.Status)
}

// Status reports the actual recorded process error and whether execution ended.
// A zero status before exit means only that no exit error has been reported;
// callers must not use it as proof of PCC initialization or worker readiness.
func (p *Processes) Status(owner uint16, id Handle) (status byte, exited bool, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err = p.lookup(owner, id); err != nil {
		return 0, false, err
	}
	entry := p.entries[id]
	return entry.status, entry.exited, nil
}
