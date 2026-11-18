// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"log"
	"sync/atomic"
	"time"

	"github.com/NVIDIA/vmctl/devices/nvidia_gpu/model"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
)

// helloInterval is how often a GPU that has not heard from the switch asks
// again for its fabric state.
const helloInterval = 2 * time.Second

// fabricLink is one GPU's NVLink to the switch tray (FABRIC.md). All network
// I/O happens in handle, on the frontend's dispatch thread; the hello worker
// only marks a hello due and requests an event.
type fabricLink struct {
	fabric   *model.Fabric
	guid     uint64
	mac      [6]byte
	uplink   device.PacketNetwork
	helloDue atomic.Bool
	ignored  uint64
}

func newFabricLink(fabric *model.Fabric, guid uint64) *fabricLink {
	return &fabricLink{fabric: fabric, guid: guid, mac: model.LinkMAC(guid)}
}

// attach acquires the GPU's uplink. Without a bound network the GPU keeps its
// detached fabric state, as a GPU whose NVLinks are not cabled.
func (l *fabricLink) attach(vmd device.VMD, notifier device.Notifier) (context.CancelFunc, <-chan struct{}, error) {
	provider, ok := vmd.(device.NetworkProvider)
	if !ok {
		return nil, nil, &diagnostic.Error{Code: diagnostic.CodeUnavailable,
			Summary: "device runtime does not support network uplinks"}
	}
	uplink, err := provider.Network(notifier)
	if err != nil {
		return nil, nil, err
	}
	if uplink == nil {
		return nil, nil, nil
	}
	l.uplink = uplink
	cancel, finished := l.start(notifier)
	return cancel, finished, nil
}

// start resumes the hello worker without reacquiring its network capability.
func (l *fabricLink) start(notifier device.Notifier) (context.CancelFunc, <-chan struct{}) {
	if l.uplink == nil {
		return nil, nil
	}
	l.helloDue.Store(true)
	notifier.Notify()
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(helloInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !l.fabric.Received() {
					l.helloDue.Store(true)
					notifier.Notify()
				}
			}
		}
	}()
	return cancel, finished
}

// reset makes the GPU ask the switch for its state again, as a reset GPU
// re-registers with the fabric.
func (l *fabricLink) reset() {
	l.fabric.ForgetReceived()
	l.helloDue.Store(true)
}

// handle drains received frames, applies fabric states addressed to this GPU
// and sends a due hello. A terminal uplink error stops event dispatch.
func (l *fabricLink) handle() error {
	if l.uplink == nil {
		return nil
	}
	select {
	case err := <-l.uplink.Errors():
		return err
	default:
	}
	for {
		frame, ok := l.uplink.TryReceive()
		if !ok {
			break
		}
		info, err := model.ParseState(frame, l.guid)
		if err != nil {
			// Other traffic shares the link: partition peers' frames and the
			// switch's hellos for nobody. Count, and log the first.
			if l.ignored == 0 {
				log.Printf("nvidia_gpu %#016x: ignoring a frame on the NVLink: %v", l.guid, err)
			}
			l.ignored++
			continue
		}
		if l.fabric.Apply(info) {
			log.Printf("nvidia_gpu %#016x: fabric state %d, clique %d", l.guid, info.State, info.CliqueID)
		}
	}
	if l.helloDue.Load() && l.uplink.TryTransmit(model.HelloFrame(l.mac, l.guid)) {
		l.helloDue.Store(false)
	}
	return nil
}
