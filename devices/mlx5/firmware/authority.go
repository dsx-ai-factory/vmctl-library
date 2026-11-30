// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package firmware owns the logical device's durable control authority.
// Storage and request execution run outside the frontend thread.
package firmware

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"sync/atomic"

	"github.com/NVIDIA/vmctl/devices/mlx5/control"
	"github.com/NVIDIA/vmctl/devices/mlx5/management"
	"github.com/NVIDIA/vmctl/devices/mlx5/packet"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
)

type Authority struct {
	resume         bool
	filesystem     device.FileSystem
	router         *packet.Router
	FactoryMAC     [6]byte
	BootParameters *control.BootParameters
	current        atomic.Pointer[control.Configuration]
	cancel         context.CancelFunc
	done           chan struct{}
	stopped        chan struct{}
	result         error
	reported       bool
	notifier       device.Notifier
	requests       chan registerCall
}

// registerCall is one register access from a local PCI function's command
// interface, executed by the worker that owns the store.
type registerCall struct {
	role  control.Role
	reg   uint16
	write bool
	data  []byte
	reply chan registerReply
}

type registerReply struct {
	status byte
	err    error
}

func (a *Authority) SetNotifier(n device.Notifier) { a.notifier = n }

// Start runs only from OnAttach. File I/O belongs to the worker, and the
// primary DPU owns management writes after shared boot initialization.
func (a *Authority) Start(filesystem device.FileSystem, router *packet.Router) error {
	if a.done != nil {
		return storageError("Device authority is already started", nil)
	}
	a.filesystem, a.router = filesystem, router
	subscription, err := router.Subscribe()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel, a.done = cancel, make(chan struct{})
	a.requests = make(chan registerCall)
	a.stopped = make(chan struct{})
	go func() {
		defer close(a.stopped)
		defer subscription.Close()
		err := a.run(ctx, filesystem, router, subscription.Changes())
		a.result = err
		if err != nil {
			a.current.Store(nil)
		}
		close(a.done)
		if err != nil {
			if a.notifier != nil {
				a.notifier.Notify()
			}
		}
	}()
	return nil
}

func (a *Authority) Close() error {
	if a.cancel == nil {
		return nil
	}
	a.cancel()
	<-a.stopped
	a.cancel = nil
	return a.Check()
}

// Check reports a terminal worker failure once on the frontend event path.
func (a *Authority) Check() error {
	if a.done == nil || a.reported {
		return nil
	}
	select {
	case <-a.done:
		a.reported = true
		return a.result
	default:
		return nil
	}
}

// Access executes a management register GET or SET for a PCI function in this
// process, such as an ACCESS_REG command on the primary DPU's own function. It
// waits at most until ctx is done; data is updated in place on success. A
// call that times out may still have been applied, as with an abandoned ICMD
// transaction, so callers never retry it themselves.
func (a *Authority) Access(ctx context.Context, role control.Role, reg uint16, write bool, data []byte) (byte, error) {
	if a.requests == nil {
		return 0, storageError("Device authority is not started", nil)
	}
	call := registerCall{role: role, reg: reg, write: write, data: bytes.Clone(data), reply: make(chan registerReply, 1)}
	select {
	case a.requests <- call:
	case <-a.done:
		return 0, storageError("Device authority has stopped", nil)
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	select {
	case reply := <-call.reply:
		if reply.err == nil && reply.status == 0 {
			copy(data, call.data)
		}
		return reply.status, reply.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func storageError(summary string, cause error) error {
	return &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: summary, Cause: cause}
}

func (a *Authority) run(ctx context.Context, filesystem device.FileSystem, router *packet.Router, changes <-chan struct{}) (returnErr error) {
	if a.BootParameters != nil {
		if _, err := control.LoadBootConfiguration(ctx, filesystem, *a.BootParameters); err != nil {
			return err
		}
	} else if _, err := fs.Stat(filesystem, control.StateFile); errors.Is(err, fs.ErrNotExist) {
		if err := control.InitializeMAC(ctx, filesystem, control.ZeroTrust, a.FactoryMAC); err != nil {
			return err
		}
	} else if err != nil {
		return storageError("Cannot inspect device firmware state", err)
	}
	store, err := control.Open(ctx, filesystem)
	if err != nil {
		return err
	}
	defer func() { returnErr = errors.Join(returnErr, store.Close()) }()
	if a.FactoryMAC != ([6]byte{}) {
		if err := store.ConfigureFactoryMAC(ctx, a.FactoryMAC); err != nil {
			return err
		}
	}
	// Starting the primary DPU's firmware is the device's firmware reset:
	// saved NV configuration takes effect and becomes the current one.
	if !a.resume {
		if err := store.ApplyNVConfig(ctx); err != nil {
			return err
		}
	}
	err = a.serve(ctx, store, router, changes)
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		return nil
	}
	return err
}

func (a *Authority) serve(ctx context.Context, store *control.Store, router *packet.Router, changes <-chan struct{}) error {
	if err := a.publish(ctx, store); err != nil {
		return err
	}
	channels := []device.Peers{router.Control(), router.Management(), router.Configuration()}
	pending := make([]*device.Message, len(channels))
	watchers := make(map[device.PeerID]configFrame)
	var peerBuffer []device.PeerInfo
	for {
		progress := false
		select {
		case call := <-a.requests:
			if err := a.access(ctx, store, call); err != nil {
				return err
			}
			progress = true
		default:
		}
		for i, peers := range channels {
			if pending[i] == nil {
				message, ok := peers.TryReceive()
				if !ok {
					continue
				}
				progress = true
				peerBuffer = device.AppendPeers(peers, peerBuffer[:0])
				role := caller(peerBuffer, message.From)
				if role == 0 {
					continue
				}
				reply, err := a.handle(ctx, store, i, role, message.Data)
				if err != nil {
					return err
				}
				if reply == nil {
					continue
				}
				pending[i] = &device.Message{From: message.From, Data: reply}
				if i == 2 {
					if frame, valid := decodeConfig(reply); valid {
						watchers[message.From] = frame
					}
				}
				if err := a.publish(ctx, store); err != nil {
					return err
				}
			}
			message := pending[i]
			switch peers.TrySend(message.From, message.Data) {
			case device.SendFull: // retain the completed reply; never repeat a write
			case device.SendQueued, device.SendDisconnected:
				pending[i] = nil
				progress = true
			default:
				return storageError("Device authority cannot send a response", nil)
			}
		}
		// Successful discovery subscribes that authenticated attachment to
		// later committed generations. Capacity notifications retry a full
		// queue without replaying the management write or adding a timer.
		peerBuffer = device.AppendPeers(channels[2], peerBuffer[:0])
		for _, peer := range peerBuffer {
			frame, exists := watchers[peer.ID]
			if !exists {
				continue
			}
			if !peer.Connected {
				frame.config.Generation = 0
				watchers[peer.ID] = frame
				continue
			}
			current := a.current.Load()
			if current == nil || frame.config.Generation == current.Generation {
				continue
			}
			frame.config = *current
			switch router.Configuration().TrySend(peer.ID, frame.encode()) {
			case device.SendQueued:
				watchers[peer.ID] = frame
				progress = true
			case device.SendFull, device.SendDisconnected:
			default:
				return storageError("Device authority cannot send a configuration update", nil)
			}
		}
		if progress {
			if err := ctx.Err(); err != nil {
				return err
			}
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case _, ok := <-changes:
			if !ok {
				return storageError("Device authority peer notifications closed", nil)
			}
		case <-router.Changes():
		case call := <-a.requests:
			if err := a.access(ctx, store, call); err != nil {
				return err
			}
		}
	}
}

// access answers one local register call. A storage failure is terminal for
// the worker, as it is for a peer request.
func (a *Authority) access(ctx context.Context, store *control.Store, call registerCall) error {
	status, err := management.Access(ctx, store, call.role, call.reg, call.write, call.data)
	call.reply <- registerReply{status: status, err: err}
	if err != nil {
		return err
	}
	if call.write && status == 0 {
		return a.publish(ctx, store)
	}
	return nil
}

func caller(peers []device.PeerInfo, id device.PeerID) control.Role {
	for _, peer := range peers {
		if peer.ID == id {
			switch peer.Port {
			case "host":
				return control.Host
			case "dpu", "dpu-b":
				// dpu-b is the DPU's second physical port: the same embedded
				// management domain as "dpu", just a different physical PCI
				// function on the same board.
				return control.DPU
			}
		}
	}
	return 0
}
func (a *Authority) publish(ctx context.Context, store *control.Store) error {
	c, err := store.Configuration(ctx)
	if err != nil {
		return err
	}
	previous := a.current.Swap(&c)
	if a.notifier != nil && (previous == nil || previous.Generation != c.Generation) {
		a.notifier.Notify()
	}
	return nil
}
func (a *Authority) handle(ctx context.Context, store *control.Store, channel int, role control.Role, data []byte) ([]byte, error) {
	switch channel {
	case 0:
		request, valid := control.DecodeRequest(data)
		if !valid {
			return nil, nil
		}
		response, err := store.Handle(ctx, role, request)
		if err != nil {
			return nil, err
		}
		encoded := response.Encode()
		return encoded[:], nil
	case 1:
		request, valid := management.Decode(data)
		if !valid || request.Reply() {
			return nil, nil
		}
		response, err := management.Handle(ctx, store, role, request)
		if err != nil {
			return nil, err
		}
		return response[:], nil
	case 2:
		request, valid := decodeConfig(data)
		if !valid || request.reply {
			return nil, nil
		}
		var c control.Configuration
		var err error
		if request.activate {
			if role != control.Host {
				return nil, nil
			}
			c, err = store.Activate(ctx, request.id)
		} else {
			c, err = store.Configuration(ctx)
		}
		if err != nil {
			return nil, err
		}
		request.reply, request.config = true, c
		return request.encode(), nil
	}
	return nil, nil
}
