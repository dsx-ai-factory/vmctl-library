// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package virsh

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	boardCycle        uint32 = 5
	boardPrepareReset uint32 = 6
)

// ErrBoardCycleHostBooted reports a completed host boot with a failed auxiliary rail.
var ErrBoardCycleHostBooted = errors.New("board cycle failed after host cold boot")

// boardCommandRunner submits one board command. A variable for tests.
var boardCommandRunner = runBoardCommand

func runBoardCommand(ctx context.Context, command uint32) (resultErr error) {
	// Serialize the off/on transaction across shim invocations.
	lock, err := os.OpenFile("/var/lib/vm-bmc-virsh/board-power.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return fmt.Errorf("open board power lock: %w", err)
	}
	defer func() { resultErr = errors.Join(resultErr, lock.Close()) }()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			return fmt.Errorf("board power cycle busy: %w", err)
		}
		return fmt.Errorf("take board power lock %s: %w", lock.Name(), err)
	}
	defer func() {
		if err := unix.Flock(int(lock.Fd()), unix.LOCK_UN); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("release board power lock %s: %w", lock.Name(), err))
		}
	}()
	bar, err := os.OpenFile("/run/vm-board-power", os.O_RDWR|unix.O_SYNC, 0)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, bar.Close()) }()
	page, err := unix.Mmap(int(bar.Fd()), 0, 4096, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, unix.Munmap(page)) }()
	reg := (*uint32)(unsafe.Pointer(&page[0]))
	// The libvirt actor keeps this exact child as its completion handle after
	// its request deadline. Interactive invocations retain the bounded wait.
	if command != boardCycle || os.Getenv("VM_BMC_TRACK_BOARD_CYCLE") != "1" {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	if *reg == 3 {
		return fmt.Errorf("previous board operation is still in progress")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// One naturally aligned MMIO store. The device owns both halves of a
	// cycle, even if this process exits before acknowledgement.
	*reg = command
	want := command
	if command == boardCycle {
		want = 2
	}
	for {
		status := *reg
		if status == want {
			return nil
		}
		if command == boardCycle && status == 7 {
			return ErrBoardCycleHostBooted
		}
		if status != 3 {
			return fmt.Errorf("board command %d returned status %d", command, status)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
