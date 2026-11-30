// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

type dpaOutboxResource struct {
	pccEnabled bool
	pcc        *pccRateBinding
	owner      uint16
	process    dpa.Handle
	uar        uint32
}

func (m *Model) dpaOutboxCommand(in, out []byte) error {
	fail := func(status byte) error { m.resourceFailure(out, status); return nil }
	request, status := dpa.DecodeRequest(in, len(out))
	if status != 0 {
		return fail(status)
	}
	if !m.initialized {
		return fail(4)
	}
	owner := request.UID
	if owner == 0 || !m.userContexts[owner] {
		return fail(3)
	}
	if m.dpaProcesses == nil {
		return fail(5)
	}
	isUAR := request.Kind == dpa.UARObject
	objects := m.dpaOutboxes
	if isUAR {
		objects = m.dpaUARs
	}
	if request.Opcode != dpa.CreateObject {
		resource, ok := objects[request.ID]
		if !ok || resource.owner != owner {
			return fail(5)
		}
		if request.Opcode != dpa.DestroyObject {
			return fail(2)
		}
		if isUAR {
			for _, qp := range m.rdmaQPs {
				if qp.dpaDUMEM != 0 && qp.dpaUAR == request.ID {
					return fail(6)
				}
			}
			for _, cq := range m.cqs {
				if cq.dumem != 0 && cq.dpaUAR == request.ID {
					return fail(6)
				}
			}
		}
		if !isUAR {
			for _, config := range m.pccConfigs {
				if config.binding != nil && config.outbox == request.ID {
					return fail(6)
				}
			}
			for _, cq := range m.cqs {
				if cq.armOutbox != nil && cq.armOutbox.configuration == request.ID {
					return fail(6)
				}
			}
			for _, qp := range m.rdmaQPs {
				if qp.localOutbox != nil && qp.localOutbox.configuration == request.ID {
					return fail(6)
				}
			}
		}
		var err error
		if isUAR {
			err = m.dpaProcesses.UnbindUAR(owner, resource.process, request.ID)
		} else {
			err = m.dpaProcesses.UnbindOutboxConfiguration(owner, resource.process, uint16(request.ID))
		}
		if errors.Is(err, dpa.ErrBusy) {
			return fail(6)
		}
		if err != nil {
			return fail(5)
		}
		resource.pcc.close()
		delete(objects, request.ID)
		clear(out[:16])
		return nil
	}
	var processID, uar uint32
	pccEnabled := false
	if isUAR {
		_, processID, status = dpa.DecodeUARCreate(in, len(out))
	} else {
		decoded, s := dpa.DecodeOutboxCreate(in, len(out))
		status = s
		processID, uar = decoded.Process, decoded.UAR
		pccEnabled = decoded.PCC
	}
	if status != 0 {
		return fail(status)
	}
	handle, ok := m.dpaProcessIDs[processID]
	if !ok {
		return fail(5)
	}
	if _, exited, err := m.dpaProcesses.Status(owner, handle); err != nil || exited {
		return fail(5)
	}
	var id uint32
	var err error
	if isUAR {
		if m.nextDPAUARID >= 0xffffff {
			return fail(0xf)
		}
		// DPA UARs are object-backed, not host BAR pages. Keep their
		// opaque IDs outside every possible host UAR page geometry so
		// queue contexts cannot alias the two memory domains.
		id = max(m.nextDPAUARID+1, uint32(BARSize>>12))
		err = m.dpaProcesses.BindUAR(owner, handle, id)
	} else {
		parent, ok := m.dpaUARs[uar]
		if !ok || parent.owner != owner || parent.process != handle {
			return fail(5)
		}
		if m.nextDPAOutboxID >= 0xffff {
			return fail(0xf)
		}
		id = m.nextDPAOutboxID + 1
		err = m.dpaProcesses.BindOutboxConfiguration(owner, handle, uint16(id), uar)
		if err == nil {
			err = m.dpaProcesses.AttachConfiguredOutbox(owner, handle, uint16(id), 0, &dpaSendOutbox{model: m, owner: owner, process: handle, configuration: id, uar: uar})
			if err != nil {
				_ = m.dpaProcesses.UnbindOutboxConfiguration(owner, handle, uint16(id))
			}
		}
	}
	if err != nil {
		return fail(0xf)
	}
	if isUAR {
		if m.dpaUARs == nil {
			m.dpaUARs = make(map[uint32]dpaOutboxResource)
		}
		objects = m.dpaUARs
		m.nextDPAUARID = id
	} else {
		if m.dpaOutboxes == nil {
			m.dpaOutboxes = make(map[uint32]dpaOutboxResource)
		}
		objects = m.dpaOutboxes
		m.nextDPAOutboxID = id
	}
	objects[id] = dpaOutboxResource{owner: owner, process: handle, uar: uar, pccEnabled: pccEnabled}
	clear(out[:16])
	binary.BigEndian.PutUint32(out[8:], id)
	return nil
}
