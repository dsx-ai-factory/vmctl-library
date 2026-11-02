// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

import "encoding/binary"

type resourceLifetime struct {
	owner     uint16
	count     uint32
	tableKind byte
	retired   bool
	incoming  uint32
	outgoing  map[resourceKey]uint32
}

func (m *Model) lifetime(key resourceKey) *resourceLifetime {
	if m.resourceLife == nil {
		m.resourceLife = make(map[resourceKey]*resourceLifetime)
	}
	life := m.resourceLife[key]
	if life == nil {
		life = &resourceLifetime{}
		m.resourceLife[key] = life
	}
	return life
}
func (m *Model) resourceRetired(key resourceKey) bool {
	life := m.resourceLife[key]
	return life != nil && life.retired
}

func (m *Model) replaceResourceEdges(key resourceKey, edges map[resourceKey]uint32) {
	life := m.lifetime(key)
	pending := []resourceKey{key}
	for target, n := range edges {
		old := life.outgoing[target]
		if n > old {
			m.lifetime(target).incoming += n - old
		}
	}
	for target, n := range life.outgoing {
		next := edges[target]
		if n > next {
			m.lifetime(target).incoming -= n - next
			pending = append(pending, target)
			if m.ResourceTrace != nil {
				m.ResourceTrace("mlx5 release-reference source=%#x/%d target=%#x/%d count=%d remaining=%d", key.kind, key.id, target.kind, target.id, n-next, m.lifetime(target).incoming)
			}
		}
	}
	life.outgoing = edges
	for _, candidate := range pending {
		m.collectRetiredResource(candidate)
	}
}
func (m *Model) collectRetiredResource(key resourceKey) {
	life := m.resourceLife[key]
	if life == nil || !life.retired || life.incoming != 0 {
		return
	}
	for n := uint32(0); n < life.count; n++ {
		delete(m.retiredSlots, resourceKey{key.kind, key.id + n})
	}
	if m.ResourceTrace != nil {
		m.ResourceTrace("mlx5 reclaim kind=%#x id=%d uid=%d count=%d", key.kind, key.id, life.owner, life.count)
	}
	delete(m.resourceLife, key)
	if key.kind == 0x904 || key.kind == 0x908 {
		m.releaseNICID(key.kind, key.id)
	}
}

func (m *Model) retireResource(key resourceKey, owner uint16, count uint32, tableKind byte) {
	life := m.lifetime(key)
	life.owner, life.count, life.tableKind, life.retired = owner, count, tableKind, true
	if m.retiredSlots == nil {
		m.retiredSlots = make(map[resourceKey]bool)
	}
	for n := uint32(0); n < count; n++ {
		m.retiredSlots[resourceKey{key.kind, key.id + n}] = true
	}
	if m.ResourceTrace != nil {
		m.ResourceTrace("mlx5 retire kind=%#x id=%d uid=%d incoming=%d", key.kind, key.id, owner, life.incoming)
	}
	m.replaceResourceEdges(key, nil)
}

func (m *Model) recordResourceMutation(op, mod uint16, in, out []byte) {
	var key resourceKey
	switch {
	case op >= 0xa00 && op <= 0xa03 && isSteeringObject(mod):
		if op == 0xa02 {
			return
		}
		key = resourceKey{mod, binary.BigEndian.Uint32(in[8:12])}
		if op == 0xa00 {
			key.id = binary.BigEndian.Uint32(out[8:12])
		}
	case op == 0x930 || op == 0x931 || op == 0x93c || op == 0x936 || op == 0x938:
		key = resourceKey{0x930, binary.BigEndian.Uint32(in[20:24])}
		if op == 0x930 {
			key.id = binary.BigEndian.Uint32(out[8:12])
		}
	case op == 0x400 || op == 0x401:
		key = resourceKey{0x400, binary.BigEndian.Uint32(in[8:12]) & 0xffffff}
		if op == 0x400 {
			key.id = binary.BigEndian.Uint32(out[8:12])
		}
	case op == 0x301 || op == 0x302:
		key = resourceKey{0x301, uint32(in[11])}
		if op == 0x301 {
			key.id = uint32(out[11])
		}
	case op >= 0x900 && op <= 0x90b || op >= 0x916 && op <= 0x919 || op == 0x912 || op == 0x914:
		kind := op &^ 3
		if op == 0x912 || op == 0x914 {
			kind = 0x912
		}
		if op >= 0x916 {
			kind = 0x916
		}
		action := op - kind
		if action == 3 {
			return
		}
		key = resourceKey{kind, binary.BigEndian.Uint32(in[8:12]) & 0xffffff}
		if action == 0 {
			key.id = binary.BigEndian.Uint32(out[8:12])
		}
	default:
		return
	}

	if m.resourceRetired(key) {
		return
	}
	edges := make(map[resourceKey]uint32)
	add := func(kind uint16, id uint32) {
		if id == 0 {
			return
		}

		edges[resourceKey{kind, id}]++
	}
	if key.kind == 0x400 {
		if cq := m.cqs[key.id]; cq != nil {
			m.lifetime(key).owner = cq.owner
			add(0x802, get32(cq.context[:], "cqc", "uar_page"))
		}
	} else {
		if key.kind == 0x301 {
			if eq := m.eqs[byte(key.id&0xff)]; eq != nil {
				add(0x802, eq.uar)
			}
		} else {
			if obj := m.objects[key]; obj != nil {
				life := m.lifetime(key)
				life.owner, life.count = obj.owner, 1
				if key.kind == 0x904 || key.kind == 0x908 {
					add(0x802, get32(obj.context[48:], "wq", "uar_page"))
				}

				if key.kind == 0x900 {
					if get(obj.context, "tirc", "disp_type") == 0 {
						add(0x908, get32(obj.context, "tirc", "inline_rqn"))
					} else {
						add(0x916, get32(obj.context, "tirc", "indirect_table"))
					}
				}
				if key.kind == 0x916 {
					for offset := 240; offset < len(obj.context); offset += 4 {
						add(0x908, binary.BigEndian.Uint32(obj.context[offset:])&0xffffff)
					}
				}
			} else {
				if key.kind == 0x930 {
					if table := m.tables[key.id]; table != nil {
						life := m.lifetime(key)
						life.owner, life.count, life.tableKind = table.owner, 1, table.kind
						for _, rtc := range table.rtcs {
							add(hwsRTC, rtc)
						}
						if get(table.context, "flow_table_context", "table_miss_action") == 1 {
							add(0x930, get32(table.context, "flow_table_context", "table_miss_id"))
						}
						for _, e := range table.entries {
							if e.kind == 1 {
								add(0x930, e.destination)
							}
							for _, id := range e.branches {
								add(0x930, id)
							}
						}
					}
				}
			}
		}
	}

	m.replaceResourceEdges(key, edges)
	if op == 0xa03 || op == 0x931 || op == 0x401 || op == 0x302 || (op >= 0x900 && op <= 0x90b && op&3 == 2) || op == 0x918 || op == 0x914 {
		if life := m.resourceLife[key]; life != nil && life.incoming == 0 {
			delete(m.resourceLife, key)
		}
	}
}
