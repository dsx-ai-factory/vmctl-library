// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/NVIDIA/vmctl/internal/vsock"
	virsh "github.com/NVIDIA/vmctl/library/bmc/shims/virsh/internal"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(arguments []string, stdout, stderr io.Writer) int {
	// Go ends the process on a broken-pipe write to standard output or
	// standard error. Ignoring the signal makes that write return an error
	// instead, so a command that already succeeded is not ended by a warning
	// nobody is reading.
	signal.Ignore(syscall.SIGPIPE)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	output, err := (virsh.Client{Dialer: vsock.Dialer{}, Warnings: stderr}).Run(ctx, arguments)
	if err != nil {
		if errors.Is(err, virsh.ErrBoardCycleHostBooted) {
			fmt.Fprintln(stderr, err)
			return 7
		}
		if _, writeErr := fmt.Fprintf(stderr, "vm-bmc-virsh: %s\n", err); writeErr != nil {
			return 1
		}
		return 1
	}
	if output == "" {
		return 0
	}
	if _, err := io.WriteString(stdout, output); err != nil {
		if _, writeErr := fmt.Fprintln(stderr, "vm-bmc-virsh: standard output cannot be written"); writeErr != nil {
			return 1
		}
		return 1
	}
	return 0
}
