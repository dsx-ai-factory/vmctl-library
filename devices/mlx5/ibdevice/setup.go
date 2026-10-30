// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ibdevice

import (
	"context"
	"crypto/rand"
	"log"
	"time"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
	"github.com/nvidia-dev/vmctl/devices/mlx5/model"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
	"github.com/nvidia-dev/vmctl/pkg/device"
	"github.com/nvidia-dev/vmctl/pkg/device/native"
)

type initialization struct {
	identity management.Config
	nonce    [16]byte
	err      error
}

// Setup declares the same fixed IB PF on each cable endpoint. Persistent
// identity and peer sessions are initialized only for actual attachments;
// descriptor generation opens no filesystem and starts no worker.
func Setup(s *native.Setup) error {
	if s.Port() != "a" && s.Port() != "b" {
		return failure(diagnostic.CodeInvalidInput, "InfiniBand device requires attachment port a or b", s.Port(), nil)
	}
	if err := s.UseFilesystem(); err != nil {
		return err
	}
	if err := s.EnableDMA(); err != nil {
		return err
	}
	memory, err := s.Host().Memory()
	if err != nil {
		return err
	}
	m, err := model.NewInfiniBand(memory, configFor(s.Port(), [4]uint64{1, 2, 3, 4}))
	if err != nil {
		return err
	}
	var cancel context.CancelFunc
	var done chan struct{}
	if err := s.OnClose(func() error {
		if cancel != nil {
			cancel()
		}
		if done != nil {
			<-done
		}
		m.Close()
		return nil
	}); err != nil {
		m.Close()
		return err
	}
	c := newCable(s.Peers(), s.Port())
	m.SetInfiniBandLink(c)
	m.CaptureAttachment = s.Port()
	faults, err := faultParameters(s.Port(), s.Parameter)
	if err != nil {
		return err
	}
	if err := m.ConfigureInfiniBandFaults(faults); err != nil {
		return failure(diagnostic.CodeInvalidInput, "Cannot configure InfiniBand fault injection", s.Port(), err)
	}
	level, _ := s.Parameter("log_level")
	if err := configureTrace(m, s.Port(), level); err != nil {
		return err
	}
	ready := false
	m.SetFirmwareReady(func() bool { return ready })
	if err := s.PCI(device.PCIIdentity{VendorID: 0x15b3, DeviceID: 0x1017, ClassID: 0x0207, Revision: 1}); err != nil {
		return err
	}
	if err := s.BAR(model.BARSize, m.Read, func(offset, value uint64, size uint32) {
		if err := m.Write(offset, value, size); err != nil {
			// Guest DMA/command failures already have a guest-visible outcome.
			// Register callbacks cannot return errors; driver recovery owns them.
			log.Printf("warning: %v", err)
		}
	}); err != nil {
		return err
	}
	results := make(chan initialization, 1)
	notifier, err := s.OnEvent(func() error {
		if !ready {
			select {
			case result := <-results:
				if result.err != nil {
					return result.err
				}
				if err := m.ConfigureInfiniBandIdentity(result.identity); err != nil {
					return err
				}
				if err := c.start(result.nonce); err != nil {
					return err
				}
				ready = true
			default:
				return nil
			}
		}
		return m.HandleEvents()
	})
	if err != nil {
		return err
	}
	m.SetNotifier(notifier)
	if err := s.MSIXWords(model.MSIXVectors, m.MSIXPendingWord); err != nil {
		return err
	}
	if err := s.OnReady(func() bool { return ready }); err != nil {
		return err
	}
	if err := s.OnReset(m.Reset); err != nil {
		return err
	}
	if err := s.OnAttach(func() error {
		ctx, stop := context.WithCancel(context.Background())
		cancel, done = stop, make(chan struct{})
		go func() {
			defer close(done)
			result, initErr := initialize(ctx, s.VMD(), s.Port())
			result.err = initErr
			if ctx.Err() != nil {
				return
			}
			results <- result
			notifier.Notify()
			if result.err != nil {
				return
			}
			// Idle verbs queues and retransmissions need periodic frontend work.
			// This worker never polls peers or enters model/DMA callbacks.
			ticker := time.NewTicker(time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					notifier.Notify()
				}
			}
		}()
		return nil
	}); err != nil {
		return err
	}
	return s.Attach()
}

func initialize(ctx context.Context, vmd device.VMD, port string) (initialization, error) {
	var result initialization
	filesystem, err := vmd.FS()
	if err != nil {
		return result, failure(diagnostic.CodeUnavailable, "Cannot acquire InfiniBand device storage", port, err)
	}
	result.identity, err = loadIdentity(ctx, filesystem, port)
	if err != nil {
		return result, err
	}
	if _, err := rand.Read(result.nonce[:]); err != nil {
		return result, failure(diagnostic.CodeUnavailable, "Cannot create InfiniBand cable session", port, err)
	}
	return result, nil
}
