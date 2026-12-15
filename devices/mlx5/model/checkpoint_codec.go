// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Code generated from the reviewed checkpoint field selection; DO NOT EDIT.
package model

import (
	"encoding/json"
	"fmt"
	"time"
)

type checkpointNode struct {
	Kind string
	Data json.RawMessage
}
type checkpointGraph struct {
	Root  int
	Nodes []checkpointNode
}
type checkpointEncoder struct {
	nodes []checkpointNode
	ids   map[any]int
}
type checkpointDecoder struct {
	nodes  []checkpointNode
	values map[int]any
}

type checkpointModel struct {
	GivenPages        []uint64                   `json:"givenPages"`
	Counters          checkpointethernetCounters `json:"counters"`
	VportCounterBase  checkpointethernetCounters `json:"vportCounterBase"`
	Function          uint16                     `json:"function"`
	SfSupported       bool                       `json:"sfSupported"`
	VfLimit           uint16                     `json:"vfLimit"`
	VfCount           uint16                     `json:"vfCount"`
	VfEnabled         [MaxVFs]bool               `json:"vfEnabled"`
	Embedded          bool                       `json:"embedded"`
	RemoteHostPort    bool                       `json:"remoteHostPort"`
	PendingHostPolicy bool                       `json:"pendingHostPolicy"`
	PendingPortChange bool                       `json:"pendingPortChange"`
	PortWasUp         bool                       `json:"portWasUp"`
	Port              checkpointportState        `json:"port"`
	SwitchID          uint64                     `json:"switchID"`
	HwsLeaves         []struct {
		Key   checkpointresourceKey
		Value int
	} `json:"hwsLeaves"`
	ResourceLife []struct {
		Key   checkpointresourceKey
		Value int
	} `json:"resourceLife"`
	RetiredSlots []struct {
		Key   checkpointresourceKey
		Value bool
	} `json:"retiredSlots"`
	FlowCounters []struct {
		Key   uint32
		Value int
	} `json:"flowCounters"`
	Meters []struct {
		Key   uint32
		Value int
	} `json:"meters"`
	Tables []struct {
		Key   uint32
		Value int
	} `json:"tables"`
	ModifyHeaders []struct {
		Key   uint32
		Value int
	} `json:"modifyHeaders"`
	IngressRoots []struct {
		Key   uint16
		Value uint32
	} `json:"ingressRoots"`
	ManagerC0Pass bool   `json:"managerC0Pass"`
	RootTable     uint32 `json:"rootTable"`
	TxRoot        uint32 `json:"txRoot"`
	FdbRoot       uint32 `json:"fdbRoot"`
	SwitchFlows   []struct {
		Key   checkpointflowKey
		Value int
	} `json:"switchFlows"`
	SwitchFlowOrder []checkpointflowKey    `json:"switchFlowOrder"`
	SwitchNextFlow  int                    `json:"switchNextFlow"`
	SwitchDepth     int                    `json:"switchDepth"`
	Ready           []checkpointpacketWork `json:"ready"`
	Queued          []struct {
		Key   checkpointpacketWork
		Value bool
	} `json:"queued"`
	Blocked []struct {
		Key   checkpointpacketWork
		Value waitReason
	} `json:"blocked"`
	Mkeys []struct {
		Key   uint32
		Value []byte
	} `json:"mkeys"`
	MkeyPages []struct {
		Key   uint32
		Value []uint64
	} `json:"mkeyPages"`
	RegisteredKeys []struct {
		Key   uint32
		Value int
	} `json:"registeredKeys"`
	Cqs []struct {
		Key   uint32
		Value int
	} `json:"cqs"`
	Objects []struct {
		Key   checkpointresourceKey
		Value int
	} `json:"objects"`
	NextNICIDs []struct {
		Key   uint16
		Value uint32
	} `json:"nextNICIDs"`
	Started         time.Time `json:"started"`
	Queue           uint64    `json:"queue"`
	Enabled         bool      `json:"enabled"`
	Issi            uint16    `json:"issi"`
	Initialized     bool      `json:"initialized"`
	HostEndian      byte      `json:"hostEndian"`
	Caps            [256]byte `json:"caps"`
	NodeDescription [64]byte  `json:"nodeDescription"`
	Resources       []struct {
		Key   checkpointresourceKey
		Value bool
	} `json:"resources"`
	ResourceOwners []struct {
		Key   checkpointresourceKey
		Value uint16
	} `json:"resourceOwners"`
	QCounters []struct {
		Key   uint32
		Value bool
	} `json:"qCounters"`
	QCounterOutOfBuffer []struct {
		Key   uint32
		Value uint64
	} `json:"qCounterOutOfBuffer"`
	Eqs []struct {
		Key   byte
		Value int
	} `json:"eqs"`
	Pending      uint64    `json:"pending"`
	PendingHigh  [3]uint64 `json:"pendingHigh"`
	PendingSFs   uint64    `json:"pendingSFs"`
	UserContexts []struct {
		Key   uint16
		Value bool
	} `json:"userContexts"`
	UserMemory []struct {
		Key   uint32
		Value int
	} `json:"userMemory"`
	Sfs           [MaxSFs]checkpointsubfunction `json:"sfs"`
	HostFunctions int                           `json:"hostFunctions"`
}

func encodeModel(g *checkpointEncoder, v Model) (checkpointModel, error) {
	var r checkpointModel
	var err error
	r.GivenPages, err = func(v1 []uint64) ([]uint64, error) {
		if v1 == nil {
			return nil, nil
		}
		r1 := make([]uint64, len(v1))
		for i := range v1 {
			item, err := func() (uint64, error) { return v1[i], nil }()
			if err != nil {
				return r1, err
			}
			r1[i] = item
		}
		return r1, nil
	}(v.givenPages)
	if err != nil {
		return r, err
	}
	r.Counters, err = encodeethernetCounters(g, v.counters)
	if err != nil {
		return r, err
	}
	r.VportCounterBase, err = encodeethernetCounters(g, v.vportCounterBase)
	if err != nil {
		return r, err
	}
	r.Function, err = func() (uint16, error) { return v.function, nil }()
	if err != nil {
		return r, err
	}
	r.SfSupported, err = func() (bool, error) { return v.sfSupported, nil }()
	if err != nil {
		return r, err
	}
	r.VfLimit, err = func() (uint16, error) { return v.vfLimit, nil }()
	if err != nil {
		return r, err
	}
	r.VfCount, err = func() (uint16, error) { return v.vfCount, nil }()
	if err != nil {
		return r, err
	}
	r.VfEnabled, err = func(v2 [MaxVFs]bool) ([MaxVFs]bool, error) {
		var r2 [MaxVFs]bool
		for i := range v2 {
			item, err := func() (bool, error) { return v2[i], nil }()
			if err != nil {
				return r2, err
			}
			r2[i] = item
		}
		return r2, nil
	}(v.vfEnabled)
	if err != nil {
		return r, err
	}
	r.Embedded, err = func() (bool, error) { return v.embedded, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteHostPort, err = func() (bool, error) { return v.remoteHostPort, nil }()
	if err != nil {
		return r, err
	}
	r.PendingHostPolicy, err = func() (bool, error) { return v.pendingHostPolicy, nil }()
	if err != nil {
		return r, err
	}
	r.PendingPortChange, err = func() (bool, error) { return v.pendingPortChange, nil }()
	if err != nil {
		return r, err
	}
	r.PortWasUp, err = func() (bool, error) { return v.portWasUp, nil }()
	if err != nil {
		return r, err
	}
	r.Port, err = encodeportState(g, v.port)
	if err != nil {
		return r, err
	}
	r.SwitchID, err = func() (uint64, error) { return v.switchID, nil }()
	if err != nil {
		return r, err
	}
	r.HwsLeaves, err = func(v3 map[resourceKey]*hwsLeaf) ([]struct {
		Key   checkpointresourceKey
		Value int
	}, error) {
		if v3 == nil {
			return nil, nil
		}
		r3 := make([]struct {
			Key   checkpointresourceKey
			Value int
		}, 0, len(v3))
		for key, value := range v3 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := savehwsLeaf(g, value)
			if err != nil {
				return nil, err
			}
			r3 = append(r3, struct {
				Key   checkpointresourceKey
				Value int
			}{k, val})
		}
		return r3, nil
	}(v.hwsLeaves)
	if err != nil {
		return r, err
	}
	r.ResourceLife, err = func(v4 map[resourceKey]*resourceLifetime) ([]struct {
		Key   checkpointresourceKey
		Value int
	}, error) {
		if v4 == nil {
			return nil, nil
		}
		r4 := make([]struct {
			Key   checkpointresourceKey
			Value int
		}, 0, len(v4))
		for key, value := range v4 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := saveresourceLifetime(g, value)
			if err != nil {
				return nil, err
			}
			r4 = append(r4, struct {
				Key   checkpointresourceKey
				Value int
			}{k, val})
		}
		return r4, nil
	}(v.resourceLife)
	if err != nil {
		return r, err
	}
	r.RetiredSlots, err = func(v5 map[resourceKey]bool) ([]struct {
		Key   checkpointresourceKey
		Value bool
	}, error) {
		if v5 == nil {
			return nil, nil
		}
		r5 := make([]struct {
			Key   checkpointresourceKey
			Value bool
		}, 0, len(v5))
		for key, value := range v5 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r5 = append(r5, struct {
				Key   checkpointresourceKey
				Value bool
			}{k, val})
		}
		return r5, nil
	}(v.retiredSlots)
	if err != nil {
		return r, err
	}
	r.FlowCounters, err = func(v6 map[uint32]*flowCounter) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v6 == nil {
			return nil, nil
		}
		r6 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v6))
		for key, value := range v6 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveflowCounter(g, value)
			if err != nil {
				return nil, err
			}
			r6 = append(r6, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r6, nil
	}(v.flowCounters)
	if err != nil {
		return r, err
	}
	r.Meters, err = func(v7 map[uint32]*meterObject) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v7 == nil {
			return nil, nil
		}
		r7 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v7))
		for key, value := range v7 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savemeterObject(g, value)
			if err != nil {
				return nil, err
			}
			r7 = append(r7, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r7, nil
	}(v.meters)
	if err != nil {
		return r, err
	}
	r.Tables, err = func(v8 map[uint32]*flowTable) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v8 == nil {
			return nil, nil
		}
		r8 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v8))
		for key, value := range v8 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveflowTable(g, value)
			if err != nil {
				return nil, err
			}
			r8 = append(r8, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r8, nil
	}(v.tables)
	if err != nil {
		return r, err
	}
	r.ModifyHeaders, err = func(v9 map[uint32]*modifyHeader) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v9 == nil {
			return nil, nil
		}
		r9 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v9))
		for key, value := range v9 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savemodifyHeader(g, value)
			if err != nil {
				return nil, err
			}
			r9 = append(r9, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r9, nil
	}(v.modifyHeaders)
	if err != nil {
		return r, err
	}
	r.IngressRoots, err = func(v10 map[uint16]uint32) ([]struct {
		Key   uint16
		Value uint32
	}, error) {
		if v10 == nil {
			return nil, nil
		}
		r10 := make([]struct {
			Key   uint16
			Value uint32
		}, 0, len(v10))
		for key, value := range v10 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (uint32, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r10 = append(r10, struct {
				Key   uint16
				Value uint32
			}{k, val})
		}
		return r10, nil
	}(v.ingressRoots)
	if err != nil {
		return r, err
	}
	r.ManagerC0Pass, err = func() (bool, error) { return v.managerC0Pass, nil }()
	if err != nil {
		return r, err
	}
	r.RootTable, err = func() (uint32, error) { return v.rootTable, nil }()
	if err != nil {
		return r, err
	}
	r.TxRoot, err = func() (uint32, error) { return v.txRoot, nil }()
	if err != nil {
		return r, err
	}
	r.FdbRoot, err = func() (uint32, error) { return v.fdbRoot, nil }()
	if err != nil {
		return r, err
	}
	r.SwitchFlows, err = func(v11 map[flowKey]*switchFlowQueue) ([]struct {
		Key   checkpointflowKey
		Value int
	}, error) {
		if v11 == nil {
			return nil, nil
		}
		r11 := make([]struct {
			Key   checkpointflowKey
			Value int
		}, 0, len(v11))
		for key, value := range v11 {
			k, err := encodeflowKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := saveswitchFlowQueue(g, value)
			if err != nil {
				return nil, err
			}
			r11 = append(r11, struct {
				Key   checkpointflowKey
				Value int
			}{k, val})
		}
		return r11, nil
	}(v.switchFlows)
	if err != nil {
		return r, err
	}
	r.SwitchFlowOrder, err = func(v12 []flowKey) ([]checkpointflowKey, error) {
		if v12 == nil {
			return nil, nil
		}
		r12 := make([]checkpointflowKey, len(v12))
		for i := range v12 {
			item, err := encodeflowKey(g, v12[i])
			if err != nil {
				return r12, err
			}
			r12[i] = item
		}
		return r12, nil
	}(v.switchFlowOrder)
	if err != nil {
		return r, err
	}
	r.SwitchNextFlow, err = func() (int, error) { return v.switchNextFlow, nil }()
	if err != nil {
		return r, err
	}
	r.SwitchDepth, err = func() (int, error) { return v.switchDepth, nil }()
	if err != nil {
		return r, err
	}
	r.Ready, err = func(v13 []packetWork) ([]checkpointpacketWork, error) {
		if v13 == nil {
			return nil, nil
		}
		r13 := make([]checkpointpacketWork, len(v13))
		for i := range v13 {
			item, err := encodepacketWork(g, v13[i])
			if err != nil {
				return r13, err
			}
			r13[i] = item
		}
		return r13, nil
	}(v.ready)
	if err != nil {
		return r, err
	}
	r.Queued, err = func(v14 map[packetWork]bool) ([]struct {
		Key   checkpointpacketWork
		Value bool
	}, error) {
		if v14 == nil {
			return nil, nil
		}
		r14 := make([]struct {
			Key   checkpointpacketWork
			Value bool
		}, 0, len(v14))
		for key, value := range v14 {
			k, err := encodepacketWork(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r14 = append(r14, struct {
				Key   checkpointpacketWork
				Value bool
			}{k, val})
		}
		return r14, nil
	}(v.queued)
	if err != nil {
		return r, err
	}
	r.Blocked, err = func(v15 map[packetWork]waitReason) ([]struct {
		Key   checkpointpacketWork
		Value waitReason
	}, error) {
		if v15 == nil {
			return nil, nil
		}
		r15 := make([]struct {
			Key   checkpointpacketWork
			Value waitReason
		}, 0, len(v15))
		for key, value := range v15 {
			k, err := encodepacketWork(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (waitReason, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r15 = append(r15, struct {
				Key   checkpointpacketWork
				Value waitReason
			}{k, val})
		}
		return r15, nil
	}(v.blocked)
	if err != nil {
		return r, err
	}
	r.Mkeys, err = func(v16 map[uint32][]byte) ([]struct {
		Key   uint32
		Value []byte
	}, error) {
		if v16 == nil {
			return nil, nil
		}
		r16 := make([]struct {
			Key   uint32
			Value []byte
		}, 0, len(v16))
		for key, value := range v16 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func(v17 []byte) ([]byte, error) {
				if v17 == nil {
					return nil, nil
				}
				r17 := make([]byte, len(v17))
				for i := range v17 {
					item, err := func() (byte, error) { return v17[i], nil }()
					if err != nil {
						return r17, err
					}
					r17[i] = item
				}
				return r17, nil
			}(value)
			if err != nil {
				return nil, err
			}
			r16 = append(r16, struct {
				Key   uint32
				Value []byte
			}{k, val})
		}
		return r16, nil
	}(v.mkeys)
	if err != nil {
		return r, err
	}
	r.MkeyPages, err = func(v18 map[uint32][]uint64) ([]struct {
		Key   uint32
		Value []uint64
	}, error) {
		if v18 == nil {
			return nil, nil
		}
		r18 := make([]struct {
			Key   uint32
			Value []uint64
		}, 0, len(v18))
		for key, value := range v18 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func(v19 []uint64) ([]uint64, error) {
				if v19 == nil {
					return nil, nil
				}
				r19 := make([]uint64, len(v19))
				for i := range v19 {
					item, err := func() (uint64, error) { return v19[i], nil }()
					if err != nil {
						return r19, err
					}
					r19[i] = item
				}
				return r19, nil
			}(value)
			if err != nil {
				return nil, err
			}
			r18 = append(r18, struct {
				Key   uint32
				Value []uint64
			}{k, val})
		}
		return r18, nil
	}(v.mkeyPages)
	if err != nil {
		return r, err
	}
	r.RegisteredKeys, err = func(v20 map[uint32]*registeredKey) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v20 == nil {
			return nil, nil
		}
		r20 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v20))
		for key, value := range v20 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveregisteredKey(g, value)
			if err != nil {
				return nil, err
			}
			r20 = append(r20, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r20, nil
	}(v.registeredKeys)
	if err != nil {
		return r, err
	}
	r.Cqs, err = func(v21 map[uint32]*completionQueue) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v21 == nil {
			return nil, nil
		}
		r21 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v21))
		for key, value := range v21 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savecompletionQueue(g, value)
			if err != nil {
				return nil, err
			}
			r21 = append(r21, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r21, nil
	}(v.cqs)
	if err != nil {
		return r, err
	}
	r.Objects, err = func(v22 map[resourceKey]*nicObject) ([]struct {
		Key   checkpointresourceKey
		Value int
	}, error) {
		if v22 == nil {
			return nil, nil
		}
		r22 := make([]struct {
			Key   checkpointresourceKey
			Value int
		}, 0, len(v22))
		for key, value := range v22 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := savenicObject(g, value)
			if err != nil {
				return nil, err
			}
			r22 = append(r22, struct {
				Key   checkpointresourceKey
				Value int
			}{k, val})
		}
		return r22, nil
	}(v.objects)
	if err != nil {
		return r, err
	}
	r.NextNICIDs, err = func(v23 map[uint16]uint32) ([]struct {
		Key   uint16
		Value uint32
	}, error) {
		if v23 == nil {
			return nil, nil
		}
		r23 := make([]struct {
			Key   uint16
			Value uint32
		}, 0, len(v23))
		for key, value := range v23 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (uint32, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r23 = append(r23, struct {
				Key   uint16
				Value uint32
			}{k, val})
		}
		return r23, nil
	}(v.nextNICIDs)
	if err != nil {
		return r, err
	}
	r.Started, err = func() (time.Time, error) { return v.started, nil }()
	if err != nil {
		return r, err
	}
	r.Queue, err = func() (uint64, error) { return v.queue, nil }()
	if err != nil {
		return r, err
	}
	r.Enabled, err = func() (bool, error) { return v.enabled, nil }()
	if err != nil {
		return r, err
	}
	r.Issi, err = func() (uint16, error) { return v.issi, nil }()
	if err != nil {
		return r, err
	}
	r.Initialized, err = func() (bool, error) { return v.initialized, nil }()
	if err != nil {
		return r, err
	}
	r.HostEndian, err = func() (byte, error) { return v.hostEndian, nil }()
	if err != nil {
		return r, err
	}
	r.Caps, err = func(v24 [256]byte) ([256]byte, error) {
		var r24 [256]byte
		for i := range v24 {
			item, err := func() (byte, error) { return v24[i], nil }()
			if err != nil {
				return r24, err
			}
			r24[i] = item
		}
		return r24, nil
	}(v.caps)
	if err != nil {
		return r, err
	}
	r.NodeDescription, err = func(v25 [64]byte) ([64]byte, error) {
		var r25 [64]byte
		for i := range v25 {
			item, err := func() (byte, error) { return v25[i], nil }()
			if err != nil {
				return r25, err
			}
			r25[i] = item
		}
		return r25, nil
	}(v.nodeDescription)
	if err != nil {
		return r, err
	}
	r.Resources, err = func(v26 map[resourceKey]bool) ([]struct {
		Key   checkpointresourceKey
		Value bool
	}, error) {
		if v26 == nil {
			return nil, nil
		}
		r26 := make([]struct {
			Key   checkpointresourceKey
			Value bool
		}, 0, len(v26))
		for key, value := range v26 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r26 = append(r26, struct {
				Key   checkpointresourceKey
				Value bool
			}{k, val})
		}
		return r26, nil
	}(v.resources)
	if err != nil {
		return r, err
	}
	r.ResourceOwners, err = func(v27 map[resourceKey]uint16) ([]struct {
		Key   checkpointresourceKey
		Value uint16
	}, error) {
		if v27 == nil {
			return nil, nil
		}
		r27 := make([]struct {
			Key   checkpointresourceKey
			Value uint16
		}, 0, len(v27))
		for key, value := range v27 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (uint16, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r27 = append(r27, struct {
				Key   checkpointresourceKey
				Value uint16
			}{k, val})
		}
		return r27, nil
	}(v.resourceOwners)
	if err != nil {
		return r, err
	}
	r.QCounters, err = func(v28 map[uint32]bool) ([]struct {
		Key   uint32
		Value bool
	}, error) {
		if v28 == nil {
			return nil, nil
		}
		r28 := make([]struct {
			Key   uint32
			Value bool
		}, 0, len(v28))
		for key, value := range v28 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r28 = append(r28, struct {
				Key   uint32
				Value bool
			}{k, val})
		}
		return r28, nil
	}(v.qCounters)
	if err != nil {
		return r, err
	}
	r.QCounterOutOfBuffer, err = func(v29 map[uint32]uint64) ([]struct {
		Key   uint32
		Value uint64
	}, error) {
		if v29 == nil {
			return nil, nil
		}
		r29 := make([]struct {
			Key   uint32
			Value uint64
		}, 0, len(v29))
		for key, value := range v29 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (uint64, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r29 = append(r29, struct {
				Key   uint32
				Value uint64
			}{k, val})
		}
		return r29, nil
	}(v.qCounterOutOfBuffer)
	if err != nil {
		return r, err
	}
	r.Eqs, err = func(v30 map[byte]*eventQueue) ([]struct {
		Key   byte
		Value int
	}, error) {
		if v30 == nil {
			return nil, nil
		}
		r30 := make([]struct {
			Key   byte
			Value int
		}, 0, len(v30))
		for key, value := range v30 {
			k, err := func() (byte, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveeventQueue(g, value)
			if err != nil {
				return nil, err
			}
			r30 = append(r30, struct {
				Key   byte
				Value int
			}{k, val})
		}
		return r30, nil
	}(v.eqs)
	if err != nil {
		return r, err
	}
	r.Pending, err = func() (uint64, error) { return v.pending, nil }()
	if err != nil {
		return r, err
	}
	r.PendingHigh, err = func(v31 [3]uint64) ([3]uint64, error) {
		var r31 [3]uint64
		for i := range v31 {
			item, err := func() (uint64, error) { return v31[i], nil }()
			if err != nil {
				return r31, err
			}
			r31[i] = item
		}
		return r31, nil
	}(v.pendingHigh)
	if err != nil {
		return r, err
	}
	r.PendingSFs, err = func() (uint64, error) { return v.pendingSFs, nil }()
	if err != nil {
		return r, err
	}
	r.UserContexts, err = func(v32 map[uint16]bool) ([]struct {
		Key   uint16
		Value bool
	}, error) {
		if v32 == nil {
			return nil, nil
		}
		r32 := make([]struct {
			Key   uint16
			Value bool
		}, 0, len(v32))
		for key, value := range v32 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r32 = append(r32, struct {
				Key   uint16
				Value bool
			}{k, val})
		}
		return r32, nil
	}(v.userContexts)
	if err != nil {
		return r, err
	}
	r.UserMemory, err = func(v33 map[uint32]*userMemory) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v33 == nil {
			return nil, nil
		}
		r33 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v33))
		for key, value := range v33 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveuserMemory(g, value)
			if err != nil {
				return nil, err
			}
			r33 = append(r33, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r33, nil
	}(v.userMemory)
	if err != nil {
		return r, err
	}
	r.Sfs, err = func(v34 [MaxSFs]subfunction) ([MaxSFs]checkpointsubfunction, error) {
		var r34 [MaxSFs]checkpointsubfunction
		for i := range v34 {
			item, err := encodesubfunction(g, v34[i])
			if err != nil {
				return r34, err
			}
			r34[i] = item
		}
		return r34, nil
	}(v.sfs)
	if err != nil {
		return r, err
	}
	r.HostFunctions, err = savehostFunctions(g, v.hostFunctions)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeModel(g *checkpointDecoder, v checkpointModel) (Model, error) {
	var r Model
	var err error
	r.givenPages, err = func(v35 []uint64) ([]uint64, error) {
		if v35 == nil {
			return nil, nil
		}
		r35 := make([]uint64, len(v35))
		for i := range v35 {
			item, err := func() (uint64, error) { return v35[i], nil }()
			if err != nil {
				return r35, err
			}
			r35[i] = item
		}
		return r35, nil
	}(v.GivenPages)
	if err != nil {
		return r, err
	}
	r.counters, err = decodeethernetCounters(g, v.Counters)
	if err != nil {
		return r, err
	}
	r.vportCounterBase, err = decodeethernetCounters(g, v.VportCounterBase)
	if err != nil {
		return r, err
	}
	r.function, err = func() (uint16, error) { return v.Function, nil }()
	if err != nil {
		return r, err
	}
	r.sfSupported, err = func() (bool, error) { return v.SfSupported, nil }()
	if err != nil {
		return r, err
	}
	r.vfLimit, err = func() (uint16, error) { return v.VfLimit, nil }()
	if err != nil {
		return r, err
	}
	r.vfCount, err = func() (uint16, error) { return v.VfCount, nil }()
	if err != nil {
		return r, err
	}
	r.vfEnabled, err = func(v36 [MaxVFs]bool) ([MaxVFs]bool, error) {
		var r36 [MaxVFs]bool
		for i := range v36 {
			item, err := func() (bool, error) { return v36[i], nil }()
			if err != nil {
				return r36, err
			}
			r36[i] = item
		}
		return r36, nil
	}(v.VfEnabled)
	if err != nil {
		return r, err
	}
	r.embedded, err = func() (bool, error) { return v.Embedded, nil }()
	if err != nil {
		return r, err
	}
	r.remoteHostPort, err = func() (bool, error) { return v.RemoteHostPort, nil }()
	if err != nil {
		return r, err
	}
	r.pendingHostPolicy, err = func() (bool, error) { return v.PendingHostPolicy, nil }()
	if err != nil {
		return r, err
	}
	r.pendingPortChange, err = func() (bool, error) { return v.PendingPortChange, nil }()
	if err != nil {
		return r, err
	}
	r.portWasUp, err = func() (bool, error) { return v.PortWasUp, nil }()
	if err != nil {
		return r, err
	}
	r.port, err = decodeportState(g, v.Port)
	if err != nil {
		return r, err
	}
	r.switchID, err = func() (uint64, error) { return v.SwitchID, nil }()
	if err != nil {
		return r, err
	}
	r.hwsLeaves, err = func(v37 []struct {
		Key   checkpointresourceKey
		Value int
	}) (map[resourceKey]*hwsLeaf, error) {
		if v37 == nil {
			return nil, nil
		}
		r37 := make(map[resourceKey]*hwsLeaf, len(v37))
		for _, pair := range v37 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := loadhwsLeaf(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r37[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r37[k] = value
		}
		return r37, nil
	}(v.HwsLeaves)
	if err != nil {
		return r, err
	}
	r.resourceLife, err = func(v38 []struct {
		Key   checkpointresourceKey
		Value int
	}) (map[resourceKey]*resourceLifetime, error) {
		if v38 == nil {
			return nil, nil
		}
		r38 := make(map[resourceKey]*resourceLifetime, len(v38))
		for _, pair := range v38 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := loadresourceLifetime(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r38[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r38[k] = value
		}
		return r38, nil
	}(v.ResourceLife)
	if err != nil {
		return r, err
	}
	r.retiredSlots, err = func(v39 []struct {
		Key   checkpointresourceKey
		Value bool
	}) (map[resourceKey]bool, error) {
		if v39 == nil {
			return nil, nil
		}
		r39 := make(map[resourceKey]bool, len(v39))
		for _, pair := range v39 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r39[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r39[k] = value
		}
		return r39, nil
	}(v.RetiredSlots)
	if err != nil {
		return r, err
	}
	r.flowCounters, err = func(v40 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*flowCounter, error) {
		if v40 == nil {
			return nil, nil
		}
		r40 := make(map[uint32]*flowCounter, len(v40))
		for _, pair := range v40 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadflowCounter(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r40[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r40[k] = value
		}
		return r40, nil
	}(v.FlowCounters)
	if err != nil {
		return r, err
	}
	r.meters, err = func(v41 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*meterObject, error) {
		if v41 == nil {
			return nil, nil
		}
		r41 := make(map[uint32]*meterObject, len(v41))
		for _, pair := range v41 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadmeterObject(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r41[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r41[k] = value
		}
		return r41, nil
	}(v.Meters)
	if err != nil {
		return r, err
	}
	r.tables, err = func(v42 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*flowTable, error) {
		if v42 == nil {
			return nil, nil
		}
		r42 := make(map[uint32]*flowTable, len(v42))
		for _, pair := range v42 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadflowTable(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r42[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r42[k] = value
		}
		return r42, nil
	}(v.Tables)
	if err != nil {
		return r, err
	}
	r.modifyHeaders, err = func(v43 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*modifyHeader, error) {
		if v43 == nil {
			return nil, nil
		}
		r43 := make(map[uint32]*modifyHeader, len(v43))
		for _, pair := range v43 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadmodifyHeader(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r43[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r43[k] = value
		}
		return r43, nil
	}(v.ModifyHeaders)
	if err != nil {
		return r, err
	}
	r.ingressRoots, err = func(v44 []struct {
		Key   uint16
		Value uint32
	}) (map[uint16]uint32, error) {
		if v44 == nil {
			return nil, nil
		}
		r44 := make(map[uint16]uint32, len(v44))
		for _, pair := range v44 {
			k, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (uint32, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r44[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r44[k] = value
		}
		return r44, nil
	}(v.IngressRoots)
	if err != nil {
		return r, err
	}
	r.managerC0Pass, err = func() (bool, error) { return v.ManagerC0Pass, nil }()
	if err != nil {
		return r, err
	}
	r.rootTable, err = func() (uint32, error) { return v.RootTable, nil }()
	if err != nil {
		return r, err
	}
	r.txRoot, err = func() (uint32, error) { return v.TxRoot, nil }()
	if err != nil {
		return r, err
	}
	r.fdbRoot, err = func() (uint32, error) { return v.FdbRoot, nil }()
	if err != nil {
		return r, err
	}
	r.switchFlows, err = func(v45 []struct {
		Key   checkpointflowKey
		Value int
	}) (map[flowKey]*switchFlowQueue, error) {
		if v45 == nil {
			return nil, nil
		}
		r45 := make(map[flowKey]*switchFlowQueue, len(v45))
		for _, pair := range v45 {
			k, err := decodeflowKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := loadswitchFlowQueue(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r45[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r45[k] = value
		}
		return r45, nil
	}(v.SwitchFlows)
	if err != nil {
		return r, err
	}
	r.switchFlowOrder, err = func(v46 []checkpointflowKey) ([]flowKey, error) {
		if v46 == nil {
			return nil, nil
		}
		r46 := make([]flowKey, len(v46))
		for i := range v46 {
			item, err := decodeflowKey(g, v46[i])
			if err != nil {
				return r46, err
			}
			r46[i] = item
		}
		return r46, nil
	}(v.SwitchFlowOrder)
	if err != nil {
		return r, err
	}
	r.switchNextFlow, err = func() (int, error) { return v.SwitchNextFlow, nil }()
	if err != nil {
		return r, err
	}
	r.switchDepth, err = func() (int, error) { return v.SwitchDepth, nil }()
	if err != nil {
		return r, err
	}
	r.ready, err = func(v47 []checkpointpacketWork) ([]packetWork, error) {
		if v47 == nil {
			return nil, nil
		}
		r47 := make([]packetWork, len(v47))
		for i := range v47 {
			item, err := decodepacketWork(g, v47[i])
			if err != nil {
				return r47, err
			}
			r47[i] = item
		}
		return r47, nil
	}(v.Ready)
	if err != nil {
		return r, err
	}
	r.queued, err = func(v48 []struct {
		Key   checkpointpacketWork
		Value bool
	}) (map[packetWork]bool, error) {
		if v48 == nil {
			return nil, nil
		}
		r48 := make(map[packetWork]bool, len(v48))
		for _, pair := range v48 {
			k, err := decodepacketWork(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r48[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r48[k] = value
		}
		return r48, nil
	}(v.Queued)
	if err != nil {
		return r, err
	}
	r.blocked, err = func(v49 []struct {
		Key   checkpointpacketWork
		Value waitReason
	}) (map[packetWork]waitReason, error) {
		if v49 == nil {
			return nil, nil
		}
		r49 := make(map[packetWork]waitReason, len(v49))
		for _, pair := range v49 {
			k, err := decodepacketWork(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (waitReason, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r49[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r49[k] = value
		}
		return r49, nil
	}(v.Blocked)
	if err != nil {
		return r, err
	}
	r.mkeys, err = func(v50 []struct {
		Key   uint32
		Value []byte
	}) (map[uint32][]byte, error) {
		if v50 == nil {
			return nil, nil
		}
		r50 := make(map[uint32][]byte, len(v50))
		for _, pair := range v50 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func(v51 []byte) ([]byte, error) {
				if v51 == nil {
					return nil, nil
				}
				r51 := make([]byte, len(v51))
				for i := range v51 {
					item, err := func() (byte, error) { return v51[i], nil }()
					if err != nil {
						return r51, err
					}
					r51[i] = item
				}
				return r51, nil
			}(pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r50[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r50[k] = value
		}
		return r50, nil
	}(v.Mkeys)
	if err != nil {
		return r, err
	}
	r.mkeyPages, err = func(v52 []struct {
		Key   uint32
		Value []uint64
	}) (map[uint32][]uint64, error) {
		if v52 == nil {
			return nil, nil
		}
		r52 := make(map[uint32][]uint64, len(v52))
		for _, pair := range v52 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func(v53 []uint64) ([]uint64, error) {
				if v53 == nil {
					return nil, nil
				}
				r53 := make([]uint64, len(v53))
				for i := range v53 {
					item, err := func() (uint64, error) { return v53[i], nil }()
					if err != nil {
						return r53, err
					}
					r53[i] = item
				}
				return r53, nil
			}(pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r52[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r52[k] = value
		}
		return r52, nil
	}(v.MkeyPages)
	if err != nil {
		return r, err
	}
	r.registeredKeys, err = func(v54 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*registeredKey, error) {
		if v54 == nil {
			return nil, nil
		}
		r54 := make(map[uint32]*registeredKey, len(v54))
		for _, pair := range v54 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadregisteredKey(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r54[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r54[k] = value
		}
		return r54, nil
	}(v.RegisteredKeys)
	if err != nil {
		return r, err
	}
	r.cqs, err = func(v55 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*completionQueue, error) {
		if v55 == nil {
			return nil, nil
		}
		r55 := make(map[uint32]*completionQueue, len(v55))
		for _, pair := range v55 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadcompletionQueue(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r55[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r55[k] = value
		}
		return r55, nil
	}(v.Cqs)
	if err != nil {
		return r, err
	}
	r.objects, err = func(v56 []struct {
		Key   checkpointresourceKey
		Value int
	}) (map[resourceKey]*nicObject, error) {
		if v56 == nil {
			return nil, nil
		}
		r56 := make(map[resourceKey]*nicObject, len(v56))
		for _, pair := range v56 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := loadnicObject(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r56[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r56[k] = value
		}
		return r56, nil
	}(v.Objects)
	if err != nil {
		return r, err
	}
	r.nextNICIDs, err = func(v57 []struct {
		Key   uint16
		Value uint32
	}) (map[uint16]uint32, error) {
		if v57 == nil {
			return nil, nil
		}
		r57 := make(map[uint16]uint32, len(v57))
		for _, pair := range v57 {
			k, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (uint32, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r57[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r57[k] = value
		}
		return r57, nil
	}(v.NextNICIDs)
	if err != nil {
		return r, err
	}
	r.started, err = func() (time.Time, error) { return v.Started, nil }()
	if err != nil {
		return r, err
	}
	r.queue, err = func() (uint64, error) { return v.Queue, nil }()
	if err != nil {
		return r, err
	}
	r.enabled, err = func() (bool, error) { return v.Enabled, nil }()
	if err != nil {
		return r, err
	}
	r.issi, err = func() (uint16, error) { return v.Issi, nil }()
	if err != nil {
		return r, err
	}
	r.initialized, err = func() (bool, error) { return v.Initialized, nil }()
	if err != nil {
		return r, err
	}
	r.hostEndian, err = func() (byte, error) { return v.HostEndian, nil }()
	if err != nil {
		return r, err
	}
	r.caps, err = func(v58 [256]byte) ([256]byte, error) {
		var r58 [256]byte
		for i := range v58 {
			item, err := func() (byte, error) { return v58[i], nil }()
			if err != nil {
				return r58, err
			}
			r58[i] = item
		}
		return r58, nil
	}(v.Caps)
	if err != nil {
		return r, err
	}
	r.nodeDescription, err = func(v59 [64]byte) ([64]byte, error) {
		var r59 [64]byte
		for i := range v59 {
			item, err := func() (byte, error) { return v59[i], nil }()
			if err != nil {
				return r59, err
			}
			r59[i] = item
		}
		return r59, nil
	}(v.NodeDescription)
	if err != nil {
		return r, err
	}
	r.resources, err = func(v60 []struct {
		Key   checkpointresourceKey
		Value bool
	}) (map[resourceKey]bool, error) {
		if v60 == nil {
			return nil, nil
		}
		r60 := make(map[resourceKey]bool, len(v60))
		for _, pair := range v60 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r60[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r60[k] = value
		}
		return r60, nil
	}(v.Resources)
	if err != nil {
		return r, err
	}
	r.resourceOwners, err = func(v61 []struct {
		Key   checkpointresourceKey
		Value uint16
	}) (map[resourceKey]uint16, error) {
		if v61 == nil {
			return nil, nil
		}
		r61 := make(map[resourceKey]uint16, len(v61))
		for _, pair := range v61 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (uint16, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r61[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r61[k] = value
		}
		return r61, nil
	}(v.ResourceOwners)
	if err != nil {
		return r, err
	}
	r.qCounters, err = func(v62 []struct {
		Key   uint32
		Value bool
	}) (map[uint32]bool, error) {
		if v62 == nil {
			return nil, nil
		}
		r62 := make(map[uint32]bool, len(v62))
		for _, pair := range v62 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r62[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r62[k] = value
		}
		return r62, nil
	}(v.QCounters)
	if err != nil {
		return r, err
	}
	r.qCounterOutOfBuffer, err = func(v63 []struct {
		Key   uint32
		Value uint64
	}) (map[uint32]uint64, error) {
		if v63 == nil {
			return nil, nil
		}
		r63 := make(map[uint32]uint64, len(v63))
		for _, pair := range v63 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (uint64, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r63[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r63[k] = value
		}
		return r63, nil
	}(v.QCounterOutOfBuffer)
	if err != nil {
		return r, err
	}
	r.eqs, err = func(v64 []struct {
		Key   byte
		Value int
	}) (map[byte]*eventQueue, error) {
		if v64 == nil {
			return nil, nil
		}
		r64 := make(map[byte]*eventQueue, len(v64))
		for _, pair := range v64 {
			k, err := func() (byte, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadeventQueue(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r64[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r64[k] = value
		}
		return r64, nil
	}(v.Eqs)
	if err != nil {
		return r, err
	}
	r.pending, err = func() (uint64, error) { return v.Pending, nil }()
	if err != nil {
		return r, err
	}
	r.pendingHigh, err = func(v65 [3]uint64) ([3]uint64, error) {
		var r65 [3]uint64
		for i := range v65 {
			item, err := func() (uint64, error) { return v65[i], nil }()
			if err != nil {
				return r65, err
			}
			r65[i] = item
		}
		return r65, nil
	}(v.PendingHigh)
	if err != nil {
		return r, err
	}
	r.pendingSFs, err = func() (uint64, error) { return v.PendingSFs, nil }()
	if err != nil {
		return r, err
	}
	r.userContexts, err = func(v66 []struct {
		Key   uint16
		Value bool
	}) (map[uint16]bool, error) {
		if v66 == nil {
			return nil, nil
		}
		r66 := make(map[uint16]bool, len(v66))
		for _, pair := range v66 {
			k, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r66[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r66[k] = value
		}
		return r66, nil
	}(v.UserContexts)
	if err != nil {
		return r, err
	}
	r.userMemory, err = func(v67 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*userMemory, error) {
		if v67 == nil {
			return nil, nil
		}
		r67 := make(map[uint32]*userMemory, len(v67))
		for _, pair := range v67 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loaduserMemory(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r67[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r67[k] = value
		}
		return r67, nil
	}(v.UserMemory)
	if err != nil {
		return r, err
	}
	r.sfs, err = func(v68 [MaxSFs]checkpointsubfunction) ([MaxSFs]subfunction, error) {
		var r68 [MaxSFs]subfunction
		for i := range v68 {
			item, err := decodesubfunction(g, v68[i])
			if err != nil {
				return r68, err
			}
			r68[i] = item
		}
		return r68, nil
	}(v.Sfs)
	if err != nil {
		return r, err
	}
	r.hostFunctions, err = loadhostFunctions(g, v.HostFunctions)
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveModel(g *checkpointEncoder, v *Model) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "Model"})
	data, err := encodeModel(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadModel(g *checkpointDecoder, id int) (*Model, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "Model" {
		return nil, fmt.Errorf("invalid Model checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*Model)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(Model)
	g.values[id] = v
	var data checkpointModel
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeModel(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointactionSTEJump struct {
	Base  uint32 `json:"base"`
	Index uint32 `json:"index"`
	Pd    uint32 `json:"pd"`
	Pool  int    `json:"pool"`
}

func encodeactionSTEJump(g *checkpointEncoder, v actionSTEJump) (checkpointactionSTEJump, error) {
	var r checkpointactionSTEJump
	var err error
	r.Base, err = func() (uint32, error) { return v.base, nil }()
	if err != nil {
		return r, err
	}
	r.Index, err = func() (uint32, error) { return v.index, nil }()
	if err != nil {
		return r, err
	}
	r.Pd, err = func() (uint32, error) { return v.pd, nil }()
	if err != nil {
		return r, err
	}
	r.Pool, err = savehwsLeaf(g, v.pool)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeactionSTEJump(g *checkpointDecoder, v checkpointactionSTEJump) (actionSTEJump, error) {
	var r actionSTEJump
	var err error
	r.base, err = func() (uint32, error) { return v.Base, nil }()
	if err != nil {
		return r, err
	}
	r.index, err = func() (uint32, error) { return v.Index, nil }()
	if err != nil {
		return r, err
	}
	r.pd, err = func() (uint32, error) { return v.Pd, nil }()
	if err != nil {
		return r, err
	}
	r.pool, err = loadhwsLeaf(g, v.Pool)
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveactionSTEJump(g *checkpointEncoder, v *actionSTEJump) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "actionSTEJump"})
	data, err := encodeactionSTEJump(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadactionSTEJump(g *checkpointDecoder, id int) (*actionSTEJump, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "actionSTEJump" {
		return nil, fmt.Errorf("invalid actionSTEJump checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*actionSTEJump)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(actionSTEJump)
	g.values[id] = v
	var data checkpointactionSTEJump
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeactionSTEJump(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointcompletionQueue struct {
	Umem         uint32            `json:"umem"`
	DoorbellUMEM uint32            `json:"doorbellUMEM"`
	Doorbell     uint64            `json:"doorbell"`
	Owner        uint16            `json:"owner"`
	Context      [64]byte          `json:"context"`
	Ring         checkpointdmaRing `json:"ring"`
	Producer     uint32            `json:"producer"`
	Armed        bool              `json:"armed"`
	ArmConsumer  uint32            `json:"armConsumer"`
}

func encodecompletionQueue(g *checkpointEncoder, v completionQueue) (checkpointcompletionQueue, error) {
	var r checkpointcompletionQueue
	var err error
	r.Umem, err = func() (uint32, error) { return v.umem, nil }()
	if err != nil {
		return r, err
	}
	r.DoorbellUMEM, err = func() (uint32, error) { return v.doorbellUMEM, nil }()
	if err != nil {
		return r, err
	}
	r.Doorbell, err = func() (uint64, error) { return v.doorbell, nil }()
	if err != nil {
		return r, err
	}
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Context, err = func(v69 [64]byte) ([64]byte, error) {
		var r69 [64]byte
		for i := range v69 {
			item, err := func() (byte, error) { return v69[i], nil }()
			if err != nil {
				return r69, err
			}
			r69[i] = item
		}
		return r69, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.Ring, err = encodedmaRing(g, v.ring)
	if err != nil {
		return r, err
	}
	r.Producer, err = func() (uint32, error) { return v.producer, nil }()
	if err != nil {
		return r, err
	}
	r.Armed, err = func() (bool, error) { return v.armed, nil }()
	if err != nil {
		return r, err
	}
	r.ArmConsumer, err = func() (uint32, error) { return v.armConsumer, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodecompletionQueue(g *checkpointDecoder, v checkpointcompletionQueue) (completionQueue, error) {
	var r completionQueue
	var err error
	r.umem, err = func() (uint32, error) { return v.Umem, nil }()
	if err != nil {
		return r, err
	}
	r.doorbellUMEM, err = func() (uint32, error) { return v.DoorbellUMEM, nil }()
	if err != nil {
		return r, err
	}
	r.doorbell, err = func() (uint64, error) { return v.Doorbell, nil }()
	if err != nil {
		return r, err
	}
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.context, err = func(v70 [64]byte) ([64]byte, error) {
		var r70 [64]byte
		for i := range v70 {
			item, err := func() (byte, error) { return v70[i], nil }()
			if err != nil {
				return r70, err
			}
			r70[i] = item
		}
		return r70, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.ring, err = decodedmaRing(g, v.Ring)
	if err != nil {
		return r, err
	}
	r.producer, err = func() (uint32, error) { return v.Producer, nil }()
	if err != nil {
		return r, err
	}
	r.armed, err = func() (bool, error) { return v.Armed, nil }()
	if err != nil {
		return r, err
	}
	r.armConsumer, err = func() (uint32, error) { return v.ArmConsumer, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savecompletionQueue(g *checkpointEncoder, v *completionQueue) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "completionQueue"})
	data, err := encodecompletionQueue(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadcompletionQueue(g *checkpointDecoder, id int) (*completionQueue, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "completionQueue" {
		return nil, fmt.Errorf("invalid completionQueue checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*completionQueue)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(completionQueue)
	g.values[id] = v
	var data checkpointcompletionQueue
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodecompletionQueue(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointdirectionCounters struct {
	Total    checkpointtrafficCount    `json:"total"`
	Class    [3]checkpointtrafficCount `json:"class"`
	Priority [8]checkpointtrafficCount `json:"priority"`
	Sizes    [10]uint64                `json:"sizes"`
}

func encodedirectionCounters(g *checkpointEncoder, v directionCounters) (checkpointdirectionCounters, error) {
	var r checkpointdirectionCounters
	var err error
	r.Total, err = encodetrafficCount(g, v.total)
	if err != nil {
		return r, err
	}
	r.Class, err = func(v71 [3]trafficCount) ([3]checkpointtrafficCount, error) {
		var r71 [3]checkpointtrafficCount
		for i := range v71 {
			item, err := encodetrafficCount(g, v71[i])
			if err != nil {
				return r71, err
			}
			r71[i] = item
		}
		return r71, nil
	}(v.class)
	if err != nil {
		return r, err
	}
	r.Priority, err = func(v72 [8]trafficCount) ([8]checkpointtrafficCount, error) {
		var r72 [8]checkpointtrafficCount
		for i := range v72 {
			item, err := encodetrafficCount(g, v72[i])
			if err != nil {
				return r72, err
			}
			r72[i] = item
		}
		return r72, nil
	}(v.priority)
	if err != nil {
		return r, err
	}
	r.Sizes, err = func(v73 [10]uint64) ([10]uint64, error) {
		var r73 [10]uint64
		for i := range v73 {
			item, err := func() (uint64, error) { return v73[i], nil }()
			if err != nil {
				return r73, err
			}
			r73[i] = item
		}
		return r73, nil
	}(v.sizes)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodedirectionCounters(g *checkpointDecoder, v checkpointdirectionCounters) (directionCounters, error) {
	var r directionCounters
	var err error
	r.total, err = decodetrafficCount(g, v.Total)
	if err != nil {
		return r, err
	}
	r.class, err = func(v74 [3]checkpointtrafficCount) ([3]trafficCount, error) {
		var r74 [3]trafficCount
		for i := range v74 {
			item, err := decodetrafficCount(g, v74[i])
			if err != nil {
				return r74, err
			}
			r74[i] = item
		}
		return r74, nil
	}(v.Class)
	if err != nil {
		return r, err
	}
	r.priority, err = func(v75 [8]checkpointtrafficCount) ([8]trafficCount, error) {
		var r75 [8]trafficCount
		for i := range v75 {
			item, err := decodetrafficCount(g, v75[i])
			if err != nil {
				return r75, err
			}
			r75[i] = item
		}
		return r75, nil
	}(v.Priority)
	if err != nil {
		return r, err
	}
	r.sizes, err = func(v76 [10]uint64) ([10]uint64, error) {
		var r76 [10]uint64
		for i := range v76 {
			item, err := func() (uint64, error) { return v76[i], nil }()
			if err != nil {
				return r76, err
			}
			r76[i] = item
		}
		return r76, nil
	}(v.Sizes)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savedirectionCounters(g *checkpointEncoder, v *directionCounters) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "directionCounters"})
	data, err := encodedirectionCounters(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loaddirectionCounters(g *checkpointDecoder, id int) (*directionCounters, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "directionCounters" {
		return nil, fmt.Errorf("invalid directionCounters checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*directionCounters)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(directionCounters)
	g.values[id] = v
	var data checkpointdirectionCounters
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodedirectionCounters(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointdmaRing struct {
	Pages      []uint64 `json:"pages"`
	BaseOffset uint64   `json:"baseOffset"`
	PageShift  uint     `json:"pageShift"`
	LogSize    uint     `json:"logSize"`
	LogStride  uint     `json:"logStride"`
}

func encodedmaRing(g *checkpointEncoder, v dmaRing) (checkpointdmaRing, error) {
	var r checkpointdmaRing
	var err error
	r.Pages, err = func(v77 []uint64) ([]uint64, error) {
		if v77 == nil {
			return nil, nil
		}
		r77 := make([]uint64, len(v77))
		for i := range v77 {
			item, err := func() (uint64, error) { return v77[i], nil }()
			if err != nil {
				return r77, err
			}
			r77[i] = item
		}
		return r77, nil
	}(v.pages)
	if err != nil {
		return r, err
	}
	r.BaseOffset, err = func() (uint64, error) { return v.baseOffset, nil }()
	if err != nil {
		return r, err
	}
	r.PageShift, err = func() (uint, error) { return v.pageShift, nil }()
	if err != nil {
		return r, err
	}
	r.LogSize, err = func() (uint, error) { return v.logSize, nil }()
	if err != nil {
		return r, err
	}
	r.LogStride, err = func() (uint, error) { return v.logStride, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodedmaRing(g *checkpointDecoder, v checkpointdmaRing) (dmaRing, error) {
	var r dmaRing
	var err error
	r.pages, err = func(v78 []uint64) ([]uint64, error) {
		if v78 == nil {
			return nil, nil
		}
		r78 := make([]uint64, len(v78))
		for i := range v78 {
			item, err := func() (uint64, error) { return v78[i], nil }()
			if err != nil {
				return r78, err
			}
			r78[i] = item
		}
		return r78, nil
	}(v.Pages)
	if err != nil {
		return r, err
	}
	r.baseOffset, err = func() (uint64, error) { return v.BaseOffset, nil }()
	if err != nil {
		return r, err
	}
	r.pageShift, err = func() (uint, error) { return v.PageShift, nil }()
	if err != nil {
		return r, err
	}
	r.logSize, err = func() (uint, error) { return v.LogSize, nil }()
	if err != nil {
		return r, err
	}
	r.logStride, err = func() (uint, error) { return v.LogStride, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savedmaRing(g *checkpointEncoder, v *dmaRing) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "dmaRing"})
	data, err := encodedmaRing(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loaddmaRing(g *checkpointDecoder, id int) (*dmaRing, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "dmaRing" {
		return nil, fmt.Errorf("invalid dmaRing checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*dmaRing)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(dmaRing)
	g.values[id] = v
	var data checkpointdmaRing
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodedmaRing(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointetherTypeEdit struct {
	Value   uint16 `json:"value"`
	Reparse bool   `json:"reparse"`
}

func encodeetherTypeEdit(g *checkpointEncoder, v etherTypeEdit) (checkpointetherTypeEdit, error) {
	var r checkpointetherTypeEdit
	var err error
	r.Value, err = func() (uint16, error) { return v.value, nil }()
	if err != nil {
		return r, err
	}
	r.Reparse, err = func() (bool, error) { return v.reparse, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeetherTypeEdit(g *checkpointDecoder, v checkpointetherTypeEdit) (etherTypeEdit, error) {
	var r etherTypeEdit
	var err error
	r.value, err = func() (uint16, error) { return v.Value, nil }()
	if err != nil {
		return r, err
	}
	r.reparse, err = func() (bool, error) { return v.Reparse, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveetherTypeEdit(g *checkpointEncoder, v *etherTypeEdit) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "etherTypeEdit"})
	data, err := encodeetherTypeEdit(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadetherTypeEdit(g *checkpointDecoder, id int) (*etherTypeEdit, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "etherTypeEdit" {
		return nil, fmt.Errorf("invalid etherTypeEdit checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*etherTypeEdit)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(etherTypeEdit)
	g.values[id] = v
	var data checkpointetherTypeEdit
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeetherTypeEdit(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointethernetCounters struct {
	Rx checkpointdirectionCounters `json:"rx"`
	Tx checkpointdirectionCounters `json:"tx"`
}

func encodeethernetCounters(g *checkpointEncoder, v ethernetCounters) (checkpointethernetCounters, error) {
	var r checkpointethernetCounters
	var err error
	r.Rx, err = encodedirectionCounters(g, v.rx)
	if err != nil {
		return r, err
	}
	r.Tx, err = encodedirectionCounters(g, v.tx)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeethernetCounters(g *checkpointDecoder, v checkpointethernetCounters) (ethernetCounters, error) {
	var r ethernetCounters
	var err error
	r.rx, err = decodedirectionCounters(g, v.Rx)
	if err != nil {
		return r, err
	}
	r.tx, err = decodedirectionCounters(g, v.Tx)
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveethernetCounters(g *checkpointEncoder, v *ethernetCounters) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "ethernetCounters"})
	data, err := encodeethernetCounters(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadethernetCounters(g *checkpointDecoder, id int) (*ethernetCounters, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "ethernetCounters" {
		return nil, fmt.Errorf("invalid ethernetCounters checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*ethernetCounters)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(ethernetCounters)
	g.values[id] = v
	var data checkpointethernetCounters
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeethernetCounters(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointeventQueue struct {
	Context   [64]byte  `json:"context"`
	Pages     []uint64  `json:"pages"`
	PageShift uint      `json:"pageShift"`
	LogSize   uint      `json:"logSize"`
	Uar       uint32    `json:"uar"`
	Vector    uint      `json:"vector"`
	Mask      [4]uint64 `json:"mask"`
	Producer  uint32    `json:"producer"`
	Consumer  uint32    `json:"consumer"`
	Armed     bool      `json:"armed"`
}

func encodeeventQueue(g *checkpointEncoder, v eventQueue) (checkpointeventQueue, error) {
	var r checkpointeventQueue
	var err error
	r.Context, err = func(v79 [64]byte) ([64]byte, error) {
		var r79 [64]byte
		for i := range v79 {
			item, err := func() (byte, error) { return v79[i], nil }()
			if err != nil {
				return r79, err
			}
			r79[i] = item
		}
		return r79, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.Pages, err = func(v80 []uint64) ([]uint64, error) {
		if v80 == nil {
			return nil, nil
		}
		r80 := make([]uint64, len(v80))
		for i := range v80 {
			item, err := func() (uint64, error) { return v80[i], nil }()
			if err != nil {
				return r80, err
			}
			r80[i] = item
		}
		return r80, nil
	}(v.pages)
	if err != nil {
		return r, err
	}
	r.PageShift, err = func() (uint, error) { return v.pageShift, nil }()
	if err != nil {
		return r, err
	}
	r.LogSize, err = func() (uint, error) { return v.logSize, nil }()
	if err != nil {
		return r, err
	}
	r.Uar, err = func() (uint32, error) { return v.uar, nil }()
	if err != nil {
		return r, err
	}
	r.Vector, err = func() (uint, error) { return v.vector, nil }()
	if err != nil {
		return r, err
	}
	r.Mask, err = func(v81 [4]uint64) ([4]uint64, error) {
		var r81 [4]uint64
		for i := range v81 {
			item, err := func() (uint64, error) { return v81[i], nil }()
			if err != nil {
				return r81, err
			}
			r81[i] = item
		}
		return r81, nil
	}(v.mask)
	if err != nil {
		return r, err
	}
	r.Producer, err = func() (uint32, error) { return v.producer, nil }()
	if err != nil {
		return r, err
	}
	r.Consumer, err = func() (uint32, error) { return v.consumer, nil }()
	if err != nil {
		return r, err
	}
	r.Armed, err = func() (bool, error) { return v.armed, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeeventQueue(g *checkpointDecoder, v checkpointeventQueue) (eventQueue, error) {
	var r eventQueue
	var err error
	r.context, err = func(v82 [64]byte) ([64]byte, error) {
		var r82 [64]byte
		for i := range v82 {
			item, err := func() (byte, error) { return v82[i], nil }()
			if err != nil {
				return r82, err
			}
			r82[i] = item
		}
		return r82, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.pages, err = func(v83 []uint64) ([]uint64, error) {
		if v83 == nil {
			return nil, nil
		}
		r83 := make([]uint64, len(v83))
		for i := range v83 {
			item, err := func() (uint64, error) { return v83[i], nil }()
			if err != nil {
				return r83, err
			}
			r83[i] = item
		}
		return r83, nil
	}(v.Pages)
	if err != nil {
		return r, err
	}
	r.pageShift, err = func() (uint, error) { return v.PageShift, nil }()
	if err != nil {
		return r, err
	}
	r.logSize, err = func() (uint, error) { return v.LogSize, nil }()
	if err != nil {
		return r, err
	}
	r.uar, err = func() (uint32, error) { return v.Uar, nil }()
	if err != nil {
		return r, err
	}
	r.vector, err = func() (uint, error) { return v.Vector, nil }()
	if err != nil {
		return r, err
	}
	r.mask, err = func(v84 [4]uint64) ([4]uint64, error) {
		var r84 [4]uint64
		for i := range v84 {
			item, err := func() (uint64, error) { return v84[i], nil }()
			if err != nil {
				return r84, err
			}
			r84[i] = item
		}
		return r84, nil
	}(v.Mask)
	if err != nil {
		return r, err
	}
	r.producer, err = func() (uint32, error) { return v.Producer, nil }()
	if err != nil {
		return r, err
	}
	r.consumer, err = func() (uint32, error) { return v.Consumer, nil }()
	if err != nil {
		return r, err
	}
	r.armed, err = func() (bool, error) { return v.Armed, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveeventQueue(g *checkpointEncoder, v *eventQueue) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "eventQueue"})
	data, err := encodeeventQueue(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadeventQueue(g *checkpointDecoder, id int) (*eventQueue, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "eventQueue" {
		return nil, fmt.Errorf("invalid eventQueue checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*eventQueue)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(eventQueue)
	g.values[id] = v
	var data checkpointeventQueue
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeeventQueue(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointflowCounter struct {
	Owner   uint16 `json:"owner"`
	Pd      uint32 `json:"pd"`
	Packets uint64 `json:"packets"`
	Octets  uint64 `json:"octets"`
	Base    uint32 `json:"base"`
	Count   uint32 `json:"count"`
}

func encodeflowCounter(g *checkpointEncoder, v flowCounter) (checkpointflowCounter, error) {
	var r checkpointflowCounter
	var err error
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Pd, err = func() (uint32, error) { return v.pd, nil }()
	if err != nil {
		return r, err
	}
	r.Packets, err = func() (uint64, error) { return v.packets, nil }()
	if err != nil {
		return r, err
	}
	r.Octets, err = func() (uint64, error) { return v.octets, nil }()
	if err != nil {
		return r, err
	}
	r.Base, err = func() (uint32, error) { return v.base, nil }()
	if err != nil {
		return r, err
	}
	r.Count, err = func() (uint32, error) { return v.count, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeflowCounter(g *checkpointDecoder, v checkpointflowCounter) (flowCounter, error) {
	var r flowCounter
	var err error
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.pd, err = func() (uint32, error) { return v.Pd, nil }()
	if err != nil {
		return r, err
	}
	r.packets, err = func() (uint64, error) { return v.Packets, nil }()
	if err != nil {
		return r, err
	}
	r.octets, err = func() (uint64, error) { return v.Octets, nil }()
	if err != nil {
		return r, err
	}
	r.base, err = func() (uint32, error) { return v.Base, nil }()
	if err != nil {
		return r, err
	}
	r.count, err = func() (uint32, error) { return v.Count, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveflowCounter(g *checkpointEncoder, v *flowCounter) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "flowCounter"})
	data, err := encodeflowCounter(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadflowCounter(g *checkpointDecoder, id int) (*flowCounter, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "flowCounter" {
		return nil, fmt.Errorf("invalid flowCounter checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*flowCounter)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(flowCounter)
	g.values[id] = v
	var data checkpointflowCounter
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeflowCounter(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointflowEntry struct {
	ActionSTE      int      `json:"actionSTE"`
	FdbRX          bool     `json:"fdbRX"`
	Branches       []uint32 `json:"branches"`
	Tag            *uint32  `json:"tag"`
	EtherType      int      `json:"etherType"`
	Metadata       int      `json:"metadata"`
	Pattern        int      `json:"pattern"`
	HeaderInsert   int      `json:"headerInsert"`
	Reparse        bool     `json:"reparse"`
	ModifyHeader   uint32   `json:"modifyHeader"`
	Meter          int      `json:"meter"`
	Counter        uint32   `json:"counter"`
	Group          uint32   `json:"group"`
	Value          []byte   `json:"value"`
	Action         uint64   `json:"action"`
	Destination    uint32   `json:"destination"`
	KernelPeerMiss bool     `json:"kernelPeerMiss"`
	FlowTag        uint32   `json:"flowTag"`
	Kind           byte     `json:"kind"`
	RemoveHeader   byte     `json:"removeHeader"`
	RemoveTags     byte     `json:"removeTags"`
	RemoveReparse  bool     `json:"removeReparse"`
	PushVLAN       uint32   `json:"pushVLAN"`
	PushReparse    bool     `json:"pushReparse"`
}

func encodeflowEntry(g *checkpointEncoder, v flowEntry) (checkpointflowEntry, error) {
	var r checkpointflowEntry
	var err error
	r.ActionSTE, err = saveactionSTEJump(g, v.actionSTE)
	if err != nil {
		return r, err
	}
	r.FdbRX, err = func() (bool, error) { return v.fdbRX, nil }()
	if err != nil {
		return r, err
	}
	r.Branches, err = func(v85 []uint32) ([]uint32, error) {
		if v85 == nil {
			return nil, nil
		}
		r85 := make([]uint32, len(v85))
		for i := range v85 {
			item, err := func() (uint32, error) { return v85[i], nil }()
			if err != nil {
				return r85, err
			}
			r85[i] = item
		}
		return r85, nil
	}(v.branches)
	if err != nil {
		return r, err
	}
	r.Tag, err = func(v86 *uint32) (*uint32, error) {
		if v86 == nil {
			return nil, nil
		}
		item, err := func() (uint32, error) { return *v86, nil }()
		if err != nil {
			return nil, err
		}
		return &item, nil
	}(v.tag)
	if err != nil {
		return r, err
	}
	r.EtherType, err = saveetherTypeEdit(g, v.etherType)
	if err != nil {
		return r, err
	}
	r.Metadata, err = savemetadataSet(g, v.metadata)
	if err != nil {
		return r, err
	}
	r.Pattern, err = savepatternEdit(g, v.pattern)
	if err != nil {
		return r, err
	}
	r.HeaderInsert, err = saveheaderInsertEdit(g, v.headerInsert)
	if err != nil {
		return r, err
	}
	r.Reparse, err = func() (bool, error) { return v.reparse, nil }()
	if err != nil {
		return r, err
	}
	r.ModifyHeader, err = func() (uint32, error) { return v.modifyHeader, nil }()
	if err != nil {
		return r, err
	}
	r.Meter, err = savemeterAction(g, v.meter)
	if err != nil {
		return r, err
	}
	r.Counter, err = func() (uint32, error) { return v.counter, nil }()
	if err != nil {
		return r, err
	}
	r.Group, err = func() (uint32, error) { return v.group, nil }()
	if err != nil {
		return r, err
	}
	r.Value, err = func(v87 []byte) ([]byte, error) {
		if v87 == nil {
			return nil, nil
		}
		r87 := make([]byte, len(v87))
		for i := range v87 {
			item, err := func() (byte, error) { return v87[i], nil }()
			if err != nil {
				return r87, err
			}
			r87[i] = item
		}
		return r87, nil
	}(v.value)
	if err != nil {
		return r, err
	}
	r.Action, err = func() (uint64, error) { return v.action, nil }()
	if err != nil {
		return r, err
	}
	r.Destination, err = func() (uint32, error) { return v.destination, nil }()
	if err != nil {
		return r, err
	}
	r.KernelPeerMiss, err = func() (bool, error) { return v.kernelPeerMiss, nil }()
	if err != nil {
		return r, err
	}
	r.FlowTag, err = func() (uint32, error) { return v.flowTag, nil }()
	if err != nil {
		return r, err
	}
	r.Kind, err = func() (byte, error) { return v.kind, nil }()
	if err != nil {
		return r, err
	}
	r.RemoveHeader, err = func() (byte, error) { return v.removeHeader, nil }()
	if err != nil {
		return r, err
	}
	r.RemoveTags, err = func() (byte, error) { return v.removeTags, nil }()
	if err != nil {
		return r, err
	}
	r.RemoveReparse, err = func() (bool, error) { return v.removeReparse, nil }()
	if err != nil {
		return r, err
	}
	r.PushVLAN, err = func() (uint32, error) { return v.pushVLAN, nil }()
	if err != nil {
		return r, err
	}
	r.PushReparse, err = func() (bool, error) { return v.pushReparse, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeflowEntry(g *checkpointDecoder, v checkpointflowEntry) (flowEntry, error) {
	var r flowEntry
	var err error
	r.actionSTE, err = loadactionSTEJump(g, v.ActionSTE)
	if err != nil {
		return r, err
	}
	r.fdbRX, err = func() (bool, error) { return v.FdbRX, nil }()
	if err != nil {
		return r, err
	}
	r.branches, err = func(v88 []uint32) ([]uint32, error) {
		if v88 == nil {
			return nil, nil
		}
		r88 := make([]uint32, len(v88))
		for i := range v88 {
			item, err := func() (uint32, error) { return v88[i], nil }()
			if err != nil {
				return r88, err
			}
			r88[i] = item
		}
		return r88, nil
	}(v.Branches)
	if err != nil {
		return r, err
	}
	r.tag, err = func(v89 *uint32) (*uint32, error) {
		if v89 == nil {
			return nil, nil
		}
		item, err := func() (uint32, error) { return *v89, nil }()
		if err != nil {
			return nil, err
		}
		return &item, nil
	}(v.Tag)
	if err != nil {
		return r, err
	}
	r.etherType, err = loadetherTypeEdit(g, v.EtherType)
	if err != nil {
		return r, err
	}
	r.metadata, err = loadmetadataSet(g, v.Metadata)
	if err != nil {
		return r, err
	}
	r.pattern, err = loadpatternEdit(g, v.Pattern)
	if err != nil {
		return r, err
	}
	r.headerInsert, err = loadheaderInsertEdit(g, v.HeaderInsert)
	if err != nil {
		return r, err
	}
	r.reparse, err = func() (bool, error) { return v.Reparse, nil }()
	if err != nil {
		return r, err
	}
	r.modifyHeader, err = func() (uint32, error) { return v.ModifyHeader, nil }()
	if err != nil {
		return r, err
	}
	r.meter, err = loadmeterAction(g, v.Meter)
	if err != nil {
		return r, err
	}
	r.counter, err = func() (uint32, error) { return v.Counter, nil }()
	if err != nil {
		return r, err
	}
	r.group, err = func() (uint32, error) { return v.Group, nil }()
	if err != nil {
		return r, err
	}
	r.value, err = func(v90 []byte) ([]byte, error) {
		if v90 == nil {
			return nil, nil
		}
		r90 := make([]byte, len(v90))
		for i := range v90 {
			item, err := func() (byte, error) { return v90[i], nil }()
			if err != nil {
				return r90, err
			}
			r90[i] = item
		}
		return r90, nil
	}(v.Value)
	if err != nil {
		return r, err
	}
	r.action, err = func() (uint64, error) { return v.Action, nil }()
	if err != nil {
		return r, err
	}
	r.destination, err = func() (uint32, error) { return v.Destination, nil }()
	if err != nil {
		return r, err
	}
	r.kernelPeerMiss, err = func() (bool, error) { return v.KernelPeerMiss, nil }()
	if err != nil {
		return r, err
	}
	r.flowTag, err = func() (uint32, error) { return v.FlowTag, nil }()
	if err != nil {
		return r, err
	}
	r.kind, err = func() (byte, error) { return v.Kind, nil }()
	if err != nil {
		return r, err
	}
	r.removeHeader, err = func() (byte, error) { return v.RemoveHeader, nil }()
	if err != nil {
		return r, err
	}
	r.removeTags, err = func() (byte, error) { return v.RemoveTags, nil }()
	if err != nil {
		return r, err
	}
	r.removeReparse, err = func() (bool, error) { return v.RemoveReparse, nil }()
	if err != nil {
		return r, err
	}
	r.pushVLAN, err = func() (uint32, error) { return v.PushVLAN, nil }()
	if err != nil {
		return r, err
	}
	r.pushReparse, err = func() (bool, error) { return v.PushReparse, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveflowEntry(g *checkpointEncoder, v *flowEntry) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "flowEntry"})
	data, err := encodeflowEntry(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadflowEntry(g *checkpointDecoder, id int) (*flowEntry, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "flowEntry" {
		return nil, fmt.Errorf("invalid flowEntry checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*flowEntry)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(flowEntry)
	g.values[id] = v
	var data checkpointflowEntry
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeflowEntry(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointflowEvaluation struct {
	Now     time.Time `json:"now"`
	Packet  int       `json:"packet"`
	FlowTag uint32    `json:"flowTag"`
	Frame   []byte    `json:"frame"`
	Meters  []struct {
		Key   int
		Value [2]checkpointmeterCredit
	} `json:"meters"`
	FirstCounter int      `json:"firstCounter"`
	Counters     []int    `json:"counters"`
	Octets       uint64   `json:"octets"`
	Metadata     [32]byte `json:"metadata"`
	RegisterB    uint32   `json:"registerB"`
}

func encodeflowEvaluation(g *checkpointEncoder, v flowEvaluation) (checkpointflowEvaluation, error) {
	var r checkpointflowEvaluation
	var err error
	r.Now, err = func() (time.Time, error) { return v.now, nil }()
	if err != nil {
		return r, err
	}
	r.Packet, err = saveflowPacket(g, v.packet)
	if err != nil {
		return r, err
	}
	r.FlowTag, err = func() (uint32, error) { return v.flowTag, nil }()
	if err != nil {
		return r, err
	}
	r.Frame, err = func(v91 []byte) ([]byte, error) {
		if v91 == nil {
			return nil, nil
		}
		r91 := make([]byte, len(v91))
		for i := range v91 {
			item, err := func() (byte, error) { return v91[i], nil }()
			if err != nil {
				return r91, err
			}
			r91[i] = item
		}
		return r91, nil
	}(v.frame)
	if err != nil {
		return r, err
	}
	r.Meters, err = func(v92 map[*meterObject][2]meterCredit) ([]struct {
		Key   int
		Value [2]checkpointmeterCredit
	}, error) {
		if v92 == nil {
			return nil, nil
		}
		r92 := make([]struct {
			Key   int
			Value [2]checkpointmeterCredit
		}, 0, len(v92))
		for key, value := range v92 {
			k, err := savemeterObject(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func(v93 [2]meterCredit) ([2]checkpointmeterCredit, error) {
				var r93 [2]checkpointmeterCredit
				for i := range v93 {
					item, err := encodemeterCredit(g, v93[i])
					if err != nil {
						return r93, err
					}
					r93[i] = item
				}
				return r93, nil
			}(value)
			if err != nil {
				return nil, err
			}
			r92 = append(r92, struct {
				Key   int
				Value [2]checkpointmeterCredit
			}{k, val})
		}
		return r92, nil
	}(v.meters)
	if err != nil {
		return r, err
	}
	r.FirstCounter, err = saveflowCounter(g, v.firstCounter)
	if err != nil {
		return r, err
	}
	r.Counters, err = func(v94 []*flowCounter) ([]int, error) {
		if v94 == nil {
			return nil, nil
		}
		r94 := make([]int, len(v94))
		for i := range v94 {
			item, err := saveflowCounter(g, v94[i])
			if err != nil {
				return r94, err
			}
			r94[i] = item
		}
		return r94, nil
	}(v.counters)
	if err != nil {
		return r, err
	}
	r.Octets, err = func() (uint64, error) { return v.octets, nil }()
	if err != nil {
		return r, err
	}
	r.Metadata, err = func(v95 [32]byte) ([32]byte, error) {
		var r95 [32]byte
		for i := range v95 {
			item, err := func() (byte, error) { return v95[i], nil }()
			if err != nil {
				return r95, err
			}
			r95[i] = item
		}
		return r95, nil
	}(v.metadata)
	if err != nil {
		return r, err
	}
	r.RegisterB, err = func() (uint32, error) { return v.registerB, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeflowEvaluation(g *checkpointDecoder, v checkpointflowEvaluation) (flowEvaluation, error) {
	var r flowEvaluation
	var err error
	r.now, err = func() (time.Time, error) { return v.Now, nil }()
	if err != nil {
		return r, err
	}
	r.packet, err = loadflowPacket(g, v.Packet)
	if err != nil {
		return r, err
	}
	r.flowTag, err = func() (uint32, error) { return v.FlowTag, nil }()
	if err != nil {
		return r, err
	}
	r.frame, err = func(v96 []byte) ([]byte, error) {
		if v96 == nil {
			return nil, nil
		}
		r96 := make([]byte, len(v96))
		for i := range v96 {
			item, err := func() (byte, error) { return v96[i], nil }()
			if err != nil {
				return r96, err
			}
			r96[i] = item
		}
		return r96, nil
	}(v.Frame)
	if err != nil {
		return r, err
	}
	r.meters, err = func(v97 []struct {
		Key   int
		Value [2]checkpointmeterCredit
	}) (map[*meterObject][2]meterCredit, error) {
		if v97 == nil {
			return nil, nil
		}
		r97 := make(map[*meterObject][2]meterCredit, len(v97))
		for _, pair := range v97 {
			k, err := loadmeterObject(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func(v98 [2]checkpointmeterCredit) ([2]meterCredit, error) {
				var r98 [2]meterCredit
				for i := range v98 {
					item, err := decodemeterCredit(g, v98[i])
					if err != nil {
						return r98, err
					}
					r98[i] = item
				}
				return r98, nil
			}(pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r97[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r97[k] = value
		}
		return r97, nil
	}(v.Meters)
	if err != nil {
		return r, err
	}
	r.firstCounter, err = loadflowCounter(g, v.FirstCounter)
	if err != nil {
		return r, err
	}
	r.counters, err = func(v99 []int) ([]*flowCounter, error) {
		if v99 == nil {
			return nil, nil
		}
		r99 := make([]*flowCounter, len(v99))
		for i := range v99 {
			item, err := loadflowCounter(g, v99[i])
			if err != nil {
				return r99, err
			}
			r99[i] = item
		}
		return r99, nil
	}(v.Counters)
	if err != nil {
		return r, err
	}
	r.octets, err = func() (uint64, error) { return v.Octets, nil }()
	if err != nil {
		return r, err
	}
	r.metadata, err = func(v100 [32]byte) ([32]byte, error) {
		var r100 [32]byte
		for i := range v100 {
			item, err := func() (byte, error) { return v100[i], nil }()
			if err != nil {
				return r100, err
			}
			r100[i] = item
		}
		return r100, nil
	}(v.Metadata)
	if err != nil {
		return r, err
	}
	r.registerB, err = func() (uint32, error) { return v.RegisterB, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveflowEvaluation(g *checkpointEncoder, v *flowEvaluation) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "flowEvaluation"})
	data, err := encodeflowEvaluation(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadflowEvaluation(g *checkpointDecoder, id int) (*flowEvaluation, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "flowEvaluation" {
		return nil, fmt.Errorf("invalid flowEvaluation checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*flowEvaluation)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(flowEvaluation)
	g.values[id] = v
	var data checkpointflowEvaluation
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeflowEvaluation(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointflowGroup struct {
	Start uint32 `json:"start"`
	End   uint32 `json:"end"`
	Mask  []byte `json:"mask"`
	Words []int  `json:"words"`
}

func encodeflowGroup(g *checkpointEncoder, v flowGroup) (checkpointflowGroup, error) {
	var r checkpointflowGroup
	var err error
	r.Start, err = func() (uint32, error) { return v.start, nil }()
	if err != nil {
		return r, err
	}
	r.End, err = func() (uint32, error) { return v.end, nil }()
	if err != nil {
		return r, err
	}
	r.Mask, err = func(v101 []byte) ([]byte, error) {
		if v101 == nil {
			return nil, nil
		}
		r101 := make([]byte, len(v101))
		for i := range v101 {
			item, err := func() (byte, error) { return v101[i], nil }()
			if err != nil {
				return r101, err
			}
			r101[i] = item
		}
		return r101, nil
	}(v.mask)
	if err != nil {
		return r, err
	}
	r.Words, err = func(v102 []int) ([]int, error) {
		if v102 == nil {
			return nil, nil
		}
		r102 := make([]int, len(v102))
		for i := range v102 {
			item, err := func() (int, error) { return v102[i], nil }()
			if err != nil {
				return r102, err
			}
			r102[i] = item
		}
		return r102, nil
	}(v.words)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeflowGroup(g *checkpointDecoder, v checkpointflowGroup) (flowGroup, error) {
	var r flowGroup
	var err error
	r.start, err = func() (uint32, error) { return v.Start, nil }()
	if err != nil {
		return r, err
	}
	r.end, err = func() (uint32, error) { return v.End, nil }()
	if err != nil {
		return r, err
	}
	r.mask, err = func(v103 []byte) ([]byte, error) {
		if v103 == nil {
			return nil, nil
		}
		r103 := make([]byte, len(v103))
		for i := range v103 {
			item, err := func() (byte, error) { return v103[i], nil }()
			if err != nil {
				return r103, err
			}
			r103[i] = item
		}
		return r103, nil
	}(v.Mask)
	if err != nil {
		return r, err
	}
	r.words, err = func(v104 []int) ([]int, error) {
		if v104 == nil {
			return nil, nil
		}
		r104 := make([]int, len(v104))
		for i := range v104 {
			item, err := func() (int, error) { return v104[i], nil }()
			if err != nil {
				return r104, err
			}
			r104[i] = item
		}
		return r104, nil
	}(v.Words)
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveflowGroup(g *checkpointEncoder, v *flowGroup) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "flowGroup"})
	data, err := encodeflowGroup(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadflowGroup(g *checkpointDecoder, id int) (*flowGroup, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "flowGroup" {
		return nil, fmt.Errorf("invalid flowGroup checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*flowGroup)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(flowGroup)
	g.values[id] = v
	var data checkpointflowGroup
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeflowGroup(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointflowKey struct {
	Protocol      byte     `json:"protocol"`
	SourceAddr    [16]byte `json:"sourceAddr"`
	DestAddr      [16]byte `json:"destAddr"`
	SourcePort    uint16   `json:"sourcePort"`
	DestPort      uint16   `json:"destPort"`
	EtherFallback [14]byte `json:"etherFallback"`
}

func encodeflowKey(g *checkpointEncoder, v flowKey) (checkpointflowKey, error) {
	var r checkpointflowKey
	var err error
	r.Protocol, err = func() (byte, error) { return v.protocol, nil }()
	if err != nil {
		return r, err
	}
	r.SourceAddr, err = func(v105 [16]byte) ([16]byte, error) {
		var r105 [16]byte
		for i := range v105 {
			item, err := func() (byte, error) { return v105[i], nil }()
			if err != nil {
				return r105, err
			}
			r105[i] = item
		}
		return r105, nil
	}(v.sourceAddr)
	if err != nil {
		return r, err
	}
	r.DestAddr, err = func(v106 [16]byte) ([16]byte, error) {
		var r106 [16]byte
		for i := range v106 {
			item, err := func() (byte, error) { return v106[i], nil }()
			if err != nil {
				return r106, err
			}
			r106[i] = item
		}
		return r106, nil
	}(v.destAddr)
	if err != nil {
		return r, err
	}
	r.SourcePort, err = func() (uint16, error) { return v.sourcePort, nil }()
	if err != nil {
		return r, err
	}
	r.DestPort, err = func() (uint16, error) { return v.destPort, nil }()
	if err != nil {
		return r, err
	}
	r.EtherFallback, err = func(v107 [14]byte) ([14]byte, error) {
		var r107 [14]byte
		for i := range v107 {
			item, err := func() (byte, error) { return v107[i], nil }()
			if err != nil {
				return r107, err
			}
			r107[i] = item
		}
		return r107, nil
	}(v.etherFallback)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeflowKey(g *checkpointDecoder, v checkpointflowKey) (flowKey, error) {
	var r flowKey
	var err error
	r.protocol, err = func() (byte, error) { return v.Protocol, nil }()
	if err != nil {
		return r, err
	}
	r.sourceAddr, err = func(v108 [16]byte) ([16]byte, error) {
		var r108 [16]byte
		for i := range v108 {
			item, err := func() (byte, error) { return v108[i], nil }()
			if err != nil {
				return r108, err
			}
			r108[i] = item
		}
		return r108, nil
	}(v.SourceAddr)
	if err != nil {
		return r, err
	}
	r.destAddr, err = func(v109 [16]byte) ([16]byte, error) {
		var r109 [16]byte
		for i := range v109 {
			item, err := func() (byte, error) { return v109[i], nil }()
			if err != nil {
				return r109, err
			}
			r109[i] = item
		}
		return r109, nil
	}(v.DestAddr)
	if err != nil {
		return r, err
	}
	r.sourcePort, err = func() (uint16, error) { return v.SourcePort, nil }()
	if err != nil {
		return r, err
	}
	r.destPort, err = func() (uint16, error) { return v.DestPort, nil }()
	if err != nil {
		return r, err
	}
	r.etherFallback, err = func(v110 [14]byte) ([14]byte, error) {
		var r110 [14]byte
		for i := range v110 {
			item, err := func() (byte, error) { return v110[i], nil }()
			if err != nil {
				return r110, err
			}
			r110[i] = item
		}
		return r110, nil
	}(v.EtherFallback)
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveflowKey(g *checkpointEncoder, v *flowKey) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "flowKey"})
	data, err := encodeflowKey(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadflowKey(g *checkpointDecoder, id int) (*flowKey, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "flowKey" {
		return nil, fmt.Errorf("invalid flowKey checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*flowKey)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(flowKey)
	g.values[id] = v
	var data checkpointflowKey
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeflowKey(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointflowPacket struct {
	FdbRX       bool   `json:"fdbRX"`
	Budget      *int   `json:"budget"`
	FlowTag     uint32 `json:"flowTag"`
	RegisterB   uint32 `json:"registerB"`
	RegisterA   uint32 `json:"registerA"`
	Frame       []byte `json:"frame"`
	Owned       bool   `json:"owned"`
	Parsed      bool   `json:"parsed"`
	EtherTypeAt int    `json:"etherTypeAt"`
}

func encodeflowPacket(g *checkpointEncoder, v flowPacket) (checkpointflowPacket, error) {
	var r checkpointflowPacket
	var err error
	r.FdbRX, err = func() (bool, error) { return v.fdbRX, nil }()
	if err != nil {
		return r, err
	}
	r.Budget, err = func(v111 *int) (*int, error) {
		if v111 == nil {
			return nil, nil
		}
		item, err := func() (int, error) { return *v111, nil }()
		if err != nil {
			return nil, err
		}
		return &item, nil
	}(v.budget)
	if err != nil {
		return r, err
	}
	r.FlowTag, err = func() (uint32, error) { return v.flowTag, nil }()
	if err != nil {
		return r, err
	}
	r.RegisterB, err = func() (uint32, error) { return v.registerB, nil }()
	if err != nil {
		return r, err
	}
	r.RegisterA, err = func() (uint32, error) { return v.registerA, nil }()
	if err != nil {
		return r, err
	}
	r.Frame, err = func(v112 []byte) ([]byte, error) {
		if v112 == nil {
			return nil, nil
		}
		r112 := make([]byte, len(v112))
		for i := range v112 {
			item, err := func() (byte, error) { return v112[i], nil }()
			if err != nil {
				return r112, err
			}
			r112[i] = item
		}
		return r112, nil
	}(v.frame)
	if err != nil {
		return r, err
	}
	r.Owned, err = func() (bool, error) { return v.owned, nil }()
	if err != nil {
		return r, err
	}
	r.Parsed, err = func() (bool, error) { return v.parsed, nil }()
	if err != nil {
		return r, err
	}
	r.EtherTypeAt, err = func() (int, error) { return v.etherTypeAt, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeflowPacket(g *checkpointDecoder, v checkpointflowPacket) (flowPacket, error) {
	var r flowPacket
	var err error
	r.fdbRX, err = func() (bool, error) { return v.FdbRX, nil }()
	if err != nil {
		return r, err
	}
	r.budget, err = func(v113 *int) (*int, error) {
		if v113 == nil {
			return nil, nil
		}
		item, err := func() (int, error) { return *v113, nil }()
		if err != nil {
			return nil, err
		}
		return &item, nil
	}(v.Budget)
	if err != nil {
		return r, err
	}
	r.flowTag, err = func() (uint32, error) { return v.FlowTag, nil }()
	if err != nil {
		return r, err
	}
	r.registerB, err = func() (uint32, error) { return v.RegisterB, nil }()
	if err != nil {
		return r, err
	}
	r.registerA, err = func() (uint32, error) { return v.RegisterA, nil }()
	if err != nil {
		return r, err
	}
	r.frame, err = func(v114 []byte) ([]byte, error) {
		if v114 == nil {
			return nil, nil
		}
		r114 := make([]byte, len(v114))
		for i := range v114 {
			item, err := func() (byte, error) { return v114[i], nil }()
			if err != nil {
				return r114, err
			}
			r114[i] = item
		}
		return r114, nil
	}(v.Frame)
	if err != nil {
		return r, err
	}
	r.owned, err = func() (bool, error) { return v.Owned, nil }()
	if err != nil {
		return r, err
	}
	r.parsed, err = func() (bool, error) { return v.Parsed, nil }()
	if err != nil {
		return r, err
	}
	r.etherTypeAt, err = func() (int, error) { return v.EtherTypeAt, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveflowPacket(g *checkpointEncoder, v *flowPacket) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "flowPacket"})
	data, err := encodeflowPacket(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadflowPacket(g *checkpointDecoder, id int) (*flowPacket, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "flowPacket" {
		return nil, fmt.Errorf("invalid flowPacket checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*flowPacket)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(flowPacket)
	g.values[id] = v
	var data checkpointflowPacket
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeflowPacket(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointflowTable struct {
	EgressRoot bool      `json:"egressRoot"`
	Rtc        bool      `json:"rtc"`
	Rtcs       [2]uint32 `json:"rtcs"`
	Owner      uint16    `json:"owner"`
	Kind       byte      `json:"kind"`
	Vport      uint16    `json:"vport"`
	Context    []byte    `json:"context"`
	Groups     []struct {
		Key   uint32
		Value int
	} `json:"groups"`
	Entries []struct {
		Key   uint32
		Value int
	} `json:"entries"`
	Indices []uint32 `json:"indices"`
}

func encodeflowTable(g *checkpointEncoder, v flowTable) (checkpointflowTable, error) {
	var r checkpointflowTable
	var err error
	r.EgressRoot, err = func() (bool, error) { return v.egressRoot, nil }()
	if err != nil {
		return r, err
	}
	r.Rtc, err = func() (bool, error) { return v.rtc, nil }()
	if err != nil {
		return r, err
	}
	r.Rtcs, err = func(v115 [2]uint32) ([2]uint32, error) {
		var r115 [2]uint32
		for i := range v115 {
			item, err := func() (uint32, error) { return v115[i], nil }()
			if err != nil {
				return r115, err
			}
			r115[i] = item
		}
		return r115, nil
	}(v.rtcs)
	if err != nil {
		return r, err
	}
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Kind, err = func() (byte, error) { return v.kind, nil }()
	if err != nil {
		return r, err
	}
	r.Vport, err = func() (uint16, error) { return v.vport, nil }()
	if err != nil {
		return r, err
	}
	r.Context, err = func(v116 []byte) ([]byte, error) {
		if v116 == nil {
			return nil, nil
		}
		r116 := make([]byte, len(v116))
		for i := range v116 {
			item, err := func() (byte, error) { return v116[i], nil }()
			if err != nil {
				return r116, err
			}
			r116[i] = item
		}
		return r116, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.Groups, err = func(v117 map[uint32]*flowGroup) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v117 == nil {
			return nil, nil
		}
		r117 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v117))
		for key, value := range v117 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveflowGroup(g, value)
			if err != nil {
				return nil, err
			}
			r117 = append(r117, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r117, nil
	}(v.groups)
	if err != nil {
		return r, err
	}
	r.Entries, err = func(v118 map[uint32]*flowEntry) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v118 == nil {
			return nil, nil
		}
		r118 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v118))
		for key, value := range v118 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveflowEntry(g, value)
			if err != nil {
				return nil, err
			}
			r118 = append(r118, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r118, nil
	}(v.entries)
	if err != nil {
		return r, err
	}
	r.Indices, err = func(v119 []uint32) ([]uint32, error) {
		if v119 == nil {
			return nil, nil
		}
		r119 := make([]uint32, len(v119))
		for i := range v119 {
			item, err := func() (uint32, error) { return v119[i], nil }()
			if err != nil {
				return r119, err
			}
			r119[i] = item
		}
		return r119, nil
	}(v.indices)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeflowTable(g *checkpointDecoder, v checkpointflowTable) (flowTable, error) {
	var r flowTable
	var err error
	r.egressRoot, err = func() (bool, error) { return v.EgressRoot, nil }()
	if err != nil {
		return r, err
	}
	r.rtc, err = func() (bool, error) { return v.Rtc, nil }()
	if err != nil {
		return r, err
	}
	r.rtcs, err = func(v120 [2]uint32) ([2]uint32, error) {
		var r120 [2]uint32
		for i := range v120 {
			item, err := func() (uint32, error) { return v120[i], nil }()
			if err != nil {
				return r120, err
			}
			r120[i] = item
		}
		return r120, nil
	}(v.Rtcs)
	if err != nil {
		return r, err
	}
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.kind, err = func() (byte, error) { return v.Kind, nil }()
	if err != nil {
		return r, err
	}
	r.vport, err = func() (uint16, error) { return v.Vport, nil }()
	if err != nil {
		return r, err
	}
	r.context, err = func(v121 []byte) ([]byte, error) {
		if v121 == nil {
			return nil, nil
		}
		r121 := make([]byte, len(v121))
		for i := range v121 {
			item, err := func() (byte, error) { return v121[i], nil }()
			if err != nil {
				return r121, err
			}
			r121[i] = item
		}
		return r121, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.groups, err = func(v122 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*flowGroup, error) {
		if v122 == nil {
			return nil, nil
		}
		r122 := make(map[uint32]*flowGroup, len(v122))
		for _, pair := range v122 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadflowGroup(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r122[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r122[k] = value
		}
		return r122, nil
	}(v.Groups)
	if err != nil {
		return r, err
	}
	r.entries, err = func(v123 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*flowEntry, error) {
		if v123 == nil {
			return nil, nil
		}
		r123 := make(map[uint32]*flowEntry, len(v123))
		for _, pair := range v123 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadflowEntry(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r123[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r123[k] = value
		}
		return r123, nil
	}(v.Entries)
	if err != nil {
		return r, err
	}
	r.indices, err = func(v124 []uint32) ([]uint32, error) {
		if v124 == nil {
			return nil, nil
		}
		r124 := make([]uint32, len(v124))
		for i := range v124 {
			item, err := func() (uint32, error) { return v124[i], nil }()
			if err != nil {
				return r124, err
			}
			r124[i] = item
		}
		return r124, nil
	}(v.Indices)
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveflowTable(g *checkpointEncoder, v *flowTable) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "flowTable"})
	data, err := encodeflowTable(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadflowTable(g *checkpointDecoder, id int) (*flowTable, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "flowTable" {
		return nil, fmt.Errorf("invalid flowTable checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*flowTable)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(flowTable)
	g.values[id] = v
	var data checkpointflowTable
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeflowTable(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointhairpinPacket struct {
	FlowTag   uint32    `json:"flowTag"`
	Frame     []byte    `json:"frame"`
	Match     [512]byte `json:"match"`
	RegisterB uint32    `json:"registerB"`
	Hops      byte      `json:"hops"`
}

func encodehairpinPacket(g *checkpointEncoder, v hairpinPacket) (checkpointhairpinPacket, error) {
	var r checkpointhairpinPacket
	var err error
	r.FlowTag, err = func() (uint32, error) { return v.flowTag, nil }()
	if err != nil {
		return r, err
	}
	r.Frame, err = func(v125 []byte) ([]byte, error) {
		if v125 == nil {
			return nil, nil
		}
		r125 := make([]byte, len(v125))
		for i := range v125 {
			item, err := func() (byte, error) { return v125[i], nil }()
			if err != nil {
				return r125, err
			}
			r125[i] = item
		}
		return r125, nil
	}(v.frame)
	if err != nil {
		return r, err
	}
	r.Match, err = func(v126 [512]byte) ([512]byte, error) {
		var r126 [512]byte
		for i := range v126 {
			item, err := func() (byte, error) { return v126[i], nil }()
			if err != nil {
				return r126, err
			}
			r126[i] = item
		}
		return r126, nil
	}(v.match)
	if err != nil {
		return r, err
	}
	r.RegisterB, err = func() (uint32, error) { return v.registerB, nil }()
	if err != nil {
		return r, err
	}
	r.Hops, err = func() (byte, error) { return v.hops, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodehairpinPacket(g *checkpointDecoder, v checkpointhairpinPacket) (hairpinPacket, error) {
	var r hairpinPacket
	var err error
	r.flowTag, err = func() (uint32, error) { return v.FlowTag, nil }()
	if err != nil {
		return r, err
	}
	r.frame, err = func(v127 []byte) ([]byte, error) {
		if v127 == nil {
			return nil, nil
		}
		r127 := make([]byte, len(v127))
		for i := range v127 {
			item, err := func() (byte, error) { return v127[i], nil }()
			if err != nil {
				return r127, err
			}
			r127[i] = item
		}
		return r127, nil
	}(v.Frame)
	if err != nil {
		return r, err
	}
	r.match, err = func(v128 [512]byte) ([512]byte, error) {
		var r128 [512]byte
		for i := range v128 {
			item, err := func() (byte, error) { return v128[i], nil }()
			if err != nil {
				return r128, err
			}
			r128[i] = item
		}
		return r128, nil
	}(v.Match)
	if err != nil {
		return r, err
	}
	r.registerB, err = func() (uint32, error) { return v.RegisterB, nil }()
	if err != nil {
		return r, err
	}
	r.hops, err = func() (byte, error) { return v.Hops, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savehairpinPacket(g *checkpointEncoder, v *hairpinPacket) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "hairpinPacket"})
	data, err := encodehairpinPacket(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadhairpinPacket(g *checkpointDecoder, id int) (*hairpinPacket, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "hairpinPacket" {
		return nil, fmt.Errorf("invalid hairpinPacket checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*hairpinPacket)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(hairpinPacket)
	g.values[id] = v
	var data checkpointhairpinPacket
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodehairpinPacket(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointheaderInsertEdit struct {
	Argument int    `json:"argument"`
	Offset   uint32 `json:"offset"`
}

func encodeheaderInsertEdit(g *checkpointEncoder, v headerInsertEdit) (checkpointheaderInsertEdit, error) {
	var r checkpointheaderInsertEdit
	var err error
	r.Argument, err = savehwsLeaf(g, v.argument)
	if err != nil {
		return r, err
	}
	r.Offset, err = func() (uint32, error) { return v.offset, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeheaderInsertEdit(g *checkpointDecoder, v checkpointheaderInsertEdit) (headerInsertEdit, error) {
	var r headerInsertEdit
	var err error
	r.argument, err = loadhwsLeaf(g, v.Argument)
	if err != nil {
		return r, err
	}
	r.offset, err = func() (uint32, error) { return v.Offset, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveheaderInsertEdit(g *checkpointEncoder, v *headerInsertEdit) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "headerInsertEdit"})
	data, err := encodeheaderInsertEdit(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadheaderInsertEdit(g *checkpointDecoder, id int) (*headerInsertEdit, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "headerInsertEdit" {
		return nil, fmt.Errorf("invalid headerInsertEdit checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*headerInsertEdit)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(headerInsertEdit)
	g.values[id] = v
	var data checkpointheaderInsertEdit
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeheaderInsertEdit(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointhostFunctions struct {
	Total    uint16             `json:"total"`
	Count    uint16             `json:"count"`
	Reported uint16             `json:"reported"`
	Desired  uint16             `json:"desired"`
	Barrier  bool               `json:"barrier"`
	Ports    [MaxVFs + 1]int    `json:"ports"`
	Policy   [MaxVFs + 1]uint32 `json:"policy"`
	Gate     bool               `json:"gate"`
	Trusted  bool               `json:"trusted"`
}

func encodehostFunctions(g *checkpointEncoder, v hostFunctions) (checkpointhostFunctions, error) {
	var r checkpointhostFunctions
	var err error
	r.Total, err = func() (uint16, error) { return v.total, nil }()
	if err != nil {
		return r, err
	}
	r.Count, err = func() (uint16, error) { return v.count, nil }()
	if err != nil {
		return r, err
	}
	r.Reported, err = func() (uint16, error) { return v.reported, nil }()
	if err != nil {
		return r, err
	}
	r.Desired, err = func() (uint16, error) { return v.desired, nil }()
	if err != nil {
		return r, err
	}
	r.Barrier, err = func() (bool, error) { return v.barrier, nil }()
	if err != nil {
		return r, err
	}
	r.Ports, err = func(v129 [MaxVFs + 1]*Model) ([MaxVFs + 1]int, error) {
		var r129 [MaxVFs + 1]int
		for i := range v129 {
			item, err := saveModel(g, v129[i])
			if err != nil {
				return r129, err
			}
			r129[i] = item
		}
		return r129, nil
	}(v.ports)
	if err != nil {
		return r, err
	}
	r.Policy, err = func(v130 [MaxVFs + 1]uint32) ([MaxVFs + 1]uint32, error) {
		var r130 [MaxVFs + 1]uint32
		for i := range v130 {
			item, err := func() (uint32, error) { return v130[i], nil }()
			if err != nil {
				return r130, err
			}
			r130[i] = item
		}
		return r130, nil
	}(v.policy)
	if err != nil {
		return r, err
	}
	r.Gate, err = func() (bool, error) { return v.gate, nil }()
	if err != nil {
		return r, err
	}
	r.Trusted, err = func() (bool, error) { return v.trusted, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodehostFunctions(g *checkpointDecoder, v checkpointhostFunctions) (hostFunctions, error) {
	var r hostFunctions
	var err error
	r.total, err = func() (uint16, error) { return v.Total, nil }()
	if err != nil {
		return r, err
	}
	r.count, err = func() (uint16, error) { return v.Count, nil }()
	if err != nil {
		return r, err
	}
	r.reported, err = func() (uint16, error) { return v.Reported, nil }()
	if err != nil {
		return r, err
	}
	r.desired, err = func() (uint16, error) { return v.Desired, nil }()
	if err != nil {
		return r, err
	}
	r.barrier, err = func() (bool, error) { return v.Barrier, nil }()
	if err != nil {
		return r, err
	}
	r.ports, err = func(v131 [MaxVFs + 1]int) ([MaxVFs + 1]*Model, error) {
		var r131 [MaxVFs + 1]*Model
		for i := range v131 {
			item, err := loadModel(g, v131[i])
			if err != nil {
				return r131, err
			}
			r131[i] = item
		}
		return r131, nil
	}(v.Ports)
	if err != nil {
		return r, err
	}
	r.policy, err = func(v132 [MaxVFs + 1]uint32) ([MaxVFs + 1]uint32, error) {
		var r132 [MaxVFs + 1]uint32
		for i := range v132 {
			item, err := func() (uint32, error) { return v132[i], nil }()
			if err != nil {
				return r132, err
			}
			r132[i] = item
		}
		return r132, nil
	}(v.Policy)
	if err != nil {
		return r, err
	}
	r.gate, err = func() (bool, error) { return v.Gate, nil }()
	if err != nil {
		return r, err
	}
	r.trusted, err = func() (bool, error) { return v.Trusted, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savehostFunctions(g *checkpointEncoder, v *hostFunctions) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "hostFunctions"})
	data, err := encodehostFunctions(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadhostFunctions(g *checkpointDecoder, id int) (*hostFunctions, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "hostFunctions" {
		return nil, fmt.Errorf("invalid hostFunctions checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*hostFunctions)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(hostFunctions)
	g.values[id] = v
	var data checkpointhostFunctions
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodehostFunctions(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointhwsEntry struct {
	Rtc     int                 `json:"rtc"`
	RtcID   uint32              `json:"rtcID"`
	Slot    uint32              `json:"slot"`
	Stc     int                 `json:"stc"`
	Offsets [5]uint32           `json:"offsets"`
	Used    uint8               `json:"used"`
	Flow    checkpointflowEntry `json:"flow"`
}

func encodehwsEntry(g *checkpointEncoder, v hwsEntry) (checkpointhwsEntry, error) {
	var r checkpointhwsEntry
	var err error
	r.Rtc, err = savehwsLeaf(g, v.rtc)
	if err != nil {
		return r, err
	}
	r.RtcID, err = func() (uint32, error) { return v.rtcID, nil }()
	if err != nil {
		return r, err
	}
	r.Slot, err = func() (uint32, error) { return v.slot, nil }()
	if err != nil {
		return r, err
	}
	r.Stc, err = savehwsLeaf(g, v.stc)
	if err != nil {
		return r, err
	}
	r.Offsets, err = func(v133 [5]uint32) ([5]uint32, error) {
		var r133 [5]uint32
		for i := range v133 {
			item, err := func() (uint32, error) { return v133[i], nil }()
			if err != nil {
				return r133, err
			}
			r133[i] = item
		}
		return r133, nil
	}(v.offsets)
	if err != nil {
		return r, err
	}
	r.Used, err = func() (uint8, error) { return v.used, nil }()
	if err != nil {
		return r, err
	}
	r.Flow, err = encodeflowEntry(g, v.flow)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodehwsEntry(g *checkpointDecoder, v checkpointhwsEntry) (hwsEntry, error) {
	var r hwsEntry
	var err error
	r.rtc, err = loadhwsLeaf(g, v.Rtc)
	if err != nil {
		return r, err
	}
	r.rtcID, err = func() (uint32, error) { return v.RtcID, nil }()
	if err != nil {
		return r, err
	}
	r.slot, err = func() (uint32, error) { return v.Slot, nil }()
	if err != nil {
		return r, err
	}
	r.stc, err = loadhwsLeaf(g, v.Stc)
	if err != nil {
		return r, err
	}
	r.offsets, err = func(v134 [5]uint32) ([5]uint32, error) {
		var r134 [5]uint32
		for i := range v134 {
			item, err := func() (uint32, error) { return v134[i], nil }()
			if err != nil {
				return r134, err
			}
			r134[i] = item
		}
		return r134, nil
	}(v.Offsets)
	if err != nil {
		return r, err
	}
	r.used, err = func() (uint8, error) { return v.Used, nil }()
	if err != nil {
		return r, err
	}
	r.flow, err = decodeflowEntry(g, v.Flow)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savehwsEntry(g *checkpointEncoder, v *hwsEntry) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "hwsEntry"})
	data, err := encodehwsEntry(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadhwsEntry(g *checkpointDecoder, id int) (*hwsEntry, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "hwsEntry" {
		return nil, fmt.Errorf("invalid hwsEntry checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*hwsEntry)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(hwsEntry)
	g.values[id] = v
	var data checkpointhwsEntry
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodehwsEntry(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointhwsLeaf struct {
	Owner   uint16    `json:"owner"`
	Count   uint32    `json:"count"`
	Context [128]byte `json:"context"`
	ArgData []byte    `json:"argData"`
	Pattern [][8]byte `json:"pattern"`
	Actions []struct {
		Key   uint32
		Value [128]byte
	} `json:"actions"`
	Entries []struct {
		Key   [44]byte
		Value int
	} `json:"entries"`
	Indexed []struct {
		Key   uint32
		Value int
	} `json:"indexed"`
	Slots []struct {
		Key   uint32
		Value int
	} `json:"slots"`
}

func encodehwsLeaf(g *checkpointEncoder, v hwsLeaf) (checkpointhwsLeaf, error) {
	var r checkpointhwsLeaf
	var err error
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Count, err = func() (uint32, error) { return v.count, nil }()
	if err != nil {
		return r, err
	}
	r.Context, err = func(v135 [128]byte) ([128]byte, error) {
		var r135 [128]byte
		for i := range v135 {
			item, err := func() (byte, error) { return v135[i], nil }()
			if err != nil {
				return r135, err
			}
			r135[i] = item
		}
		return r135, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.ArgData, err = func(v136 []byte) ([]byte, error) {
		if v136 == nil {
			return nil, nil
		}
		r136 := make([]byte, len(v136))
		for i := range v136 {
			item, err := func() (byte, error) { return v136[i], nil }()
			if err != nil {
				return r136, err
			}
			r136[i] = item
		}
		return r136, nil
	}(v.argData)
	if err != nil {
		return r, err
	}
	r.Pattern, err = func(v137 [][8]byte) ([][8]byte, error) {
		if v137 == nil {
			return nil, nil
		}
		r137 := make([][8]byte, len(v137))
		for i := range v137 {
			item, err := func(v138 [8]byte) ([8]byte, error) {
				var r138 [8]byte
				for i := range v138 {
					item, err := func() (byte, error) { return v138[i], nil }()
					if err != nil {
						return r138, err
					}
					r138[i] = item
				}
				return r138, nil
			}(v137[i])
			if err != nil {
				return r137, err
			}
			r137[i] = item
		}
		return r137, nil
	}(v.pattern)
	if err != nil {
		return r, err
	}
	r.Actions, err = func(v139 map[uint32][128]byte) ([]struct {
		Key   uint32
		Value [128]byte
	}, error) {
		if v139 == nil {
			return nil, nil
		}
		r139 := make([]struct {
			Key   uint32
			Value [128]byte
		}, 0, len(v139))
		for key, value := range v139 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func(v140 [128]byte) ([128]byte, error) {
				var r140 [128]byte
				for i := range v140 {
					item, err := func() (byte, error) { return v140[i], nil }()
					if err != nil {
						return r140, err
					}
					r140[i] = item
				}
				return r140, nil
			}(value)
			if err != nil {
				return nil, err
			}
			r139 = append(r139, struct {
				Key   uint32
				Value [128]byte
			}{k, val})
		}
		return r139, nil
	}(v.actions)
	if err != nil {
		return r, err
	}
	r.Entries, err = func(v141 map[[44]byte]*hwsEntry) ([]struct {
		Key   [44]byte
		Value int
	}, error) {
		if v141 == nil {
			return nil, nil
		}
		r141 := make([]struct {
			Key   [44]byte
			Value int
		}, 0, len(v141))
		for key, value := range v141 {
			k, err := func(v142 [44]byte) ([44]byte, error) {
				var r142 [44]byte
				for i := range v142 {
					item, err := func() (byte, error) { return v142[i], nil }()
					if err != nil {
						return r142, err
					}
					r142[i] = item
				}
				return r142, nil
			}(key)
			if err != nil {
				return nil, err
			}
			val, err := savehwsEntry(g, value)
			if err != nil {
				return nil, err
			}
			r141 = append(r141, struct {
				Key   [44]byte
				Value int
			}{k, val})
		}
		return r141, nil
	}(v.entries)
	if err != nil {
		return r, err
	}
	r.Indexed, err = func(v143 map[uint32]*hwsEntry) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v143 == nil {
			return nil, nil
		}
		r143 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v143))
		for key, value := range v143 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savehwsEntry(g, value)
			if err != nil {
				return nil, err
			}
			r143 = append(r143, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r143, nil
	}(v.indexed)
	if err != nil {
		return r, err
	}
	r.Slots, err = func(v144 map[uint32]*hwsEntry) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v144 == nil {
			return nil, nil
		}
		r144 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v144))
		for key, value := range v144 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savehwsEntry(g, value)
			if err != nil {
				return nil, err
			}
			r144 = append(r144, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r144, nil
	}(v.slots)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodehwsLeaf(g *checkpointDecoder, v checkpointhwsLeaf) (hwsLeaf, error) {
	var r hwsLeaf
	var err error
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.count, err = func() (uint32, error) { return v.Count, nil }()
	if err != nil {
		return r, err
	}
	r.context, err = func(v145 [128]byte) ([128]byte, error) {
		var r145 [128]byte
		for i := range v145 {
			item, err := func() (byte, error) { return v145[i], nil }()
			if err != nil {
				return r145, err
			}
			r145[i] = item
		}
		return r145, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.argData, err = func(v146 []byte) ([]byte, error) {
		if v146 == nil {
			return nil, nil
		}
		r146 := make([]byte, len(v146))
		for i := range v146 {
			item, err := func() (byte, error) { return v146[i], nil }()
			if err != nil {
				return r146, err
			}
			r146[i] = item
		}
		return r146, nil
	}(v.ArgData)
	if err != nil {
		return r, err
	}
	r.pattern, err = func(v147 [][8]byte) ([][8]byte, error) {
		if v147 == nil {
			return nil, nil
		}
		r147 := make([][8]byte, len(v147))
		for i := range v147 {
			item, err := func(v148 [8]byte) ([8]byte, error) {
				var r148 [8]byte
				for i := range v148 {
					item, err := func() (byte, error) { return v148[i], nil }()
					if err != nil {
						return r148, err
					}
					r148[i] = item
				}
				return r148, nil
			}(v147[i])
			if err != nil {
				return r147, err
			}
			r147[i] = item
		}
		return r147, nil
	}(v.Pattern)
	if err != nil {
		return r, err
	}
	r.actions, err = func(v149 []struct {
		Key   uint32
		Value [128]byte
	}) (map[uint32][128]byte, error) {
		if v149 == nil {
			return nil, nil
		}
		r149 := make(map[uint32][128]byte, len(v149))
		for _, pair := range v149 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func(v150 [128]byte) ([128]byte, error) {
				var r150 [128]byte
				for i := range v150 {
					item, err := func() (byte, error) { return v150[i], nil }()
					if err != nil {
						return r150, err
					}
					r150[i] = item
				}
				return r150, nil
			}(pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r149[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r149[k] = value
		}
		return r149, nil
	}(v.Actions)
	if err != nil {
		return r, err
	}
	r.entries, err = func(v151 []struct {
		Key   [44]byte
		Value int
	}) (map[[44]byte]*hwsEntry, error) {
		if v151 == nil {
			return nil, nil
		}
		r151 := make(map[[44]byte]*hwsEntry, len(v151))
		for _, pair := range v151 {
			k, err := func(v152 [44]byte) ([44]byte, error) {
				var r152 [44]byte
				for i := range v152 {
					item, err := func() (byte, error) { return v152[i], nil }()
					if err != nil {
						return r152, err
					}
					r152[i] = item
				}
				return r152, nil
			}(pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := loadhwsEntry(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r151[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r151[k] = value
		}
		return r151, nil
	}(v.Entries)
	if err != nil {
		return r, err
	}
	r.indexed, err = func(v153 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*hwsEntry, error) {
		if v153 == nil {
			return nil, nil
		}
		r153 := make(map[uint32]*hwsEntry, len(v153))
		for _, pair := range v153 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadhwsEntry(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r153[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r153[k] = value
		}
		return r153, nil
	}(v.Indexed)
	if err != nil {
		return r, err
	}
	r.slots, err = func(v154 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*hwsEntry, error) {
		if v154 == nil {
			return nil, nil
		}
		r154 := make(map[uint32]*hwsEntry, len(v154))
		for _, pair := range v154 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadhwsEntry(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r154[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r154[k] = value
		}
		return r154, nil
	}(v.Slots)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savehwsLeaf(g *checkpointEncoder, v *hwsLeaf) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "hwsLeaf"})
	data, err := encodehwsLeaf(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadhwsLeaf(g *checkpointDecoder, id int) (*hwsLeaf, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "hwsLeaf" {
		return nil, fmt.Errorf("invalid hwsLeaf checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*hwsLeaf)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(hwsLeaf)
	g.values[id] = v
	var data checkpointhwsLeaf
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodehwsLeaf(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointmetadataSet struct {
	Mask           uint32 `json:"mask"`
	Value          uint32 `json:"value"`
	Dst            int    `json:"dst"`
	Src            int    `json:"src"`
	SrcShift       uint32 `json:"srcShift"`
	DstShift       uint32 `json:"dstShift"`
	Copy           bool   `json:"copy"`
	ToRegisterB    bool   `json:"toRegisterB"`
	FromRegisterA  bool   `json:"fromRegisterA"`
	FromHashResult bool   `json:"fromHashResult"`
}

func encodemetadataSet(g *checkpointEncoder, v metadataSet) (checkpointmetadataSet, error) {
	var r checkpointmetadataSet
	var err error
	r.Mask, err = func() (uint32, error) { return v.mask, nil }()
	if err != nil {
		return r, err
	}
	r.Value, err = func() (uint32, error) { return v.value, nil }()
	if err != nil {
		return r, err
	}
	r.Dst, err = func() (int, error) { return v.dst, nil }()
	if err != nil {
		return r, err
	}
	r.Src, err = func() (int, error) { return v.src, nil }()
	if err != nil {
		return r, err
	}
	r.SrcShift, err = func() (uint32, error) { return v.srcShift, nil }()
	if err != nil {
		return r, err
	}
	r.DstShift, err = func() (uint32, error) { return v.dstShift, nil }()
	if err != nil {
		return r, err
	}
	r.Copy, err = func() (bool, error) { return v.copy, nil }()
	if err != nil {
		return r, err
	}
	r.ToRegisterB, err = func() (bool, error) { return v.toRegisterB, nil }()
	if err != nil {
		return r, err
	}
	r.FromRegisterA, err = func() (bool, error) { return v.fromRegisterA, nil }()
	if err != nil {
		return r, err
	}
	r.FromHashResult, err = func() (bool, error) { return v.fromHashResult, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodemetadataSet(g *checkpointDecoder, v checkpointmetadataSet) (metadataSet, error) {
	var r metadataSet
	var err error
	r.mask, err = func() (uint32, error) { return v.Mask, nil }()
	if err != nil {
		return r, err
	}
	r.value, err = func() (uint32, error) { return v.Value, nil }()
	if err != nil {
		return r, err
	}
	r.dst, err = func() (int, error) { return v.Dst, nil }()
	if err != nil {
		return r, err
	}
	r.src, err = func() (int, error) { return v.Src, nil }()
	if err != nil {
		return r, err
	}
	r.srcShift, err = func() (uint32, error) { return v.SrcShift, nil }()
	if err != nil {
		return r, err
	}
	r.dstShift, err = func() (uint32, error) { return v.DstShift, nil }()
	if err != nil {
		return r, err
	}
	r.copy, err = func() (bool, error) { return v.Copy, nil }()
	if err != nil {
		return r, err
	}
	r.toRegisterB, err = func() (bool, error) { return v.ToRegisterB, nil }()
	if err != nil {
		return r, err
	}
	r.fromRegisterA, err = func() (bool, error) { return v.FromRegisterA, nil }()
	if err != nil {
		return r, err
	}
	r.fromHashResult, err = func() (bool, error) { return v.FromHashResult, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savemetadataSet(g *checkpointEncoder, v *metadataSet) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "metadataSet"})
	data, err := encodemetadataSet(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadmetadataSet(g *checkpointDecoder, id int) (*metadataSet, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "metadataSet" {
		return nil, fmt.Errorf("invalid metadataSet checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*metadataSet)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(metadataSet)
	g.values[id] = v
	var data checkpointmetadataSet
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodemetadataSet(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointmeterAction struct {
	Id        uint32 `json:"id"`
	ColorMask uint32 `json:"colorMask"`
	Index     byte   `json:"index"`
	Register  byte   `json:"register"`
}

func encodemeterAction(g *checkpointEncoder, v meterAction) (checkpointmeterAction, error) {
	var r checkpointmeterAction
	var err error
	r.Id, err = func() (uint32, error) { return v.id, nil }()
	if err != nil {
		return r, err
	}
	r.ColorMask, err = func() (uint32, error) { return v.colorMask, nil }()
	if err != nil {
		return r, err
	}
	r.Index, err = func() (byte, error) { return v.index, nil }()
	if err != nil {
		return r, err
	}
	r.Register, err = func() (byte, error) { return v.register, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodemeterAction(g *checkpointDecoder, v checkpointmeterAction) (meterAction, error) {
	var r meterAction
	var err error
	r.id, err = func() (uint32, error) { return v.Id, nil }()
	if err != nil {
		return r, err
	}
	r.colorMask, err = func() (uint32, error) { return v.ColorMask, nil }()
	if err != nil {
		return r, err
	}
	r.index, err = func() (byte, error) { return v.Index, nil }()
	if err != nil {
		return r, err
	}
	r.register, err = func() (byte, error) { return v.Register, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savemeterAction(g *checkpointEncoder, v *meterAction) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "meterAction"})
	data, err := encodemeterAction(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadmeterAction(g *checkpointDecoder, id int) (*meterAction, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "meterAction" {
		return nil, fmt.Errorf("invalid meterAction checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*meterAction)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(meterAction)
	g.values[id] = v
	var data checkpointmeterAction
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodemeterAction(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointmeterCredit struct {
	Tokens  float64   `json:"tokens"`
	Updated time.Time `json:"updated"`
}

func encodemeterCredit(g *checkpointEncoder, v meterCredit) (checkpointmeterCredit, error) {
	var r checkpointmeterCredit
	var err error
	r.Tokens, err = func() (float64, error) { return v.tokens, nil }()
	if err != nil {
		return r, err
	}
	r.Updated, err = func() (time.Time, error) { return v.updated, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodemeterCredit(g *checkpointDecoder, v checkpointmeterCredit) (meterCredit, error) {
	var r meterCredit
	var err error
	r.tokens, err = func() (float64, error) { return v.Tokens, nil }()
	if err != nil {
		return r, err
	}
	r.updated, err = func() (time.Time, error) { return v.Updated, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savemeterCredit(g *checkpointEncoder, v *meterCredit) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "meterCredit"})
	data, err := encodemeterCredit(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadmeterCredit(g *checkpointDecoder, id int) (*meterCredit, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "meterCredit" {
		return nil, fmt.Errorf("invalid meterCredit checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*meterCredit)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(meterCredit)
	g.values[id] = v
	var data checkpointmeterCredit
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodemeterCredit(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointmeterObject struct {
	Owner  uint16                   `json:"owner"`
	Base   uint32                   `json:"base"`
	Count  uint32                   `json:"count"`
	Pd     uint32                   `json:"pd"`
	Credit [2]checkpointmeterCredit `json:"credit"`
	Data   [64]byte                 `json:"data"`
}

func encodemeterObject(g *checkpointEncoder, v *meterObject) (checkpointmeterObject, error) {
	var r checkpointmeterObject
	var err error
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Base, err = func() (uint32, error) { return v.base, nil }()
	if err != nil {
		return r, err
	}
	r.Count, err = func() (uint32, error) { return v.count, nil }()
	if err != nil {
		return r, err
	}
	r.Pd, err = func() (uint32, error) { return v.pd, nil }()
	if err != nil {
		return r, err
	}
	r.Credit, err = func(v155 [2]meterCredit) ([2]checkpointmeterCredit, error) {
		var r155 [2]checkpointmeterCredit
		for i := range v155 {
			item, err := encodemeterCredit(g, v155[i])
			if err != nil {
				return r155, err
			}
			r155[i] = item
		}
		return r155, nil
	}(v.credit)
	if err != nil {
		return r, err
	}
	r.Data, err = func(v156 [64]byte) ([64]byte, error) {
		var r156 [64]byte
		for i := range v156 {
			item, err := func() (byte, error) { return v156[i], nil }()
			if err != nil {
				return r156, err
			}
			r156[i] = item
		}
		return r156, nil
	}(v.data)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodemeterObject(g *checkpointDecoder, v checkpointmeterObject) (*meterObject, error) {
	r := new(meterObject)
	var err error
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.base, err = func() (uint32, error) { return v.Base, nil }()
	if err != nil {
		return r, err
	}
	r.count, err = func() (uint32, error) { return v.Count, nil }()
	if err != nil {
		return r, err
	}
	r.pd, err = func() (uint32, error) { return v.Pd, nil }()
	if err != nil {
		return r, err
	}
	r.credit, err = func(v157 [2]checkpointmeterCredit) ([2]meterCredit, error) {
		var r157 [2]meterCredit
		for i := range v157 {
			item, err := decodemeterCredit(g, v157[i])
			if err != nil {
				return r157, err
			}
			r157[i] = item
		}
		return r157, nil
	}(v.Credit)
	if err != nil {
		return r, err
	}
	r.data, err = func(v158 [64]byte) ([64]byte, error) {
		var r158 [64]byte
		for i := range v158 {
			item, err := func() (byte, error) { return v158[i], nil }()
			if err != nil {
				return r158, err
			}
			r158[i] = item
		}
		return r158, nil
	}(v.Data)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savemeterObject(g *checkpointEncoder, v *meterObject) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "meterObject"})
	data, err := encodemeterObject(g, v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadmeterObject(g *checkpointDecoder, id int) (*meterObject, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "meterObject" {
		return nil, fmt.Errorf("invalid meterObject checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*meterObject)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(meterObject)
	g.values[id] = v
	var data checkpointmeterObject
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodemeterObject(g, data)
	if err != nil {
		return nil, err
	}
	v.owner = value.owner
	v.base = value.base
	v.count = value.count
	v.pd = value.pd
	v.credit = value.credit
	v.data = value.data
	return v, nil
}

type checkpointmodifyHeader struct {
	Owner   uint16                  `json:"owner"`
	Kind    byte                    `json:"kind"`
	Actions []checkpointmetadataSet `json:"actions"`
}

func encodemodifyHeader(g *checkpointEncoder, v modifyHeader) (checkpointmodifyHeader, error) {
	var r checkpointmodifyHeader
	var err error
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Kind, err = func() (byte, error) { return v.kind, nil }()
	if err != nil {
		return r, err
	}
	r.Actions, err = func(v159 []metadataSet) ([]checkpointmetadataSet, error) {
		if v159 == nil {
			return nil, nil
		}
		r159 := make([]checkpointmetadataSet, len(v159))
		for i := range v159 {
			item, err := encodemetadataSet(g, v159[i])
			if err != nil {
				return r159, err
			}
			r159[i] = item
		}
		return r159, nil
	}(v.actions)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodemodifyHeader(g *checkpointDecoder, v checkpointmodifyHeader) (modifyHeader, error) {
	var r modifyHeader
	var err error
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.kind, err = func() (byte, error) { return v.Kind, nil }()
	if err != nil {
		return r, err
	}
	r.actions, err = func(v160 []checkpointmetadataSet) ([]metadataSet, error) {
		if v160 == nil {
			return nil, nil
		}
		r160 := make([]metadataSet, len(v160))
		for i := range v160 {
			item, err := decodemetadataSet(g, v160[i])
			if err != nil {
				return r160, err
			}
			r160[i] = item
		}
		return r160, nil
	}(v.Actions)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savemodifyHeader(g *checkpointEncoder, v *modifyHeader) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "modifyHeader"})
	data, err := encodemodifyHeader(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadmodifyHeader(g *checkpointDecoder, id int) (*modifyHeader, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "modifyHeader" {
		return nil, fmt.Errorf("invalid modifyHeader checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*modifyHeader)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(modifyHeader)
	g.values[id] = v
	var data checkpointmodifyHeader
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodemodifyHeader(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointnicObject struct {
	Hairpin           bool                      `json:"hairpin"`
	HairpinPackets    []checkpointhairpinPacket `json:"hairpinPackets"`
	HairpinBytes      int                       `json:"hairpinBytes"`
	QpState           byte                      `json:"qpState"`
	RegistrationOnly  bool                      `json:"registrationOnly"`
	ReservedReceiveCQ uint32                    `json:"reservedReceiveCQ"`
	ReservedReceive   checkpointresourceKey     `json:"reservedReceive"`
	ReservedPD        uint32                    `json:"reservedPD"`
	ReservedCQ        uint32                    `json:"reservedCQ"`
	ReservedXRCD      uint32                    `json:"reservedXRCD"`
	Umem              uint32                    `json:"umem"`
	DoorbellUMEM      uint32                    `json:"doorbellUMEM"`
	NonWire           bool                      `json:"nonWire"`
	Doorbell          uint64                    `json:"doorbell"`
	QueueMemory       uint32                    `json:"queueMemory"`
	DoorbellMemory    uint32                    `json:"doorbellMemory"`
	Owner             uint16                    `json:"owner"`
	Context           []byte                    `json:"context"`
	Ring              checkpointdmaRing         `json:"ring"`
	Consumer          uint32                    `json:"consumer"`
	Pending           [][]byte                  `json:"pending"`
	PendingTX         []int                     `json:"pendingTX"`
	Sent              int                       `json:"sent"`
	Wait              waitReason                `json:"wait"`
}

func encodenicObject(g *checkpointEncoder, v nicObject) (checkpointnicObject, error) {
	var r checkpointnicObject
	var err error
	r.Hairpin, err = func() (bool, error) { return v.hairpin, nil }()
	if err != nil {
		return r, err
	}
	r.HairpinPackets, err = func(v161 []hairpinPacket) ([]checkpointhairpinPacket, error) {
		if v161 == nil {
			return nil, nil
		}
		r161 := make([]checkpointhairpinPacket, len(v161))
		for i := range v161 {
			item, err := encodehairpinPacket(g, v161[i])
			if err != nil {
				return r161, err
			}
			r161[i] = item
		}
		return r161, nil
	}(v.hairpinPackets)
	if err != nil {
		return r, err
	}
	r.HairpinBytes, err = func() (int, error) { return v.hairpinBytes, nil }()
	if err != nil {
		return r, err
	}
	r.QpState, err = func() (byte, error) { return v.qpState, nil }()
	if err != nil {
		return r, err
	}
	r.RegistrationOnly, err = func() (bool, error) { return v.registrationOnly, nil }()
	if err != nil {
		return r, err
	}
	r.ReservedReceiveCQ, err = func() (uint32, error) { return v.reservedReceiveCQ, nil }()
	if err != nil {
		return r, err
	}
	r.ReservedReceive, err = encoderesourceKey(g, v.reservedReceive)
	if err != nil {
		return r, err
	}
	r.ReservedPD, err = func() (uint32, error) { return v.reservedPD, nil }()
	if err != nil {
		return r, err
	}
	r.ReservedCQ, err = func() (uint32, error) { return v.reservedCQ, nil }()
	if err != nil {
		return r, err
	}
	r.ReservedXRCD, err = func() (uint32, error) { return v.reservedXRCD, nil }()
	if err != nil {
		return r, err
	}
	r.Umem, err = func() (uint32, error) { return v.umem, nil }()
	if err != nil {
		return r, err
	}
	r.DoorbellUMEM, err = func() (uint32, error) { return v.doorbellUMEM, nil }()
	if err != nil {
		return r, err
	}
	r.NonWire, err = func() (bool, error) { return v.nonWire, nil }()
	if err != nil {
		return r, err
	}
	r.Doorbell, err = func() (uint64, error) { return v.doorbell, nil }()
	if err != nil {
		return r, err
	}
	r.QueueMemory, err = func() (uint32, error) { return v.queueMemory, nil }()
	if err != nil {
		return r, err
	}
	r.DoorbellMemory, err = func() (uint32, error) { return v.doorbellMemory, nil }()
	if err != nil {
		return r, err
	}
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Context, err = func(v162 []byte) ([]byte, error) {
		if v162 == nil {
			return nil, nil
		}
		r162 := make([]byte, len(v162))
		for i := range v162 {
			item, err := func() (byte, error) { return v162[i], nil }()
			if err != nil {
				return r162, err
			}
			r162[i] = item
		}
		return r162, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.Ring, err = encodedmaRing(g, v.ring)
	if err != nil {
		return r, err
	}
	r.Consumer, err = func() (uint32, error) { return v.consumer, nil }()
	if err != nil {
		return r, err
	}
	r.Pending, err = func(v163 [][]byte) ([][]byte, error) {
		if v163 == nil {
			return nil, nil
		}
		r163 := make([][]byte, len(v163))
		for i := range v163 {
			item, err := func(v164 []byte) ([]byte, error) {
				if v164 == nil {
					return nil, nil
				}
				r164 := make([]byte, len(v164))
				for i := range v164 {
					item, err := func() (byte, error) { return v164[i], nil }()
					if err != nil {
						return r164, err
					}
					r164[i] = item
				}
				return r164, nil
			}(v163[i])
			if err != nil {
				return r163, err
			}
			r163[i] = item
		}
		return r163, nil
	}(v.pending)
	if err != nil {
		return r, err
	}
	r.PendingTX, err = func(v165 []*flowEvaluation) ([]int, error) {
		if v165 == nil {
			return nil, nil
		}
		r165 := make([]int, len(v165))
		for i := range v165 {
			item, err := saveflowEvaluation(g, v165[i])
			if err != nil {
				return r165, err
			}
			r165[i] = item
		}
		return r165, nil
	}(v.pendingTX)
	if err != nil {
		return r, err
	}
	r.Sent, err = func() (int, error) { return v.sent, nil }()
	if err != nil {
		return r, err
	}
	r.Wait, err = func() (waitReason, error) { return v.wait, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodenicObject(g *checkpointDecoder, v checkpointnicObject) (nicObject, error) {
	var r nicObject
	var err error
	r.hairpin, err = func() (bool, error) { return v.Hairpin, nil }()
	if err != nil {
		return r, err
	}
	r.hairpinPackets, err = func(v166 []checkpointhairpinPacket) ([]hairpinPacket, error) {
		if v166 == nil {
			return nil, nil
		}
		r166 := make([]hairpinPacket, len(v166))
		for i := range v166 {
			item, err := decodehairpinPacket(g, v166[i])
			if err != nil {
				return r166, err
			}
			r166[i] = item
		}
		return r166, nil
	}(v.HairpinPackets)
	if err != nil {
		return r, err
	}
	r.hairpinBytes, err = func() (int, error) { return v.HairpinBytes, nil }()
	if err != nil {
		return r, err
	}
	r.qpState, err = func() (byte, error) { return v.QpState, nil }()
	if err != nil {
		return r, err
	}
	r.registrationOnly, err = func() (bool, error) { return v.RegistrationOnly, nil }()
	if err != nil {
		return r, err
	}
	r.reservedReceiveCQ, err = func() (uint32, error) { return v.ReservedReceiveCQ, nil }()
	if err != nil {
		return r, err
	}
	r.reservedReceive, err = decoderesourceKey(g, v.ReservedReceive)
	if err != nil {
		return r, err
	}
	r.reservedPD, err = func() (uint32, error) { return v.ReservedPD, nil }()
	if err != nil {
		return r, err
	}
	r.reservedCQ, err = func() (uint32, error) { return v.ReservedCQ, nil }()
	if err != nil {
		return r, err
	}
	r.reservedXRCD, err = func() (uint32, error) { return v.ReservedXRCD, nil }()
	if err != nil {
		return r, err
	}
	r.umem, err = func() (uint32, error) { return v.Umem, nil }()
	if err != nil {
		return r, err
	}
	r.doorbellUMEM, err = func() (uint32, error) { return v.DoorbellUMEM, nil }()
	if err != nil {
		return r, err
	}
	r.nonWire, err = func() (bool, error) { return v.NonWire, nil }()
	if err != nil {
		return r, err
	}
	r.doorbell, err = func() (uint64, error) { return v.Doorbell, nil }()
	if err != nil {
		return r, err
	}
	r.queueMemory, err = func() (uint32, error) { return v.QueueMemory, nil }()
	if err != nil {
		return r, err
	}
	r.doorbellMemory, err = func() (uint32, error) { return v.DoorbellMemory, nil }()
	if err != nil {
		return r, err
	}
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.context, err = func(v167 []byte) ([]byte, error) {
		if v167 == nil {
			return nil, nil
		}
		r167 := make([]byte, len(v167))
		for i := range v167 {
			item, err := func() (byte, error) { return v167[i], nil }()
			if err != nil {
				return r167, err
			}
			r167[i] = item
		}
		return r167, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.ring, err = decodedmaRing(g, v.Ring)
	if err != nil {
		return r, err
	}
	r.consumer, err = func() (uint32, error) { return v.Consumer, nil }()
	if err != nil {
		return r, err
	}
	r.pending, err = func(v168 [][]byte) ([][]byte, error) {
		if v168 == nil {
			return nil, nil
		}
		r168 := make([][]byte, len(v168))
		for i := range v168 {
			item, err := func(v169 []byte) ([]byte, error) {
				if v169 == nil {
					return nil, nil
				}
				r169 := make([]byte, len(v169))
				for i := range v169 {
					item, err := func() (byte, error) { return v169[i], nil }()
					if err != nil {
						return r169, err
					}
					r169[i] = item
				}
				return r169, nil
			}(v168[i])
			if err != nil {
				return r168, err
			}
			r168[i] = item
		}
		return r168, nil
	}(v.Pending)
	if err != nil {
		return r, err
	}
	r.pendingTX, err = func(v170 []int) ([]*flowEvaluation, error) {
		if v170 == nil {
			return nil, nil
		}
		r170 := make([]*flowEvaluation, len(v170))
		for i := range v170 {
			item, err := loadflowEvaluation(g, v170[i])
			if err != nil {
				return r170, err
			}
			r170[i] = item
		}
		return r170, nil
	}(v.PendingTX)
	if err != nil {
		return r, err
	}
	r.sent, err = func() (int, error) { return v.Sent, nil }()
	if err != nil {
		return r, err
	}
	r.wait, err = func() (waitReason, error) { return v.Wait, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savenicObject(g *checkpointEncoder, v *nicObject) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "nicObject"})
	data, err := encodenicObject(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadnicObject(g *checkpointDecoder, id int) (*nicObject, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "nicObject" {
		return nil, fmt.Errorf("invalid nicObject checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*nicObject)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(nicObject)
	g.values[id] = v
	var data checkpointnicObject
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodenicObject(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointpacketWork struct {
	Model int      `json:"model"`
	Sq    int      `json:"sq"`
	Id    uint32   `json:"id"`
	Kind  workKind `json:"kind"`
}

func encodepacketWork(g *checkpointEncoder, v packetWork) (checkpointpacketWork, error) {
	var r checkpointpacketWork
	var err error
	r.Model, err = saveModel(g, v.model)
	if err != nil {
		return r, err
	}
	r.Sq, err = savenicObject(g, v.sq)
	if err != nil {
		return r, err
	}
	r.Id, err = func() (uint32, error) { return v.id, nil }()
	if err != nil {
		return r, err
	}
	r.Kind, err = func() (workKind, error) { return v.kind, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodepacketWork(g *checkpointDecoder, v checkpointpacketWork) (packetWork, error) {
	var r packetWork
	var err error
	r.model, err = loadModel(g, v.Model)
	if err != nil {
		return r, err
	}
	r.sq, err = loadnicObject(g, v.Sq)
	if err != nil {
		return r, err
	}
	r.id, err = func() (uint32, error) { return v.Id, nil }()
	if err != nil {
		return r, err
	}
	r.kind, err = func() (workKind, error) { return v.Kind, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savepacketWork(g *checkpointEncoder, v *packetWork) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "packetWork"})
	data, err := encodepacketWork(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadpacketWork(g *checkpointDecoder, id int) (*packetWork, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "packetWork" {
		return nil, fmt.Errorf("invalid packetWork checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*packetWork)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(packetWork)
	g.values[id] = v
	var data checkpointpacketWork
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodepacketWork(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointpatternEdit struct {
	Pattern  int    `json:"pattern"`
	Argument int    `json:"argument"`
	Offset   uint32 `json:"offset"`
}

func encodepatternEdit(g *checkpointEncoder, v patternEdit) (checkpointpatternEdit, error) {
	var r checkpointpatternEdit
	var err error
	r.Pattern, err = savehwsLeaf(g, v.pattern)
	if err != nil {
		return r, err
	}
	r.Argument, err = savehwsLeaf(g, v.argument)
	if err != nil {
		return r, err
	}
	r.Offset, err = func() (uint32, error) { return v.offset, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodepatternEdit(g *checkpointDecoder, v checkpointpatternEdit) (patternEdit, error) {
	var r patternEdit
	var err error
	r.pattern, err = loadhwsLeaf(g, v.Pattern)
	if err != nil {
		return r, err
	}
	r.argument, err = loadhwsLeaf(g, v.Argument)
	if err != nil {
		return r, err
	}
	r.offset, err = func() (uint32, error) { return v.Offset, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savepatternEdit(g *checkpointEncoder, v *patternEdit) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "patternEdit"})
	data, err := encodepatternEdit(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadpatternEdit(g *checkpointDecoder, id int) (*patternEdit, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "patternEdit" {
		return nil, fmt.Errorf("invalid patternEdit checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*patternEdit)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(patternEdit)
	g.values[id] = v
	var data checkpointpatternEdit
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodepatternEdit(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointportState struct {
	Context    [256]byte `json:"context"`
	Lists      [3][]byte `json:"lists"`
	Admin      byte      `json:"admin"`
	VportAdmin byte      `json:"vportAdmin"`
	EswAdmin   byte      `json:"eswAdmin"`
	Mtu        uint16    `json:"mtu"`
	Mac        [6]byte   `json:"mac"`
	PauseTX    bool      `json:"pauseTX"`
	PauseRX    bool      `json:"pauseRX"`
	PfcTX      byte      `json:"pfcTX"`
	PfcRX      byte      `json:"pfcRX"`
}

func encodeportState(g *checkpointEncoder, v portState) (checkpointportState, error) {
	var r checkpointportState
	var err error
	r.Context, err = func(v171 [256]byte) ([256]byte, error) {
		var r171 [256]byte
		for i := range v171 {
			item, err := func() (byte, error) { return v171[i], nil }()
			if err != nil {
				return r171, err
			}
			r171[i] = item
		}
		return r171, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.Lists, err = func(v172 [3][]byte) ([3][]byte, error) {
		var r172 [3][]byte
		for i := range v172 {
			item, err := func(v173 []byte) ([]byte, error) {
				if v173 == nil {
					return nil, nil
				}
				r173 := make([]byte, len(v173))
				for i := range v173 {
					item, err := func() (byte, error) { return v173[i], nil }()
					if err != nil {
						return r173, err
					}
					r173[i] = item
				}
				return r173, nil
			}(v172[i])
			if err != nil {
				return r172, err
			}
			r172[i] = item
		}
		return r172, nil
	}(v.lists)
	if err != nil {
		return r, err
	}
	r.Admin, err = func() (byte, error) { return v.admin, nil }()
	if err != nil {
		return r, err
	}
	r.VportAdmin, err = func() (byte, error) { return v.vportAdmin, nil }()
	if err != nil {
		return r, err
	}
	r.EswAdmin, err = func() (byte, error) { return v.eswAdmin, nil }()
	if err != nil {
		return r, err
	}
	r.Mtu, err = func() (uint16, error) { return v.mtu, nil }()
	if err != nil {
		return r, err
	}
	r.Mac, err = func(v174 [6]byte) ([6]byte, error) {
		var r174 [6]byte
		for i := range v174 {
			item, err := func() (byte, error) { return v174[i], nil }()
			if err != nil {
				return r174, err
			}
			r174[i] = item
		}
		return r174, nil
	}(v.mac)
	if err != nil {
		return r, err
	}
	r.PauseTX, err = func() (bool, error) { return v.pauseTX, nil }()
	if err != nil {
		return r, err
	}
	r.PauseRX, err = func() (bool, error) { return v.pauseRX, nil }()
	if err != nil {
		return r, err
	}
	r.PfcTX, err = func() (byte, error) { return v.pfcTX, nil }()
	if err != nil {
		return r, err
	}
	r.PfcRX, err = func() (byte, error) { return v.pfcRX, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeportState(g *checkpointDecoder, v checkpointportState) (portState, error) {
	var r portState
	var err error
	r.context, err = func(v175 [256]byte) ([256]byte, error) {
		var r175 [256]byte
		for i := range v175 {
			item, err := func() (byte, error) { return v175[i], nil }()
			if err != nil {
				return r175, err
			}
			r175[i] = item
		}
		return r175, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.lists, err = func(v176 [3][]byte) ([3][]byte, error) {
		var r176 [3][]byte
		for i := range v176 {
			item, err := func(v177 []byte) ([]byte, error) {
				if v177 == nil {
					return nil, nil
				}
				r177 := make([]byte, len(v177))
				for i := range v177 {
					item, err := func() (byte, error) { return v177[i], nil }()
					if err != nil {
						return r177, err
					}
					r177[i] = item
				}
				return r177, nil
			}(v176[i])
			if err != nil {
				return r176, err
			}
			r176[i] = item
		}
		return r176, nil
	}(v.Lists)
	if err != nil {
		return r, err
	}
	r.admin, err = func() (byte, error) { return v.Admin, nil }()
	if err != nil {
		return r, err
	}
	r.vportAdmin, err = func() (byte, error) { return v.VportAdmin, nil }()
	if err != nil {
		return r, err
	}
	r.eswAdmin, err = func() (byte, error) { return v.EswAdmin, nil }()
	if err != nil {
		return r, err
	}
	r.mtu, err = func() (uint16, error) { return v.Mtu, nil }()
	if err != nil {
		return r, err
	}
	r.mac, err = func(v178 [6]byte) ([6]byte, error) {
		var r178 [6]byte
		for i := range v178 {
			item, err := func() (byte, error) { return v178[i], nil }()
			if err != nil {
				return r178, err
			}
			r178[i] = item
		}
		return r178, nil
	}(v.Mac)
	if err != nil {
		return r, err
	}
	r.pauseTX, err = func() (bool, error) { return v.PauseTX, nil }()
	if err != nil {
		return r, err
	}
	r.pauseRX, err = func() (bool, error) { return v.PauseRX, nil }()
	if err != nil {
		return r, err
	}
	r.pfcTX, err = func() (byte, error) { return v.PfcTX, nil }()
	if err != nil {
		return r, err
	}
	r.pfcRX, err = func() (byte, error) { return v.PfcRX, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveportState(g *checkpointEncoder, v *portState) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "portState"})
	data, err := encodeportState(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadportState(g *checkpointDecoder, id int) (*portState, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "portState" {
		return nil, fmt.Errorf("invalid portState checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*portState)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(portState)
	g.values[id] = v
	var data checkpointportState
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeportState(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointregisteredKey struct {
	Owner  uint16 `json:"owner"`
	Memory uint32 `json:"memory"`
	Offset uint64 `json:"offset"`
}

func encoderegisteredKey(g *checkpointEncoder, v registeredKey) (checkpointregisteredKey, error) {
	var r checkpointregisteredKey
	var err error
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Memory, err = func() (uint32, error) { return v.memory, nil }()
	if err != nil {
		return r, err
	}
	r.Offset, err = func() (uint64, error) { return v.offset, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decoderegisteredKey(g *checkpointDecoder, v checkpointregisteredKey) (registeredKey, error) {
	var r registeredKey
	var err error
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.memory, err = func() (uint32, error) { return v.Memory, nil }()
	if err != nil {
		return r, err
	}
	r.offset, err = func() (uint64, error) { return v.Offset, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveregisteredKey(g *checkpointEncoder, v *registeredKey) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "registeredKey"})
	data, err := encoderegisteredKey(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadregisteredKey(g *checkpointDecoder, id int) (*registeredKey, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "registeredKey" {
		return nil, fmt.Errorf("invalid registeredKey checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*registeredKey)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(registeredKey)
	g.values[id] = v
	var data checkpointregisteredKey
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decoderegisteredKey(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointresourceKey struct {
	Kind uint16 `json:"kind"`
	Id   uint32 `json:"id"`
}

func encoderesourceKey(g *checkpointEncoder, v resourceKey) (checkpointresourceKey, error) {
	var r checkpointresourceKey
	var err error
	r.Kind, err = func() (uint16, error) { return v.kind, nil }()
	if err != nil {
		return r, err
	}
	r.Id, err = func() (uint32, error) { return v.id, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decoderesourceKey(g *checkpointDecoder, v checkpointresourceKey) (resourceKey, error) {
	var r resourceKey
	var err error
	r.kind, err = func() (uint16, error) { return v.Kind, nil }()
	if err != nil {
		return r, err
	}
	r.id, err = func() (uint32, error) { return v.Id, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveresourceKey(g *checkpointEncoder, v *resourceKey) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "resourceKey"})
	data, err := encoderesourceKey(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadresourceKey(g *checkpointDecoder, id int) (*resourceKey, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "resourceKey" {
		return nil, fmt.Errorf("invalid resourceKey checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*resourceKey)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(resourceKey)
	g.values[id] = v
	var data checkpointresourceKey
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decoderesourceKey(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointresourceLifetime struct {
	Owner     uint16 `json:"owner"`
	Count     uint32 `json:"count"`
	TableKind byte   `json:"tableKind"`
	Retired   bool   `json:"retired"`
	Incoming  uint32 `json:"incoming"`
	Outgoing  []struct {
		Key   checkpointresourceKey
		Value uint32
	} `json:"outgoing"`
}

func encoderesourceLifetime(g *checkpointEncoder, v resourceLifetime) (checkpointresourceLifetime, error) {
	var r checkpointresourceLifetime
	var err error
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Count, err = func() (uint32, error) { return v.count, nil }()
	if err != nil {
		return r, err
	}
	r.TableKind, err = func() (byte, error) { return v.tableKind, nil }()
	if err != nil {
		return r, err
	}
	r.Retired, err = func() (bool, error) { return v.retired, nil }()
	if err != nil {
		return r, err
	}
	r.Incoming, err = func() (uint32, error) { return v.incoming, nil }()
	if err != nil {
		return r, err
	}
	r.Outgoing, err = func(v179 map[resourceKey]uint32) ([]struct {
		Key   checkpointresourceKey
		Value uint32
	}, error) {
		if v179 == nil {
			return nil, nil
		}
		r179 := make([]struct {
			Key   checkpointresourceKey
			Value uint32
		}, 0, len(v179))
		for key, value := range v179 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (uint32, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r179 = append(r179, struct {
				Key   checkpointresourceKey
				Value uint32
			}{k, val})
		}
		return r179, nil
	}(v.outgoing)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decoderesourceLifetime(g *checkpointDecoder, v checkpointresourceLifetime) (resourceLifetime, error) {
	var r resourceLifetime
	var err error
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.count, err = func() (uint32, error) { return v.Count, nil }()
	if err != nil {
		return r, err
	}
	r.tableKind, err = func() (byte, error) { return v.TableKind, nil }()
	if err != nil {
		return r, err
	}
	r.retired, err = func() (bool, error) { return v.Retired, nil }()
	if err != nil {
		return r, err
	}
	r.incoming, err = func() (uint32, error) { return v.Incoming, nil }()
	if err != nil {
		return r, err
	}
	r.outgoing, err = func(v180 []struct {
		Key   checkpointresourceKey
		Value uint32
	}) (map[resourceKey]uint32, error) {
		if v180 == nil {
			return nil, nil
		}
		r180 := make(map[resourceKey]uint32, len(v180))
		for _, pair := range v180 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (uint32, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r180[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r180[k] = value
		}
		return r180, nil
	}(v.Outgoing)
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveresourceLifetime(g *checkpointEncoder, v *resourceLifetime) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "resourceLifetime"})
	data, err := encoderesourceLifetime(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadresourceLifetime(g *checkpointDecoder, id int) (*resourceLifetime, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "resourceLifetime" {
		return nil, fmt.Errorf("invalid resourceLifetime checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*resourceLifetime)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(resourceLifetime)
	g.values[id] = v
	var data checkpointresourceLifetime
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decoderesourceLifetime(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointsubfunction struct {
	Model   int    `json:"model"`
	State   byte   `json:"state"`
	Armed   bool   `json:"armed"`
	Changed bool   `json:"changed"`
	Number  uint32 `json:"number"`
}

func encodesubfunction(g *checkpointEncoder, v subfunction) (checkpointsubfunction, error) {
	var r checkpointsubfunction
	var err error
	r.Model, err = saveModel(g, v.model)
	if err != nil {
		return r, err
	}
	r.State, err = func() (byte, error) { return v.state, nil }()
	if err != nil {
		return r, err
	}
	r.Armed, err = func() (bool, error) { return v.armed, nil }()
	if err != nil {
		return r, err
	}
	r.Changed, err = func() (bool, error) { return v.changed, nil }()
	if err != nil {
		return r, err
	}
	r.Number, err = func() (uint32, error) { return v.number, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodesubfunction(g *checkpointDecoder, v checkpointsubfunction) (subfunction, error) {
	var r subfunction
	var err error
	r.model, err = loadModel(g, v.Model)
	if err != nil {
		return r, err
	}
	r.state, err = func() (byte, error) { return v.State, nil }()
	if err != nil {
		return r, err
	}
	r.armed, err = func() (bool, error) { return v.Armed, nil }()
	if err != nil {
		return r, err
	}
	r.changed, err = func() (bool, error) { return v.Changed, nil }()
	if err != nil {
		return r, err
	}
	r.number, err = func() (uint32, error) { return v.Number, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savesubfunction(g *checkpointEncoder, v *subfunction) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "subfunction"})
	data, err := encodesubfunction(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadsubfunction(g *checkpointDecoder, id int) (*subfunction, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "subfunction" {
		return nil, fmt.Errorf("invalid subfunction checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*subfunction)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(subfunction)
	g.values[id] = v
	var data checkpointsubfunction
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodesubfunction(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointswitchFlowQueue struct {
	Packets []checkpointswitchPacket `json:"packets"`
	Buffer  []checkpointswitchPacket `json:"buffer"`
}

func encodeswitchFlowQueue(g *checkpointEncoder, v switchFlowQueue) (checkpointswitchFlowQueue, error) {
	var r checkpointswitchFlowQueue
	var err error
	r.Packets, err = func(v181 []switchPacket) ([]checkpointswitchPacket, error) {
		if v181 == nil {
			return nil, nil
		}
		r181 := make([]checkpointswitchPacket, len(v181))
		for i := range v181 {
			item, err := encodeswitchPacket(g, v181[i])
			if err != nil {
				return r181, err
			}
			r181[i] = item
		}
		return r181, nil
	}(v.packets)
	if err != nil {
		return r, err
	}
	r.Buffer, err = func(v182 []switchPacket) ([]checkpointswitchPacket, error) {
		if v182 == nil {
			return nil, nil
		}
		r182 := make([]checkpointswitchPacket, len(v182))
		for i := range v182 {
			item, err := encodeswitchPacket(g, v182[i])
			if err != nil {
				return r182, err
			}
			r182[i] = item
		}
		return r182, nil
	}(v.buffer)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeswitchFlowQueue(g *checkpointDecoder, v checkpointswitchFlowQueue) (switchFlowQueue, error) {
	var r switchFlowQueue
	var err error
	r.packets, err = func(v183 []checkpointswitchPacket) ([]switchPacket, error) {
		if v183 == nil {
			return nil, nil
		}
		r183 := make([]switchPacket, len(v183))
		for i := range v183 {
			item, err := decodeswitchPacket(g, v183[i])
			if err != nil {
				return r183, err
			}
			r183[i] = item
		}
		return r183, nil
	}(v.Packets)
	if err != nil {
		return r, err
	}
	r.buffer, err = func(v184 []checkpointswitchPacket) ([]switchPacket, error) {
		if v184 == nil {
			return nil, nil
		}
		r184 := make([]switchPacket, len(v184))
		for i := range v184 {
			item, err := decodeswitchPacket(g, v184[i])
			if err != nil {
				return r184, err
			}
			r184[i] = item
		}
		return r184, nil
	}(v.Buffer)
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveswitchFlowQueue(g *checkpointEncoder, v *switchFlowQueue) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "switchFlowQueue"})
	data, err := encodeswitchFlowQueue(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadswitchFlowQueue(g *checkpointDecoder, id int) (*switchFlowQueue, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "switchFlowQueue" {
		return nil, fmt.Errorf("invalid switchFlowQueue checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*switchFlowQueue)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(switchFlowQueue)
	g.values[id] = v
	var data checkpointswitchFlowQueue
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeswitchFlowQueue(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointswitchPacket struct {
	Owned          bool      `json:"owned"`
	FlowTag        uint32    `json:"flowTag"`
	Source         uint16    `json:"source"`
	Sqn            uint32    `json:"sqn"`
	Frame          []byte    `json:"frame"`
	Metadata       *[32]byte `json:"metadata"`
	QueuedMetadata [32]byte  `json:"queuedMetadata"`
	RegisterB      uint32    `json:"registerB"`
	HairpinHops    byte      `json:"hairpinHops"`
}

func encodeswitchPacket(g *checkpointEncoder, v switchPacket) (checkpointswitchPacket, error) {
	var r checkpointswitchPacket
	var err error
	r.Owned, err = func() (bool, error) { return v.owned, nil }()
	if err != nil {
		return r, err
	}
	r.FlowTag, err = func() (uint32, error) { return v.flowTag, nil }()
	if err != nil {
		return r, err
	}
	r.Source, err = func() (uint16, error) { return v.source, nil }()
	if err != nil {
		return r, err
	}
	r.Sqn, err = func() (uint32, error) { return v.sqn, nil }()
	if err != nil {
		return r, err
	}
	r.Frame, err = func(v185 []byte) ([]byte, error) {
		if v185 == nil {
			return nil, nil
		}
		r185 := make([]byte, len(v185))
		for i := range v185 {
			item, err := func() (byte, error) { return v185[i], nil }()
			if err != nil {
				return r185, err
			}
			r185[i] = item
		}
		return r185, nil
	}(v.frame)
	if err != nil {
		return r, err
	}
	r.Metadata, err = func(v186 *[32]byte) (*[32]byte, error) {
		if v186 == nil {
			return nil, nil
		}
		item, err := func(v187 [32]byte) ([32]byte, error) {
			var r187 [32]byte
			for i := range v187 {
				item, err := func() (byte, error) { return v187[i], nil }()
				if err != nil {
					return r187, err
				}
				r187[i] = item
			}
			return r187, nil
		}(*v186)
		if err != nil {
			return nil, err
		}
		return &item, nil
	}(v.metadata)
	if err != nil {
		return r, err
	}
	r.QueuedMetadata, err = func(v188 [32]byte) ([32]byte, error) {
		var r188 [32]byte
		for i := range v188 {
			item, err := func() (byte, error) { return v188[i], nil }()
			if err != nil {
				return r188, err
			}
			r188[i] = item
		}
		return r188, nil
	}(v.queuedMetadata)
	if err != nil {
		return r, err
	}
	r.RegisterB, err = func() (uint32, error) { return v.registerB, nil }()
	if err != nil {
		return r, err
	}
	r.HairpinHops, err = func() (byte, error) { return v.hairpinHops, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeswitchPacket(g *checkpointDecoder, v checkpointswitchPacket) (switchPacket, error) {
	var r switchPacket
	var err error
	r.owned, err = func() (bool, error) { return v.Owned, nil }()
	if err != nil {
		return r, err
	}
	r.flowTag, err = func() (uint32, error) { return v.FlowTag, nil }()
	if err != nil {
		return r, err
	}
	r.source, err = func() (uint16, error) { return v.Source, nil }()
	if err != nil {
		return r, err
	}
	r.sqn, err = func() (uint32, error) { return v.Sqn, nil }()
	if err != nil {
		return r, err
	}
	r.frame, err = func(v189 []byte) ([]byte, error) {
		if v189 == nil {
			return nil, nil
		}
		r189 := make([]byte, len(v189))
		for i := range v189 {
			item, err := func() (byte, error) { return v189[i], nil }()
			if err != nil {
				return r189, err
			}
			r189[i] = item
		}
		return r189, nil
	}(v.Frame)
	if err != nil {
		return r, err
	}
	r.metadata, err = func(v190 *[32]byte) (*[32]byte, error) {
		if v190 == nil {
			return nil, nil
		}
		item, err := func(v191 [32]byte) ([32]byte, error) {
			var r191 [32]byte
			for i := range v191 {
				item, err := func() (byte, error) { return v191[i], nil }()
				if err != nil {
					return r191, err
				}
				r191[i] = item
			}
			return r191, nil
		}(*v190)
		if err != nil {
			return nil, err
		}
		return &item, nil
	}(v.Metadata)
	if err != nil {
		return r, err
	}
	r.queuedMetadata, err = func(v192 [32]byte) ([32]byte, error) {
		var r192 [32]byte
		for i := range v192 {
			item, err := func() (byte, error) { return v192[i], nil }()
			if err != nil {
				return r192, err
			}
			r192[i] = item
		}
		return r192, nil
	}(v.QueuedMetadata)
	if err != nil {
		return r, err
	}
	r.registerB, err = func() (uint32, error) { return v.RegisterB, nil }()
	if err != nil {
		return r, err
	}
	r.hairpinHops, err = func() (byte, error) { return v.HairpinHops, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveswitchPacket(g *checkpointEncoder, v *switchPacket) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "switchPacket"})
	data, err := encodeswitchPacket(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadswitchPacket(g *checkpointDecoder, id int) (*switchPacket, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "switchPacket" {
		return nil, fmt.Errorf("invalid switchPacket checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*switchPacket)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(switchPacket)
	g.values[id] = v
	var data checkpointswitchPacket
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeswitchPacket(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointtrafficCount struct {
	Packets uint64 `json:"packets"`
	Octets  uint64 `json:"octets"`
}

func encodetrafficCount(g *checkpointEncoder, v trafficCount) (checkpointtrafficCount, error) {
	var r checkpointtrafficCount
	var err error
	r.Packets, err = func() (uint64, error) { return v.packets, nil }()
	if err != nil {
		return r, err
	}
	r.Octets, err = func() (uint64, error) { return v.octets, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodetrafficCount(g *checkpointDecoder, v checkpointtrafficCount) (trafficCount, error) {
	var r trafficCount
	var err error
	r.packets, err = func() (uint64, error) { return v.Packets, nil }()
	if err != nil {
		return r, err
	}
	r.octets, err = func() (uint64, error) { return v.Octets, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savetrafficCount(g *checkpointEncoder, v *trafficCount) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "trafficCount"})
	data, err := encodetrafficCount(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loadtrafficCount(g *checkpointDecoder, id int) (*trafficCount, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "trafficCount" {
		return nil, fmt.Errorf("invalid trafficCount checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*trafficCount)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(trafficCount)
	g.values[id] = v
	var data checkpointtrafficCount
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodetrafficCount(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointuserMemory struct {
	Owner     uint16   `json:"owner"`
	PageShift uint     `json:"pageShift"`
	Offset    uint32   `json:"offset"`
	Pages     []uint64 `json:"pages"`
}

func encodeuserMemory(g *checkpointEncoder, v userMemory) (checkpointuserMemory, error) {
	var r checkpointuserMemory
	var err error
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.PageShift, err = func() (uint, error) { return v.pageShift, nil }()
	if err != nil {
		return r, err
	}
	r.Offset, err = func() (uint32, error) { return v.offset, nil }()
	if err != nil {
		return r, err
	}
	r.Pages, err = func(v193 []uint64) ([]uint64, error) {
		if v193 == nil {
			return nil, nil
		}
		r193 := make([]uint64, len(v193))
		for i := range v193 {
			item, err := func() (uint64, error) { return v193[i], nil }()
			if err != nil {
				return r193, err
			}
			r193[i] = item
		}
		return r193, nil
	}(v.pages)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeuserMemory(g *checkpointDecoder, v checkpointuserMemory) (userMemory, error) {
	var r userMemory
	var err error
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.pageShift, err = func() (uint, error) { return v.PageShift, nil }()
	if err != nil {
		return r, err
	}
	r.offset, err = func() (uint32, error) { return v.Offset, nil }()
	if err != nil {
		return r, err
	}
	r.pages, err = func(v194 []uint64) ([]uint64, error) {
		if v194 == nil {
			return nil, nil
		}
		r194 := make([]uint64, len(v194))
		for i := range v194 {
			item, err := func() (uint64, error) { return v194[i], nil }()
			if err != nil {
				return r194, err
			}
			r194[i] = item
		}
		return r194, nil
	}(v.Pages)
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveuserMemory(g *checkpointEncoder, v *userMemory) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "userMemory"})
	data, err := encodeuserMemory(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	g.nodes[id-1].Data = encoded
	return id, nil
}
func loaduserMemory(g *checkpointDecoder, id int) (*userMemory, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "userMemory" {
		return nil, fmt.Errorf("invalid userMemory checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*userMemory)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(userMemory)
	g.values[id] = v
	var data checkpointuserMemory
	if err := json.Unmarshal(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeuserMemory(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

func applyCheckpointModel(dst, src *Model) {
	dst.givenPages = src.givenPages
	dst.counters = src.counters
	dst.vportCounterBase = src.vportCounterBase
	dst.function = src.function
	dst.sfSupported = src.sfSupported
	dst.vfLimit = src.vfLimit
	dst.vfCount = src.vfCount
	dst.vfEnabled = src.vfEnabled
	dst.embedded = src.embedded
	dst.remoteHostPort = src.remoteHostPort
	dst.pendingHostPolicy = src.pendingHostPolicy
	dst.pendingPortChange = src.pendingPortChange
	dst.portWasUp = src.portWasUp
	dst.port = src.port
	dst.switchID = src.switchID
	dst.hwsLeaves = src.hwsLeaves
	dst.resourceLife = src.resourceLife
	dst.retiredSlots = src.retiredSlots
	dst.flowCounters = src.flowCounters
	dst.meters = src.meters
	dst.tables = src.tables
	dst.modifyHeaders = src.modifyHeaders
	dst.ingressRoots = src.ingressRoots
	dst.managerC0Pass = src.managerC0Pass
	dst.rootTable = src.rootTable
	dst.txRoot = src.txRoot
	dst.fdbRoot = src.fdbRoot
	dst.switchFlows = src.switchFlows
	dst.switchFlowOrder = src.switchFlowOrder
	dst.switchNextFlow = src.switchNextFlow
	dst.switchDepth = src.switchDepth
	dst.ready = src.ready
	dst.queued = src.queued
	dst.blocked = src.blocked
	dst.mkeys = src.mkeys
	dst.mkeyPages = src.mkeyPages
	dst.registeredKeys = src.registeredKeys
	dst.cqs = src.cqs
	dst.objects = src.objects
	dst.nextNICIDs = src.nextNICIDs
	dst.started = src.started
	dst.queue = src.queue
	dst.enabled = src.enabled
	dst.issi = src.issi
	dst.initialized = src.initialized
	dst.hostEndian = src.hostEndian
	dst.caps = src.caps
	dst.nodeDescription = src.nodeDescription
	dst.resources = src.resources
	dst.resourceOwners = src.resourceOwners
	dst.qCounters = src.qCounters
	dst.qCounterOutOfBuffer = src.qCounterOutOfBuffer
	dst.eqs = src.eqs
	dst.pending = src.pending
	dst.pendingHigh = src.pendingHigh
	dst.pendingSFs = src.pendingSFs
	dst.userContexts = src.userContexts
	dst.userMemory = src.userMemory
	dst.sfs = src.sfs
	dst.hostFunctions = src.hostFunctions
}
