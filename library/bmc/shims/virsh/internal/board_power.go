// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package virsh

import (
	"context"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"sync/atomic"
	"time"
	"unsafe"
)

func cycleBoard(ctx context.Context) error {
	// Serialize the off/on transaction across shim invocations.
	lock, err := os.OpenFile("/var/lib/vm-bmc-virsh/board-power.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return fmt.Errorf("board power cycle busy: %w", err)
	}
	bar, err := os.OpenFile("/run/vm-board-power", os.O_RDWR|unix.O_SYNC, 0)
	if err != nil {
		return err
	}
	defer bar.Close()
	page, err := unix.Mmap(int(bar.Fd()), 0, 4096, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return err
	}
	defer unix.Munmap(page)
	reg := (*uint32)(unsafe.Pointer(&page[0]))
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for _, level := range []uint32{1, 2} {
		if atomic.LoadUint32(reg) == 3 {
			return fmt.Errorf("board power operation already in progress")
		}
		atomic.StoreUint32(reg, level)
		for {
			status := atomic.LoadUint32(reg)
			if status == level {
				break
			}
			if status != 3 {
				return fmt.Errorf("board power level %d returned status %d", level, status)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
			}
		}
	}
	return nil
}
