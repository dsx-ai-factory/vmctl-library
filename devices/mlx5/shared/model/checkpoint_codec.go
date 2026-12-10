// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Code generated from the reviewed checkpoint field selection; DO NOT EDIT.
package model

import (
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/limits"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	sfstate "github.com/NVIDIA/vmctl/devices/mlx5/shared/subfunction"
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
	nodes             []checkpointNode
	ids               map[any]int
	now               time.Time
	configurationOnly bool
	bytes             int
}
type checkpointDecoder struct {
	nodes  []checkpointNode
	values map[int]any
}

type checkpointModel struct {
	ConnectX9        bool                                 `json:"connectX9"`
	NvSRIOV          bool                                 `json:"nvSRIOV"`
	HostVFMax        uint16                               `json:"hostVFMax"`
	RemoteVFCount    uint16                               `json:"remoteVFCount"`
	VfDefaultMAC     [MaxVFs][6]byte                      `json:"vfDefaultMAC"`
	VfDefaultGUID    [MaxVFs]functioncontrol.VFGUIDPolicy `json:"vfDefaultGUID"`
	VfCount          uint16                               `json:"vfCount"`
	VfLimit          uint16                               `json:"vfLimit"`
	VfEnabled        [MaxVFs]bool                         `json:"vfEnabled"`
	VfVports         [MaxVFs + 1]int                      `json:"vfVports"`
	PccReactionPoint bool                                 `json:"pccReactionPoint"`
	GivenPages       []uint64                             `json:"givenPages"`
	Counters         checkpointethernetCounters           `json:"counters"`
	VportCounterBase checkpointethernetCounters           `json:"vportCounterBase"`
	Function         uint16                               `json:"function"`
	SfSupported      bool                                 `json:"sfSupported"`
	SfCount          uint16                               `json:"sfCount"`
	SfLogSizeKiB     uint8                                `json:"sfLogSizeKiB"`
	Sfs              [MaxSFs]checkpointsubfunction        `json:"sfs"`
	SfEvents         []struct {
		Key   uint16
		Value []struct {
			Key   byte
			Value int
		}
	} `json:"sfEvents"`
	SfC0Pass []struct {
		Key   uint16
		Value bool
	} `json:"sfC0Pass"`
	PendingSFs uint64 `json:"pendingSFs"`
	HwsLeaves  []struct {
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
	EgressRoots []struct {
		Key   uint16
		Value uint32
	} `json:"egressRoots"`
	ManagerC0Pass bool                   `json:"managerC0Pass"`
	RootTable     uint32                 `json:"rootTable"`
	TxRoot        uint32                 `json:"txRoot"`
	FdbRoot       uint32                 `json:"fdbRoot"`
	Ready         []checkpointpacketWork `json:"ready"`
	Queued        []struct {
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
	UserContexts []struct {
		Key   uint16
		Value bool
	} `json:"userContexts"`
	ToolsContexts []struct {
		Key   uint16
		Value bool
	} `json:"toolsContexts"`
	UserMemory []struct {
		Key   uint32
		Value int
	} `json:"userMemory"`
	PortChangePending []struct {
		Key   byte
		Value int
	} `json:"portChangePending"`
	LinkRateMbps       uint32                        `json:"linkRateMbps"`
	Port               checkpointportState           `json:"port"`
	Embedded           bool                          `json:"embedded"`
	Plane              uint8                         `json:"plane"`
	EswitchManager     bool                          `json:"eswitchManager"`
	ManagedHost        bool                          `json:"managedHost"`
	HostEnabled        bool                          `json:"hostEnabled"`
	HostAdmin          byte                          `json:"hostAdmin"`
	RemoteAdmin        byte                          `json:"remoteAdmin"`
	HostCVLAN          checkpointcvlanPolicy         `json:"hostCVLAN"`
	DeviceGUID         uint64                        `json:"deviceGUID"`
	HostFactoryMAC     [6]byte                       `json:"hostFactoryMAC"`
	RemoteVport        functioncontrol.VportSnapshot `json:"remoteVport"`
	RemoteVportPresent bool                          `json:"remoteVportPresent"`
	RemoteVportEvents  [256]byte                     `json:"remoteVportEvents"`
	RemoteVportPending []struct {
		Key   byte
		Value int
	} `json:"remoteVportPending"`
	FunctionChangePending []struct {
		Key   byte
		Value int
	} `json:"functionChangePending"`
	WireUp              bool          `json:"wireUp"`
	ManagedWireQueue    int           `json:"managedWireQueue"`
	RoceAddresses       [128][32]byte `json:"roceAddresses"`
	NextRDMAQP          uint32        `json:"nextRDMAQP"`
	NextPCCConfigID     uint32        `json:"nextPCCConfigID"`
	NextDPAUARID        uint32        `json:"nextDPAUARID"`
	NextDPAOutboxID     uint32        `json:"nextDPAOutboxID"`
	NextDPAThreadID     uint32        `json:"nextDPAThreadID"`
	NextDPAWindowID     uint32        `json:"nextDPAWindowID"`
	NextDPAProcessID    uint32        `json:"nextDPAProcessID"`
	Preboot             prebootState  `json:"preboot"`
	MultiportGeneration uint64        `json:"multiportGeneration"`
	RemoteRootToken     uint64        `json:"remoteRootToken"`
	RemoteRootEpoch     uint64        `json:"remoteRootEpoch"`
	RemoteRoot          uint32        `json:"remoteRoot"`
	RemoteRootOwner     uint16        `json:"remoteRootOwner"`
	MultiportVportLag   bool          `json:"multiportVportLag"`
	MultiportForward    int           `json:"multiportForward"`
	RdmaQPs             []struct {
		Key   uint32
		Value int
	} `json:"rdmaQPs"`
	PccResponder     *pcc.ResponderCheckpoint `json:"pccResponder"`
	DpaProcessEvents []struct {
		Key   uint32
		Value int
	} `json:"dpaProcessEvents"`
	DpaProcesses int `json:"dpaProcesses"`
	DpaUARs      []struct {
		Key   uint32
		Value checkpointdpaOutboxResource
	} `json:"dpaUARs"`
	DpaOutboxes []struct {
		Key   uint32
		Value checkpointdpaOutboxResource
	} `json:"dpaOutboxes"`
	DpaThreads []struct {
		Key   uint32
		Value checkpointdpaThreadResource
	} `json:"dpaThreads"`
	DpaWindows []struct {
		Key   uint32
		Value checkpointdpaWindowResource
	} `json:"dpaWindows"`
	DpaProcessIDs []struct {
		Key   uint32
		Value dpa.Handle
	} `json:"dpaProcessIDs"`
	PccConfigs []struct {
		Key   uint32
		Value int
	} `json:"pccConfigs"`
	ResourceLimits []struct {
		Key   string
		Value uint32
	} `json:"resourceLimits,omitempty"`
}

func encodeModel(g *checkpointEncoder, v *Model) (checkpointModel, error) {
	var r checkpointModel
	var err error
	r.ConnectX9, err = func() (bool, error) { return v.connectX9, nil }()
	if err != nil {
		return r, err
	}
	r.NvSRIOV, err = func() (bool, error) { return v.nvSRIOV, nil }()
	if err != nil {
		return r, err
	}
	r.HostVFMax, err = func() (uint16, error) { return v.hostVFMax, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteVFCount, err = func() (uint16, error) { return v.remoteVFCount, nil }()
	if err != nil {
		return r, err
	}
	r.VfDefaultMAC, err = func(v1 [MaxVFs][6]byte) ([MaxVFs][6]byte, error) {
		var r1 [MaxVFs][6]byte
		for i := range v1 {
			item, err := func(v2 [6]byte) ([6]byte, error) {
				var r2 [6]byte
				for i := range v2 {
					item, err := func() (byte, error) { return v2[i], nil }()
					if err != nil {
						return r2, err
					}
					r2[i] = item
				}
				return r2, nil
			}(v1[i])
			if err != nil {
				return r1, err
			}
			r1[i] = item
		}
		return r1, nil
	}(v.vfDefaultMAC)
	if err != nil {
		return r, err
	}
	r.VfDefaultGUID, err = func(v3 [MaxVFs]functioncontrol.VFGUIDPolicy) ([MaxVFs]functioncontrol.VFGUIDPolicy, error) {
		var r3 [MaxVFs]functioncontrol.VFGUIDPolicy
		for i := range v3 {
			item, err := func() (functioncontrol.VFGUIDPolicy, error) { return v3[i], nil }()
			if err != nil {
				return r3, err
			}
			r3[i] = item
		}
		return r3, nil
	}(v.vfDefaultGUID)
	if err != nil {
		return r, err
	}
	r.VfCount, err = func() (uint16, error) { return v.vfCount, nil }()
	if err != nil {
		return r, err
	}
	r.VfLimit, err = func() (uint16, error) { return v.vfLimit, nil }()
	if err != nil {
		return r, err
	}
	r.VfEnabled, err = func(v4 [MaxVFs]bool) ([MaxVFs]bool, error) {
		var r4 [MaxVFs]bool
		for i := range v4 {
			item, err := func() (bool, error) { return v4[i], nil }()
			if err != nil {
				return r4, err
			}
			r4[i] = item
		}
		return r4, nil
	}(v.vfEnabled)
	if err != nil {
		return r, err
	}
	r.VfVports, err = func(v5 [MaxVFs + 1]*vfVport) ([MaxVFs + 1]int, error) {
		var r5 [MaxVFs + 1]int
		for i := range v5 {
			item, err := savevfVport(g, v5[i])
			if err != nil {
				return r5, err
			}
			r5[i] = item
		}
		return r5, nil
	}(v.vfVports)
	if err != nil {
		return r, err
	}
	r.PccReactionPoint, err = func() (bool, error) { return v.pccReactionPoint, nil }()
	if err != nil {
		return r, err
	}
	r.GivenPages, err = func(v6 []uint64) ([]uint64, error) {
		if v6 == nil {
			return nil, nil
		}
		r6 := make([]uint64, len(v6))
		for i := range v6 {
			item, err := func() (uint64, error) { return v6[i], nil }()
			if err != nil {
				return r6, err
			}
			r6[i] = item
		}
		return r6, nil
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
	r.SfCount, err = func() (uint16, error) { return v.sfCount, nil }()
	if err != nil {
		return r, err
	}
	r.SfLogSizeKiB, err = func() (uint8, error) { return v.sfLogSizeKiB, nil }()
	if err != nil {
		return r, err
	}
	r.Sfs, err = func(v7 [MaxSFs]subfunction) ([MaxSFs]checkpointsubfunction, error) {
		var r7 [MaxSFs]checkpointsubfunction
		for i := range v7 {
			item, err := encodesubfunction(g, v7[i])
			if err != nil {
				return r7, err
			}
			r7[i] = item
		}
		return r7, nil
	}(v.sfs)
	if err != nil {
		return r, err
	}
	r.SfEvents, err = func(v8 map[uint16]map[byte]*eventQueue) ([]struct {
		Key   uint16
		Value []struct {
			Key   byte
			Value int
		}
	}, error) {
		if v8 == nil {
			return nil, nil
		}
		r8 := make([]struct {
			Key   uint16
			Value []struct {
				Key   byte
				Value int
			}
		}, 0, len(v8))
		for key, value := range v8 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func(v9 map[byte]*eventQueue) ([]struct {
				Key   byte
				Value int
			}, error) {
				if v9 == nil {
					return nil, nil
				}
				r9 := make([]struct {
					Key   byte
					Value int
				}, 0, len(v9))
				for key, value := range v9 {
					k, err := func() (byte, error) { return key, nil }()
					if err != nil {
						return nil, err
					}
					val, err := saveeventQueue(g, value)
					if err != nil {
						return nil, err
					}
					r9 = append(r9, struct {
						Key   byte
						Value int
					}{k, val})
				}
				return r9, nil
			}(value)
			if err != nil {
				return nil, err
			}
			r8 = append(r8, struct {
				Key   uint16
				Value []struct {
					Key   byte
					Value int
				}
			}{k, val})
		}
		return r8, nil
	}(v.sfEvents)
	if err != nil {
		return r, err
	}
	r.SfC0Pass, err = func(v10 map[uint16]bool) ([]struct {
		Key   uint16
		Value bool
	}, error) {
		if v10 == nil {
			return nil, nil
		}
		r10 := make([]struct {
			Key   uint16
			Value bool
		}, 0, len(v10))
		for key, value := range v10 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r10 = append(r10, struct {
				Key   uint16
				Value bool
			}{k, val})
		}
		return r10, nil
	}(v.sfC0Pass)
	if err != nil {
		return r, err
	}
	r.PendingSFs, err = func() (uint64, error) { return v.pendingSFs, nil }()
	if err != nil {
		return r, err
	}
	r.HwsLeaves, err = func(v11 map[resourceKey]*hwsLeaf) ([]struct {
		Key   checkpointresourceKey
		Value int
	}, error) {
		if v11 == nil {
			return nil, nil
		}
		r11 := make([]struct {
			Key   checkpointresourceKey
			Value int
		}, 0, len(v11))
		for key, value := range v11 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := savehwsLeaf(g, value)
			if err != nil {
				return nil, err
			}
			r11 = append(r11, struct {
				Key   checkpointresourceKey
				Value int
			}{k, val})
		}
		return r11, nil
	}(v.hwsLeaves)
	if err != nil {
		return r, err
	}
	r.ResourceLife, err = func(v12 map[resourceKey]*resourceLifetime) ([]struct {
		Key   checkpointresourceKey
		Value int
	}, error) {
		if v12 == nil {
			return nil, nil
		}
		r12 := make([]struct {
			Key   checkpointresourceKey
			Value int
		}, 0, len(v12))
		for key, value := range v12 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := saveresourceLifetime(g, value)
			if err != nil {
				return nil, err
			}
			r12 = append(r12, struct {
				Key   checkpointresourceKey
				Value int
			}{k, val})
		}
		return r12, nil
	}(v.resourceLife)
	if err != nil {
		return r, err
	}
	r.RetiredSlots, err = func(v13 map[resourceKey]bool) ([]struct {
		Key   checkpointresourceKey
		Value bool
	}, error) {
		if v13 == nil {
			return nil, nil
		}
		r13 := make([]struct {
			Key   checkpointresourceKey
			Value bool
		}, 0, len(v13))
		for key, value := range v13 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r13 = append(r13, struct {
				Key   checkpointresourceKey
				Value bool
			}{k, val})
		}
		return r13, nil
	}(v.retiredSlots)
	if err != nil {
		return r, err
	}
	r.FlowCounters, err = func(v14 map[uint32]*flowCounter) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v14 == nil {
			return nil, nil
		}
		r14 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v14))
		for key, value := range v14 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveflowCounter(g, value)
			if err != nil {
				return nil, err
			}
			r14 = append(r14, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r14, nil
	}(v.flowCounters)
	if err != nil {
		return r, err
	}
	r.Meters, err = func(v15 map[uint32]*meterObject) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v15 == nil {
			return nil, nil
		}
		r15 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v15))
		for key, value := range v15 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savemeterObject(g, value)
			if err != nil {
				return nil, err
			}
			r15 = append(r15, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r15, nil
	}(v.meters)
	if err != nil {
		return r, err
	}
	r.Tables, err = func(v16 map[uint32]*flowTable) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v16 == nil {
			return nil, nil
		}
		r16 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v16))
		for key, value := range v16 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveflowTable(g, value)
			if err != nil {
				return nil, err
			}
			r16 = append(r16, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r16, nil
	}(v.tables)
	if err != nil {
		return r, err
	}
	r.ModifyHeaders, err = func(v17 map[uint32]*modifyHeader) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v17 == nil {
			return nil, nil
		}
		r17 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v17))
		for key, value := range v17 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savemodifyHeader(g, value)
			if err != nil {
				return nil, err
			}
			r17 = append(r17, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r17, nil
	}(v.modifyHeaders)
	if err != nil {
		return r, err
	}
	r.IngressRoots, err = func(v18 map[uint16]uint32) ([]struct {
		Key   uint16
		Value uint32
	}, error) {
		if v18 == nil {
			return nil, nil
		}
		r18 := make([]struct {
			Key   uint16
			Value uint32
		}, 0, len(v18))
		for key, value := range v18 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (uint32, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r18 = append(r18, struct {
				Key   uint16
				Value uint32
			}{k, val})
		}
		return r18, nil
	}(v.ingressRoots)
	if err != nil {
		return r, err
	}
	r.EgressRoots, err = func(v19 map[uint16]uint32) ([]struct {
		Key   uint16
		Value uint32
	}, error) {
		if v19 == nil {
			return nil, nil
		}
		r19 := make([]struct {
			Key   uint16
			Value uint32
		}, 0, len(v19))
		for key, value := range v19 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (uint32, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r19 = append(r19, struct {
				Key   uint16
				Value uint32
			}{k, val})
		}
		return r19, nil
	}(v.egressRoots)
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
	r.Ready, err = func(v20 []packetWork) ([]checkpointpacketWork, error) {
		if v20 == nil {
			return nil, nil
		}
		r20 := make([]checkpointpacketWork, len(v20))
		for i := range v20 {
			item, err := encodepacketWork(g, v20[i])
			if err != nil {
				return r20, err
			}
			r20[i] = item
		}
		return r20, nil
	}(v.ready)
	if err != nil {
		return r, err
	}
	r.Queued, err = func(v21 map[packetWork]bool) ([]struct {
		Key   checkpointpacketWork
		Value bool
	}, error) {
		if v21 == nil {
			return nil, nil
		}
		r21 := make([]struct {
			Key   checkpointpacketWork
			Value bool
		}, 0, len(v21))
		for key, value := range v21 {
			k, err := encodepacketWork(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r21 = append(r21, struct {
				Key   checkpointpacketWork
				Value bool
			}{k, val})
		}
		return r21, nil
	}(v.queued)
	if err != nil {
		return r, err
	}
	r.Blocked, err = func(v22 map[packetWork]waitReason) ([]struct {
		Key   checkpointpacketWork
		Value waitReason
	}, error) {
		if v22 == nil {
			return nil, nil
		}
		r22 := make([]struct {
			Key   checkpointpacketWork
			Value waitReason
		}, 0, len(v22))
		for key, value := range v22 {
			k, err := encodepacketWork(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (waitReason, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r22 = append(r22, struct {
				Key   checkpointpacketWork
				Value waitReason
			}{k, val})
		}
		return r22, nil
	}(v.blocked)
	if err != nil {
		return r, err
	}
	r.Mkeys, err = func(v23 map[uint32][]byte) ([]struct {
		Key   uint32
		Value []byte
	}, error) {
		if v23 == nil {
			return nil, nil
		}
		r23 := make([]struct {
			Key   uint32
			Value []byte
		}, 0, len(v23))
		for key, value := range v23 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func(v24 []byte) ([]byte, error) {
				if v24 == nil {
					return nil, nil
				}
				r24 := make([]byte, len(v24))
				for i := range v24 {
					item, err := func() (byte, error) { return v24[i], nil }()
					if err != nil {
						return r24, err
					}
					r24[i] = item
				}
				return r24, nil
			}(value)
			if err != nil {
				return nil, err
			}
			r23 = append(r23, struct {
				Key   uint32
				Value []byte
			}{k, val})
		}
		return r23, nil
	}(v.mkeys)
	if err != nil {
		return r, err
	}
	r.MkeyPages, err = func(v25 map[uint32][]uint64) ([]struct {
		Key   uint32
		Value []uint64
	}, error) {
		if v25 == nil {
			return nil, nil
		}
		r25 := make([]struct {
			Key   uint32
			Value []uint64
		}, 0, len(v25))
		for key, value := range v25 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func(v26 []uint64) ([]uint64, error) {
				if v26 == nil {
					return nil, nil
				}
				r26 := make([]uint64, len(v26))
				for i := range v26 {
					item, err := func() (uint64, error) { return v26[i], nil }()
					if err != nil {
						return r26, err
					}
					r26[i] = item
				}
				return r26, nil
			}(value)
			if err != nil {
				return nil, err
			}
			r25 = append(r25, struct {
				Key   uint32
				Value []uint64
			}{k, val})
		}
		return r25, nil
	}(v.mkeyPages)
	if err != nil {
		return r, err
	}
	r.RegisteredKeys, err = func(v27 map[uint32]*registeredKey) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v27 == nil {
			return nil, nil
		}
		r27 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v27))
		for key, value := range v27 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveregisteredKey(g, value)
			if err != nil {
				return nil, err
			}
			r27 = append(r27, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r27, nil
	}(v.registeredKeys)
	if err != nil {
		return r, err
	}
	r.Cqs, err = func(v28 map[uint32]*completionQueue) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v28 == nil {
			return nil, nil
		}
		r28 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v28))
		for key, value := range v28 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savecompletionQueue(g, value)
			if err != nil {
				return nil, err
			}
			r28 = append(r28, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r28, nil
	}(v.cqs)
	if err != nil {
		return r, err
	}
	r.Objects, err = func(v29 map[resourceKey]*nicObject) ([]struct {
		Key   checkpointresourceKey
		Value int
	}, error) {
		if v29 == nil {
			return nil, nil
		}
		r29 := make([]struct {
			Key   checkpointresourceKey
			Value int
		}, 0, len(v29))
		for key, value := range v29 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := savenicObject(g, value)
			if err != nil {
				return nil, err
			}
			r29 = append(r29, struct {
				Key   checkpointresourceKey
				Value int
			}{k, val})
		}
		return r29, nil
	}(v.objects)
	if err != nil {
		return r, err
	}
	r.NextNICIDs, err = func(v30 map[uint16]uint32) ([]struct {
		Key   uint16
		Value uint32
	}, error) {
		if v30 == nil {
			return nil, nil
		}
		r30 := make([]struct {
			Key   uint16
			Value uint32
		}, 0, len(v30))
		for key, value := range v30 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (uint32, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r30 = append(r30, struct {
				Key   uint16
				Value uint32
			}{k, val})
		}
		return r30, nil
	}(v.nextNICIDs)
	if err != nil {
		return r, err
	}
	r.Started, err = func() (time.Time, error) { return checkpointTimestamp(v.started, g.now), nil }()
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
	r.Caps, err = func(v31 [256]byte) ([256]byte, error) {
		var r31 [256]byte
		for i := range v31 {
			item, err := func() (byte, error) { return v31[i], nil }()
			if err != nil {
				return r31, err
			}
			r31[i] = item
		}
		return r31, nil
	}(v.caps)
	if err != nil {
		return r, err
	}
	r.NodeDescription, err = func(v32 [64]byte) ([64]byte, error) {
		var r32 [64]byte
		for i := range v32 {
			item, err := func() (byte, error) { return v32[i], nil }()
			if err != nil {
				return r32, err
			}
			r32[i] = item
		}
		return r32, nil
	}(v.nodeDescription)
	if err != nil {
		return r, err
	}
	r.Resources, err = func(v33 map[resourceKey]bool) ([]struct {
		Key   checkpointresourceKey
		Value bool
	}, error) {
		if v33 == nil {
			return nil, nil
		}
		r33 := make([]struct {
			Key   checkpointresourceKey
			Value bool
		}, 0, len(v33))
		for key, value := range v33 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r33 = append(r33, struct {
				Key   checkpointresourceKey
				Value bool
			}{k, val})
		}
		return r33, nil
	}(v.resources)
	if err != nil {
		return r, err
	}
	r.ResourceOwners, err = func(v34 map[resourceKey]uint16) ([]struct {
		Key   checkpointresourceKey
		Value uint16
	}, error) {
		if v34 == nil {
			return nil, nil
		}
		r34 := make([]struct {
			Key   checkpointresourceKey
			Value uint16
		}, 0, len(v34))
		for key, value := range v34 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (uint16, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r34 = append(r34, struct {
				Key   checkpointresourceKey
				Value uint16
			}{k, val})
		}
		return r34, nil
	}(v.resourceOwners)
	if err != nil {
		return r, err
	}
	r.QCounters, err = func(v35 map[uint32]bool) ([]struct {
		Key   uint32
		Value bool
	}, error) {
		if v35 == nil {
			return nil, nil
		}
		r35 := make([]struct {
			Key   uint32
			Value bool
		}, 0, len(v35))
		for key, value := range v35 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r35 = append(r35, struct {
				Key   uint32
				Value bool
			}{k, val})
		}
		return r35, nil
	}(v.qCounters)
	if err != nil {
		return r, err
	}
	r.QCounterOutOfBuffer, err = func(v36 map[uint32]uint64) ([]struct {
		Key   uint32
		Value uint64
	}, error) {
		if v36 == nil {
			return nil, nil
		}
		r36 := make([]struct {
			Key   uint32
			Value uint64
		}, 0, len(v36))
		for key, value := range v36 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (uint64, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r36 = append(r36, struct {
				Key   uint32
				Value uint64
			}{k, val})
		}
		return r36, nil
	}(v.qCounterOutOfBuffer)
	if err != nil {
		return r, err
	}
	r.Eqs, err = func(v37 map[byte]*eventQueue) ([]struct {
		Key   byte
		Value int
	}, error) {
		if v37 == nil {
			return nil, nil
		}
		r37 := make([]struct {
			Key   byte
			Value int
		}, 0, len(v37))
		for key, value := range v37 {
			k, err := func() (byte, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveeventQueue(g, value)
			if err != nil {
				return nil, err
			}
			r37 = append(r37, struct {
				Key   byte
				Value int
			}{k, val})
		}
		return r37, nil
	}(v.eqs)
	if err != nil {
		return r, err
	}
	r.Pending, err = func() (uint64, error) { return v.pending, nil }()
	if err != nil {
		return r, err
	}
	r.PendingHigh, err = func(v38 [3]uint64) ([3]uint64, error) {
		var r38 [3]uint64
		for i := range v38 {
			item, err := func() (uint64, error) { return v38[i], nil }()
			if err != nil {
				return r38, err
			}
			r38[i] = item
		}
		return r38, nil
	}(v.pendingHigh)
	if err != nil {
		return r, err
	}
	r.UserContexts, err = func(v39 map[uint16]bool) ([]struct {
		Key   uint16
		Value bool
	}, error) {
		if v39 == nil {
			return nil, nil
		}
		r39 := make([]struct {
			Key   uint16
			Value bool
		}, 0, len(v39))
		for key, value := range v39 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r39 = append(r39, struct {
				Key   uint16
				Value bool
			}{k, val})
		}
		return r39, nil
	}(v.userContexts)
	if err != nil {
		return r, err
	}
	r.ToolsContexts, err = func(v40 map[uint16]bool) ([]struct {
		Key   uint16
		Value bool
	}, error) {
		if v40 == nil {
			return nil, nil
		}
		r40 := make([]struct {
			Key   uint16
			Value bool
		}, 0, len(v40))
		for key, value := range v40 {
			k, err := func() (uint16, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (bool, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r40 = append(r40, struct {
				Key   uint16
				Value bool
			}{k, val})
		}
		return r40, nil
	}(v.toolsContexts)
	if err != nil {
		return r, err
	}
	r.UserMemory, err = func(v41 map[uint32]*userMemory) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v41 == nil {
			return nil, nil
		}
		r41 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v41))
		for key, value := range v41 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveuserMemory(g, value)
			if err != nil {
				return nil, err
			}
			r41 = append(r41, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r41, nil
	}(v.userMemory)
	if err != nil {
		return r, err
	}
	r.PortChangePending, err = func(v42 map[byte]*portChange) ([]struct {
		Key   byte
		Value int
	}, error) {
		if v42 == nil {
			return nil, nil
		}
		r42 := make([]struct {
			Key   byte
			Value int
		}, 0, len(v42))
		for key, value := range v42 {
			k, err := func() (byte, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveportChange(g, value)
			if err != nil {
				return nil, err
			}
			r42 = append(r42, struct {
				Key   byte
				Value int
			}{k, val})
		}
		return r42, nil
	}(v.portChangePending)
	if err != nil {
		return r, err
	}
	r.LinkRateMbps, err = func() (uint32, error) { return v.linkRateMbps, nil }()
	if err != nil {
		return r, err
	}
	r.Port, err = encodeportState(g, v.port)
	if err != nil {
		return r, err
	}
	r.Embedded, err = func() (bool, error) { return v.embedded, nil }()
	if err != nil {
		return r, err
	}
	r.Plane, err = func() (uint8, error) { return v.plane, nil }()
	if err != nil {
		return r, err
	}
	r.EswitchManager, err = func() (bool, error) { return v.eswitchManager, nil }()
	if err != nil {
		return r, err
	}
	r.ManagedHost, err = func() (bool, error) { return v.managedHost, nil }()
	if err != nil {
		return r, err
	}
	r.HostEnabled, err = func() (bool, error) { return v.hostEnabled, nil }()
	if err != nil {
		return r, err
	}
	r.HostAdmin, err = func() (byte, error) { return v.hostAdmin, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteAdmin, err = func() (byte, error) { return v.remoteAdmin, nil }()
	if err != nil {
		return r, err
	}
	r.HostCVLAN, err = encodecvlanPolicy(g, v.hostCVLAN)
	if err != nil {
		return r, err
	}
	r.DeviceGUID, err = func() (uint64, error) { return v.deviceGUID, nil }()
	if err != nil {
		return r, err
	}
	r.HostFactoryMAC, err = func(v43 [6]byte) ([6]byte, error) {
		var r43 [6]byte
		for i := range v43 {
			item, err := func() (byte, error) { return v43[i], nil }()
			if err != nil {
				return r43, err
			}
			r43[i] = item
		}
		return r43, nil
	}(v.hostFactoryMAC)
	if err != nil {
		return r, err
	}
	r.RemoteVport, err = func() (functioncontrol.VportSnapshot, error) { return v.remoteVport, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteVportPresent, err = func() (bool, error) { return v.remoteVportPresent, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteVportEvents, err = func(v44 [256]byte) ([256]byte, error) {
		var r44 [256]byte
		for i := range v44 {
			item, err := func() (byte, error) { return v44[i], nil }()
			if err != nil {
				return r44, err
			}
			r44[i] = item
		}
		return r44, nil
	}(v.remoteVportEvents)
	if err != nil {
		return r, err
	}
	r.RemoteVportPending, err = func(v45 map[byte]*eventQueue) ([]struct {
		Key   byte
		Value int
	}, error) {
		if v45 == nil {
			return nil, nil
		}
		r45 := make([]struct {
			Key   byte
			Value int
		}, 0, len(v45))
		for key, value := range v45 {
			k, err := func() (byte, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveeventQueue(g, value)
			if err != nil {
				return nil, err
			}
			r45 = append(r45, struct {
				Key   byte
				Value int
			}{k, val})
		}
		return r45, nil
	}(v.remoteVportPending)
	if err != nil {
		return r, err
	}
	r.FunctionChangePending, err = func(v46 map[byte]*eventQueue) ([]struct {
		Key   byte
		Value int
	}, error) {
		if v46 == nil {
			return nil, nil
		}
		r46 := make([]struct {
			Key   byte
			Value int
		}, 0, len(v46))
		for key, value := range v46 {
			k, err := func() (byte, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveeventQueue(g, value)
			if err != nil {
				return nil, err
			}
			r46 = append(r46, struct {
				Key   byte
				Value int
			}{k, val})
		}
		return r46, nil
	}(v.functionChangePending)
	if err != nil {
		return r, err
	}
	r.WireUp, err = func() (bool, error) { return v.wireUp, nil }()
	if err != nil {
		return r, err
	}
	r.ManagedWireQueue, err = savemanagedWireQueue(g, configurationWireQueue(g, v.managedWireQueue))
	if err != nil {
		return r, err
	}
	r.RoceAddresses, err = func(v47 [128][32]byte) ([128][32]byte, error) {
		var r47 [128][32]byte
		for i := range v47 {
			item, err := func(v48 [32]byte) ([32]byte, error) {
				var r48 [32]byte
				for i := range v48 {
					item, err := func() (byte, error) { return v48[i], nil }()
					if err != nil {
						return r48, err
					}
					r48[i] = item
				}
				return r48, nil
			}(v47[i])
			if err != nil {
				return r47, err
			}
			r47[i] = item
		}
		return r47, nil
	}(v.roceAddresses)
	if err != nil {
		return r, err
	}
	r.NextRDMAQP, err = func() (uint32, error) { return v.nextRDMAQP, nil }()
	if err != nil {
		return r, err
	}
	r.NextPCCConfigID, err = func() (uint32, error) { return v.nextPCCConfigID, nil }()
	if err != nil {
		return r, err
	}
	r.NextDPAUARID, err = func() (uint32, error) { return v.nextDPAUARID, nil }()
	if err != nil {
		return r, err
	}
	r.NextDPAOutboxID, err = func() (uint32, error) { return v.nextDPAOutboxID, nil }()
	if err != nil {
		return r, err
	}
	r.NextDPAThreadID, err = func() (uint32, error) { return v.nextDPAThreadID, nil }()
	if err != nil {
		return r, err
	}
	r.NextDPAWindowID, err = func() (uint32, error) { return v.nextDPAWindowID, nil }()
	if err != nil {
		return r, err
	}
	r.NextDPAProcessID, err = func() (uint32, error) { return v.nextDPAProcessID, nil }()
	if err != nil {
		return r, err
	}
	r.Preboot, err = func() (prebootState, error) { return v.preboot, nil }()
	if err != nil {
		return r, err
	}
	r.MultiportGeneration, err = func() (uint64, error) { return v.multiportGeneration, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteRootToken, err = func() (uint64, error) { return v.remoteRootToken, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteRootEpoch, err = func() (uint64, error) { return v.remoteRootEpoch, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteRoot, err = func() (uint32, error) { return v.remoteRoot, nil }()
	if err != nil {
		return r, err
	}
	r.RemoteRootOwner, err = func() (uint16, error) { return v.remoteRootOwner, nil }()
	if err != nil {
		return r, err
	}
	r.MultiportVportLag, err = func() (bool, error) { return v.multiportVportLag, nil }()
	if err != nil {
		return r, err
	}
	r.MultiportForward, err = savemultiportForwarding(g, v.multiportForward)
	if err != nil {
		return r, err
	}
	r.RdmaQPs, err = func(v49 map[uint32]*rdmaQP) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v49 == nil {
			return nil, nil
		}
		r49 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v49))
		for key, value := range v49 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saverdmaQP(g, value)
			if err != nil {
				return nil, err
			}
			r49 = append(r49, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r49, nil
	}(v.rdmaQPs)
	if err != nil {
		return r, err
	}
	r.PccResponder, err = checkpointResponder(g, v.pccResponder)
	if err != nil {
		return r, err
	}
	r.DpaProcessEvents, err = func(v50 map[uint32]*dpaProcessEvent) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v50 == nil {
			return nil, nil
		}
		r50 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v50))
		for key, value := range v50 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savedpaProcessEvent(g, value)
			if err != nil {
				return nil, err
			}
			r50 = append(r50, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r50, nil
	}(v.dpaProcessEvents)
	if err != nil {
		return r, err
	}
	r.DpaProcesses, err = dpa.SaveCheckpointProcesses(g, v.dpaProcesses)
	if err != nil {
		return r, err
	}
	r.DpaUARs, err = func(v51 map[uint32]dpaOutboxResource) ([]struct {
		Key   uint32
		Value checkpointdpaOutboxResource
	}, error) {
		if v51 == nil {
			return nil, nil
		}
		r51 := make([]struct {
			Key   uint32
			Value checkpointdpaOutboxResource
		}, 0, len(v51))
		for key, value := range v51 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := encodedpaOutboxResource(g, value)
			if err != nil {
				return nil, err
			}
			r51 = append(r51, struct {
				Key   uint32
				Value checkpointdpaOutboxResource
			}{k, val})
		}
		return r51, nil
	}(v.dpaUARs)
	if err != nil {
		return r, err
	}
	r.DpaOutboxes, err = func(v52 map[uint32]dpaOutboxResource) ([]struct {
		Key   uint32
		Value checkpointdpaOutboxResource
	}, error) {
		if v52 == nil {
			return nil, nil
		}
		r52 := make([]struct {
			Key   uint32
			Value checkpointdpaOutboxResource
		}, 0, len(v52))
		for key, value := range v52 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := encodedpaOutboxResource(g, value)
			if err != nil {
				return nil, err
			}
			r52 = append(r52, struct {
				Key   uint32
				Value checkpointdpaOutboxResource
			}{k, val})
		}
		return r52, nil
	}(v.dpaOutboxes)
	if err != nil {
		return r, err
	}
	r.DpaThreads, err = func(v53 map[uint32]dpaThreadResource) ([]struct {
		Key   uint32
		Value checkpointdpaThreadResource
	}, error) {
		if v53 == nil {
			return nil, nil
		}
		r53 := make([]struct {
			Key   uint32
			Value checkpointdpaThreadResource
		}, 0, len(v53))
		for key, value := range v53 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := encodedpaThreadResource(g, value)
			if err != nil {
				return nil, err
			}
			r53 = append(r53, struct {
				Key   uint32
				Value checkpointdpaThreadResource
			}{k, val})
		}
		return r53, nil
	}(v.dpaThreads)
	if err != nil {
		return r, err
	}
	r.DpaWindows, err = func(v54 map[uint32]dpaWindowResource) ([]struct {
		Key   uint32
		Value checkpointdpaWindowResource
	}, error) {
		if v54 == nil {
			return nil, nil
		}
		r54 := make([]struct {
			Key   uint32
			Value checkpointdpaWindowResource
		}, 0, len(v54))
		for key, value := range v54 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := encodedpaWindowResource(g, value)
			if err != nil {
				return nil, err
			}
			r54 = append(r54, struct {
				Key   uint32
				Value checkpointdpaWindowResource
			}{k, val})
		}
		return r54, nil
	}(v.dpaWindows)
	if err != nil {
		return r, err
	}
	r.DpaProcessIDs, err = func(v55 map[uint32]dpa.Handle) ([]struct {
		Key   uint32
		Value dpa.Handle
	}, error) {
		if v55 == nil {
			return nil, nil
		}
		r55 := make([]struct {
			Key   uint32
			Value dpa.Handle
		}, 0, len(v55))
		for key, value := range v55 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (dpa.Handle, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r55 = append(r55, struct {
				Key   uint32
				Value dpa.Handle
			}{k, val})
		}
		return r55, nil
	}(v.dpaProcessIDs)
	if err != nil {
		return r, err
	}
	r.PccConfigs, err = func(v56 map[uint32]*pccConfigResource) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v56 == nil {
			return nil, nil
		}
		r56 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v56))
		for key, value := range v56 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savepccConfigResource(g, value)
			if err != nil {
				return nil, err
			}
			r56 = append(r56, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r56, nil
	}(v.pccConfigs)
	if err != nil {
		return r, err
	}
	r.ResourceLimits, err = func(v57 map[string]uint32) ([]struct {
		Key   string
		Value uint32
	}, error) {
		if v57 == nil {
			return nil, nil
		}
		r57 := make([]struct {
			Key   string
			Value uint32
		}, 0, len(v57))
		for key, value := range v57 {
			k, err := func() (string, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (uint32, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r57 = append(r57, struct {
				Key   string
				Value uint32
			}{k, val})
		}
		return r57, nil
	}(v.resourceLimits)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeModel(g *checkpointDecoder, v checkpointModel) (*Model, error) {
	r := new(Model)
	var err error
	r.connectX9, err = func() (bool, error) { return v.ConnectX9, nil }()
	if err != nil {
		return r, err
	}
	r.nvSRIOV, err = func() (bool, error) { return v.NvSRIOV, nil }()
	if err != nil {
		return r, err
	}
	r.hostVFMax, err = func() (uint16, error) { return v.HostVFMax, nil }()
	if err != nil {
		return r, err
	}
	r.remoteVFCount, err = func() (uint16, error) { return v.RemoteVFCount, nil }()
	if err != nil {
		return r, err
	}
	r.vfDefaultMAC, err = func(v58 [MaxVFs][6]byte) ([MaxVFs][6]byte, error) {
		var r58 [MaxVFs][6]byte
		for i := range v58 {
			item, err := func(v59 [6]byte) ([6]byte, error) {
				var r59 [6]byte
				for i := range v59 {
					item, err := func() (byte, error) { return v59[i], nil }()
					if err != nil {
						return r59, err
					}
					r59[i] = item
				}
				return r59, nil
			}(v58[i])
			if err != nil {
				return r58, err
			}
			r58[i] = item
		}
		return r58, nil
	}(v.VfDefaultMAC)
	if err != nil {
		return r, err
	}
	r.vfDefaultGUID, err = func(v60 [MaxVFs]functioncontrol.VFGUIDPolicy) ([MaxVFs]functioncontrol.VFGUIDPolicy, error) {
		var r60 [MaxVFs]functioncontrol.VFGUIDPolicy
		for i := range v60 {
			item, err := func() (functioncontrol.VFGUIDPolicy, error) { return v60[i], nil }()
			if err != nil {
				return r60, err
			}
			r60[i] = item
		}
		return r60, nil
	}(v.VfDefaultGUID)
	if err != nil {
		return r, err
	}
	r.vfCount, err = func() (uint16, error) { return v.VfCount, nil }()
	if err != nil {
		return r, err
	}
	r.vfLimit, err = func() (uint16, error) { return v.VfLimit, nil }()
	if err != nil {
		return r, err
	}
	r.vfEnabled, err = func(v61 [MaxVFs]bool) ([MaxVFs]bool, error) {
		var r61 [MaxVFs]bool
		for i := range v61 {
			item, err := func() (bool, error) { return v61[i], nil }()
			if err != nil {
				return r61, err
			}
			r61[i] = item
		}
		return r61, nil
	}(v.VfEnabled)
	if err != nil {
		return r, err
	}
	r.vfVports, err = func(v62 [MaxVFs + 1]int) ([MaxVFs + 1]*vfVport, error) {
		var r62 [MaxVFs + 1]*vfVport
		for i := range v62 {
			item, err := loadvfVport(g, v62[i])
			if err != nil {
				return r62, err
			}
			r62[i] = item
		}
		return r62, nil
	}(v.VfVports)
	if err != nil {
		return r, err
	}
	r.pccReactionPoint, err = func() (bool, error) { return v.PccReactionPoint, nil }()
	if err != nil {
		return r, err
	}
	r.givenPages, err = func(v63 []uint64) ([]uint64, error) {
		if v63 == nil {
			return nil, nil
		}
		r63 := make([]uint64, len(v63))
		for i := range v63 {
			item, err := func() (uint64, error) { return v63[i], nil }()
			if err != nil {
				return r63, err
			}
			r63[i] = item
		}
		return r63, nil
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
	r.sfCount, err = func() (uint16, error) { return v.SfCount, nil }()
	if err != nil {
		return r, err
	}
	r.sfLogSizeKiB, err = func() (uint8, error) { return v.SfLogSizeKiB, nil }()
	if err != nil {
		return r, err
	}
	r.sfs, err = func(v64 [MaxSFs]checkpointsubfunction) ([MaxSFs]subfunction, error) {
		var r64 [MaxSFs]subfunction
		for i := range v64 {
			item, err := decodesubfunction(g, v64[i])
			if err != nil {
				return r64, err
			}
			r64[i] = item
		}
		return r64, nil
	}(v.Sfs)
	if err != nil {
		return r, err
	}
	r.sfEvents, err = func(v65 []struct {
		Key   uint16
		Value []struct {
			Key   byte
			Value int
		}
	}) (map[uint16]map[byte]*eventQueue, error) {
		if v65 == nil {
			return nil, nil
		}
		r65 := make(map[uint16]map[byte]*eventQueue, len(v65))
		for _, pair := range v65 {
			k, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func(v66 []struct {
				Key   byte
				Value int
			}) (map[byte]*eventQueue, error) {
				if v66 == nil {
					return nil, nil
				}
				r66 := make(map[byte]*eventQueue, len(v66))
				for _, pair := range v66 {
					k, err := func() (byte, error) { return pair.Key, nil }()
					if err != nil {
						return nil, err
					}
					value, err := loadeventQueue(g, pair.Value)
					if err != nil {
						return nil, err
					}
					if _, exists := r66[k]; exists {
						return nil, fmt.Errorf("duplicate checkpoint map key")
					}
					r66[k] = value
				}
				return r66, nil
			}(pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r65[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r65[k] = value
		}
		return r65, nil
	}(v.SfEvents)
	if err != nil {
		return r, err
	}
	r.sfC0Pass, err = func(v67 []struct {
		Key   uint16
		Value bool
	}) (map[uint16]bool, error) {
		if v67 == nil {
			return nil, nil
		}
		r67 := make(map[uint16]bool, len(v67))
		for _, pair := range v67 {
			k, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r67[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r67[k] = value
		}
		return r67, nil
	}(v.SfC0Pass)
	if err != nil {
		return r, err
	}
	r.pendingSFs, err = func() (uint64, error) { return v.PendingSFs, nil }()
	if err != nil {
		return r, err
	}
	r.hwsLeaves, err = func(v68 []struct {
		Key   checkpointresourceKey
		Value int
	}) (map[resourceKey]*hwsLeaf, error) {
		if v68 == nil {
			return nil, nil
		}
		r68 := make(map[resourceKey]*hwsLeaf, len(v68))
		for _, pair := range v68 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := loadhwsLeaf(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r68[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r68[k] = value
		}
		return r68, nil
	}(v.HwsLeaves)
	if err != nil {
		return r, err
	}
	r.resourceLife, err = func(v69 []struct {
		Key   checkpointresourceKey
		Value int
	}) (map[resourceKey]*resourceLifetime, error) {
		if v69 == nil {
			return nil, nil
		}
		r69 := make(map[resourceKey]*resourceLifetime, len(v69))
		for _, pair := range v69 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := loadresourceLifetime(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r69[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r69[k] = value
		}
		return r69, nil
	}(v.ResourceLife)
	if err != nil {
		return r, err
	}
	r.retiredSlots, err = func(v70 []struct {
		Key   checkpointresourceKey
		Value bool
	}) (map[resourceKey]bool, error) {
		if v70 == nil {
			return nil, nil
		}
		r70 := make(map[resourceKey]bool, len(v70))
		for _, pair := range v70 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r70[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r70[k] = value
		}
		return r70, nil
	}(v.RetiredSlots)
	if err != nil {
		return r, err
	}
	r.flowCounters, err = func(v71 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*flowCounter, error) {
		if v71 == nil {
			return nil, nil
		}
		r71 := make(map[uint32]*flowCounter, len(v71))
		for _, pair := range v71 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadflowCounter(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r71[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r71[k] = value
		}
		return r71, nil
	}(v.FlowCounters)
	if err != nil {
		return r, err
	}
	r.meters, err = func(v72 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*meterObject, error) {
		if v72 == nil {
			return nil, nil
		}
		r72 := make(map[uint32]*meterObject, len(v72))
		for _, pair := range v72 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadmeterObject(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r72[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r72[k] = value
		}
		return r72, nil
	}(v.Meters)
	if err != nil {
		return r, err
	}
	r.tables, err = func(v73 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*flowTable, error) {
		if v73 == nil {
			return nil, nil
		}
		r73 := make(map[uint32]*flowTable, len(v73))
		for _, pair := range v73 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadflowTable(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r73[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r73[k] = value
		}
		return r73, nil
	}(v.Tables)
	if err != nil {
		return r, err
	}
	r.modifyHeaders, err = func(v74 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*modifyHeader, error) {
		if v74 == nil {
			return nil, nil
		}
		r74 := make(map[uint32]*modifyHeader, len(v74))
		for _, pair := range v74 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadmodifyHeader(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r74[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r74[k] = value
		}
		return r74, nil
	}(v.ModifyHeaders)
	if err != nil {
		return r, err
	}
	r.ingressRoots, err = func(v75 []struct {
		Key   uint16
		Value uint32
	}) (map[uint16]uint32, error) {
		if v75 == nil {
			return nil, nil
		}
		r75 := make(map[uint16]uint32, len(v75))
		for _, pair := range v75 {
			k, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (uint32, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r75[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r75[k] = value
		}
		return r75, nil
	}(v.IngressRoots)
	if err != nil {
		return r, err
	}
	r.egressRoots, err = func(v76 []struct {
		Key   uint16
		Value uint32
	}) (map[uint16]uint32, error) {
		if v76 == nil {
			return nil, nil
		}
		r76 := make(map[uint16]uint32, len(v76))
		for _, pair := range v76 {
			k, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (uint32, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r76[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r76[k] = value
		}
		return r76, nil
	}(v.EgressRoots)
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
	r.ready, err = func(v77 []checkpointpacketWork) ([]packetWork, error) {
		if v77 == nil {
			return nil, nil
		}
		r77 := make([]packetWork, len(v77))
		for i := range v77 {
			item, err := decodepacketWork(g, v77[i])
			if err != nil {
				return r77, err
			}
			r77[i] = item
		}
		return r77, nil
	}(v.Ready)
	if err != nil {
		return r, err
	}
	r.queued, err = func(v78 []struct {
		Key   checkpointpacketWork
		Value bool
	}) (map[packetWork]bool, error) {
		if v78 == nil {
			return nil, nil
		}
		r78 := make(map[packetWork]bool, len(v78))
		for _, pair := range v78 {
			k, err := decodepacketWork(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r78[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r78[k] = value
		}
		return r78, nil
	}(v.Queued)
	if err != nil {
		return r, err
	}
	r.blocked, err = func(v79 []struct {
		Key   checkpointpacketWork
		Value waitReason
	}) (map[packetWork]waitReason, error) {
		if v79 == nil {
			return nil, nil
		}
		r79 := make(map[packetWork]waitReason, len(v79))
		for _, pair := range v79 {
			k, err := decodepacketWork(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (waitReason, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r79[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r79[k] = value
		}
		return r79, nil
	}(v.Blocked)
	if err != nil {
		return r, err
	}
	r.mkeys, err = func(v80 []struct {
		Key   uint32
		Value []byte
	}) (map[uint32][]byte, error) {
		if v80 == nil {
			return nil, nil
		}
		r80 := make(map[uint32][]byte, len(v80))
		for _, pair := range v80 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func(v81 []byte) ([]byte, error) {
				if v81 == nil {
					return nil, nil
				}
				r81 := make([]byte, len(v81))
				for i := range v81 {
					item, err := func() (byte, error) { return v81[i], nil }()
					if err != nil {
						return r81, err
					}
					r81[i] = item
				}
				return r81, nil
			}(pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r80[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r80[k] = value
		}
		return r80, nil
	}(v.Mkeys)
	if err != nil {
		return r, err
	}
	r.mkeyPages, err = func(v82 []struct {
		Key   uint32
		Value []uint64
	}) (map[uint32][]uint64, error) {
		if v82 == nil {
			return nil, nil
		}
		r82 := make(map[uint32][]uint64, len(v82))
		for _, pair := range v82 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func(v83 []uint64) ([]uint64, error) {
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
			}(pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r82[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r82[k] = value
		}
		return r82, nil
	}(v.MkeyPages)
	if err != nil {
		return r, err
	}
	r.registeredKeys, err = func(v84 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*registeredKey, error) {
		if v84 == nil {
			return nil, nil
		}
		r84 := make(map[uint32]*registeredKey, len(v84))
		for _, pair := range v84 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadregisteredKey(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r84[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r84[k] = value
		}
		return r84, nil
	}(v.RegisteredKeys)
	if err != nil {
		return r, err
	}
	r.cqs, err = func(v85 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*completionQueue, error) {
		if v85 == nil {
			return nil, nil
		}
		r85 := make(map[uint32]*completionQueue, len(v85))
		for _, pair := range v85 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadcompletionQueue(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r85[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r85[k] = value
		}
		return r85, nil
	}(v.Cqs)
	if err != nil {
		return r, err
	}
	r.objects, err = func(v86 []struct {
		Key   checkpointresourceKey
		Value int
	}) (map[resourceKey]*nicObject, error) {
		if v86 == nil {
			return nil, nil
		}
		r86 := make(map[resourceKey]*nicObject, len(v86))
		for _, pair := range v86 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := loadnicObject(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r86[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r86[k] = value
		}
		return r86, nil
	}(v.Objects)
	if err != nil {
		return r, err
	}
	r.nextNICIDs, err = func(v87 []struct {
		Key   uint16
		Value uint32
	}) (map[uint16]uint32, error) {
		if v87 == nil {
			return nil, nil
		}
		r87 := make(map[uint16]uint32, len(v87))
		for _, pair := range v87 {
			k, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (uint32, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r87[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r87[k] = value
		}
		return r87, nil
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
	r.caps, err = func(v88 [256]byte) ([256]byte, error) {
		var r88 [256]byte
		for i := range v88 {
			item, err := func() (byte, error) { return v88[i], nil }()
			if err != nil {
				return r88, err
			}
			r88[i] = item
		}
		return r88, nil
	}(v.Caps)
	if err != nil {
		return r, err
	}
	r.nodeDescription, err = func(v89 [64]byte) ([64]byte, error) {
		var r89 [64]byte
		for i := range v89 {
			item, err := func() (byte, error) { return v89[i], nil }()
			if err != nil {
				return r89, err
			}
			r89[i] = item
		}
		return r89, nil
	}(v.NodeDescription)
	if err != nil {
		return r, err
	}
	r.resources, err = func(v90 []struct {
		Key   checkpointresourceKey
		Value bool
	}) (map[resourceKey]bool, error) {
		if v90 == nil {
			return nil, nil
		}
		r90 := make(map[resourceKey]bool, len(v90))
		for _, pair := range v90 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r90[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r90[k] = value
		}
		return r90, nil
	}(v.Resources)
	if err != nil {
		return r, err
	}
	r.resourceOwners, err = func(v91 []struct {
		Key   checkpointresourceKey
		Value uint16
	}) (map[resourceKey]uint16, error) {
		if v91 == nil {
			return nil, nil
		}
		r91 := make(map[resourceKey]uint16, len(v91))
		for _, pair := range v91 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (uint16, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r91[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r91[k] = value
		}
		return r91, nil
	}(v.ResourceOwners)
	if err != nil {
		return r, err
	}
	r.qCounters, err = func(v92 []struct {
		Key   uint32
		Value bool
	}) (map[uint32]bool, error) {
		if v92 == nil {
			return nil, nil
		}
		r92 := make(map[uint32]bool, len(v92))
		for _, pair := range v92 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r92[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r92[k] = value
		}
		return r92, nil
	}(v.QCounters)
	if err != nil {
		return r, err
	}
	r.qCounterOutOfBuffer, err = func(v93 []struct {
		Key   uint32
		Value uint64
	}) (map[uint32]uint64, error) {
		if v93 == nil {
			return nil, nil
		}
		r93 := make(map[uint32]uint64, len(v93))
		for _, pair := range v93 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (uint64, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r93[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r93[k] = value
		}
		return r93, nil
	}(v.QCounterOutOfBuffer)
	if err != nil {
		return r, err
	}
	r.eqs, err = func(v94 []struct {
		Key   byte
		Value int
	}) (map[byte]*eventQueue, error) {
		if v94 == nil {
			return nil, nil
		}
		r94 := make(map[byte]*eventQueue, len(v94))
		for _, pair := range v94 {
			k, err := func() (byte, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadeventQueue(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r94[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r94[k] = value
		}
		return r94, nil
	}(v.Eqs)
	if err != nil {
		return r, err
	}
	r.pending, err = func() (uint64, error) { return v.Pending, nil }()
	if err != nil {
		return r, err
	}
	r.pendingHigh, err = func(v95 [3]uint64) ([3]uint64, error) {
		var r95 [3]uint64
		for i := range v95 {
			item, err := func() (uint64, error) { return v95[i], nil }()
			if err != nil {
				return r95, err
			}
			r95[i] = item
		}
		return r95, nil
	}(v.PendingHigh)
	if err != nil {
		return r, err
	}
	r.userContexts, err = func(v96 []struct {
		Key   uint16
		Value bool
	}) (map[uint16]bool, error) {
		if v96 == nil {
			return nil, nil
		}
		r96 := make(map[uint16]bool, len(v96))
		for _, pair := range v96 {
			k, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r96[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r96[k] = value
		}
		return r96, nil
	}(v.UserContexts)
	if err != nil {
		return r, err
	}
	r.toolsContexts, err = func(v97 []struct {
		Key   uint16
		Value bool
	}) (map[uint16]bool, error) {
		if v97 == nil {
			return nil, nil
		}
		r97 := make(map[uint16]bool, len(v97))
		for _, pair := range v97 {
			k, err := func() (uint16, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (bool, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r97[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r97[k] = value
		}
		return r97, nil
	}(v.ToolsContexts)
	if err != nil {
		return r, err
	}
	r.userMemory, err = func(v98 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*userMemory, error) {
		if v98 == nil {
			return nil, nil
		}
		r98 := make(map[uint32]*userMemory, len(v98))
		for _, pair := range v98 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loaduserMemory(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r98[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r98[k] = value
		}
		return r98, nil
	}(v.UserMemory)
	if err != nil {
		return r, err
	}
	r.portChangePending, err = func(v99 []struct {
		Key   byte
		Value int
	}) (map[byte]*portChange, error) {
		if v99 == nil {
			return nil, nil
		}
		r99 := make(map[byte]*portChange, len(v99))
		for _, pair := range v99 {
			k, err := func() (byte, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadportChange(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r99[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r99[k] = value
		}
		return r99, nil
	}(v.PortChangePending)
	if err != nil {
		return r, err
	}
	r.linkRateMbps, err = func() (uint32, error) { return v.LinkRateMbps, nil }()
	if err != nil {
		return r, err
	}
	r.port, err = decodeportState(g, v.Port)
	if err != nil {
		return r, err
	}
	r.embedded, err = func() (bool, error) { return v.Embedded, nil }()
	if err != nil {
		return r, err
	}
	r.plane, err = func() (uint8, error) { return v.Plane, nil }()
	if err != nil {
		return r, err
	}
	r.eswitchManager, err = func() (bool, error) { return v.EswitchManager, nil }()
	if err != nil {
		return r, err
	}
	r.managedHost, err = func() (bool, error) { return v.ManagedHost, nil }()
	if err != nil {
		return r, err
	}
	r.hostEnabled, err = func() (bool, error) { return v.HostEnabled, nil }()
	if err != nil {
		return r, err
	}
	r.hostAdmin, err = func() (byte, error) { return v.HostAdmin, nil }()
	if err != nil {
		return r, err
	}
	r.remoteAdmin, err = func() (byte, error) { return v.RemoteAdmin, nil }()
	if err != nil {
		return r, err
	}
	r.hostCVLAN, err = decodecvlanPolicy(g, v.HostCVLAN)
	if err != nil {
		return r, err
	}
	r.deviceGUID, err = func() (uint64, error) { return v.DeviceGUID, nil }()
	if err != nil {
		return r, err
	}
	r.hostFactoryMAC, err = func(v100 [6]byte) ([6]byte, error) {
		var r100 [6]byte
		for i := range v100 {
			item, err := func() (byte, error) { return v100[i], nil }()
			if err != nil {
				return r100, err
			}
			r100[i] = item
		}
		return r100, nil
	}(v.HostFactoryMAC)
	if err != nil {
		return r, err
	}
	r.remoteVport, err = func() (functioncontrol.VportSnapshot, error) { return v.RemoteVport, nil }()
	if err != nil {
		return r, err
	}
	r.remoteVportPresent, err = func() (bool, error) { return v.RemoteVportPresent, nil }()
	if err != nil {
		return r, err
	}
	r.remoteVportEvents, err = func(v101 [256]byte) ([256]byte, error) {
		var r101 [256]byte
		for i := range v101 {
			item, err := func() (byte, error) { return v101[i], nil }()
			if err != nil {
				return r101, err
			}
			r101[i] = item
		}
		return r101, nil
	}(v.RemoteVportEvents)
	if err != nil {
		return r, err
	}
	r.remoteVportPending, err = func(v102 []struct {
		Key   byte
		Value int
	}) (map[byte]*eventQueue, error) {
		if v102 == nil {
			return nil, nil
		}
		r102 := make(map[byte]*eventQueue, len(v102))
		for _, pair := range v102 {
			k, err := func() (byte, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadeventQueue(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r102[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r102[k] = value
		}
		return r102, nil
	}(v.RemoteVportPending)
	if err != nil {
		return r, err
	}
	r.functionChangePending, err = func(v103 []struct {
		Key   byte
		Value int
	}) (map[byte]*eventQueue, error) {
		if v103 == nil {
			return nil, nil
		}
		r103 := make(map[byte]*eventQueue, len(v103))
		for _, pair := range v103 {
			k, err := func() (byte, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadeventQueue(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r103[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r103[k] = value
		}
		return r103, nil
	}(v.FunctionChangePending)
	if err != nil {
		return r, err
	}
	r.wireUp, err = func() (bool, error) { return v.WireUp, nil }()
	if err != nil {
		return r, err
	}
	r.managedWireQueue, err = loadmanagedWireQueue(g, v.ManagedWireQueue)
	if err != nil {
		return r, err
	}
	r.roceAddresses, err = func(v104 [128][32]byte) ([128][32]byte, error) {
		var r104 [128][32]byte
		for i := range v104 {
			item, err := func(v105 [32]byte) ([32]byte, error) {
				var r105 [32]byte
				for i := range v105 {
					item, err := func() (byte, error) { return v105[i], nil }()
					if err != nil {
						return r105, err
					}
					r105[i] = item
				}
				return r105, nil
			}(v104[i])
			if err != nil {
				return r104, err
			}
			r104[i] = item
		}
		return r104, nil
	}(v.RoceAddresses)
	if err != nil {
		return r, err
	}
	r.nextRDMAQP, err = func() (uint32, error) { return v.NextRDMAQP, nil }()
	if err != nil {
		return r, err
	}
	r.nextPCCConfigID, err = func() (uint32, error) { return v.NextPCCConfigID, nil }()
	if err != nil {
		return r, err
	}
	r.nextDPAUARID, err = func() (uint32, error) { return v.NextDPAUARID, nil }()
	if err != nil {
		return r, err
	}
	r.nextDPAOutboxID, err = func() (uint32, error) { return v.NextDPAOutboxID, nil }()
	if err != nil {
		return r, err
	}
	r.nextDPAThreadID, err = func() (uint32, error) { return v.NextDPAThreadID, nil }()
	if err != nil {
		return r, err
	}
	r.nextDPAWindowID, err = func() (uint32, error) { return v.NextDPAWindowID, nil }()
	if err != nil {
		return r, err
	}
	r.nextDPAProcessID, err = func() (uint32, error) { return v.NextDPAProcessID, nil }()
	if err != nil {
		return r, err
	}
	r.preboot, err = func() (prebootState, error) { return v.Preboot, nil }()
	if err != nil {
		return r, err
	}
	r.multiportGeneration, err = func() (uint64, error) { return v.MultiportGeneration, nil }()
	if err != nil {
		return r, err
	}
	r.remoteRootToken, err = func() (uint64, error) { return v.RemoteRootToken, nil }()
	if err != nil {
		return r, err
	}
	r.remoteRootEpoch, err = func() (uint64, error) { return v.RemoteRootEpoch, nil }()
	if err != nil {
		return r, err
	}
	r.remoteRoot, err = func() (uint32, error) { return v.RemoteRoot, nil }()
	if err != nil {
		return r, err
	}
	r.remoteRootOwner, err = func() (uint16, error) { return v.RemoteRootOwner, nil }()
	if err != nil {
		return r, err
	}
	r.multiportVportLag, err = func() (bool, error) { return v.MultiportVportLag, nil }()
	if err != nil {
		return r, err
	}
	r.multiportForward, err = loadmultiportForwarding(g, v.MultiportForward)
	if err != nil {
		return r, err
	}
	r.rdmaQPs, err = func(v106 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*rdmaQP, error) {
		if v106 == nil {
			return nil, nil
		}
		r106 := make(map[uint32]*rdmaQP, len(v106))
		for _, pair := range v106 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadrdmaQP(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r106[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r106[k] = value
		}
		return r106, nil
	}(v.RdmaQPs)
	if err != nil {
		return r, err
	}
	r.pccResponder, err = pcc.RestoreResponder(v.PccResponder)
	if err != nil {
		return r, err
	}
	r.dpaProcessEvents, err = func(v107 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*dpaProcessEvent, error) {
		if v107 == nil {
			return nil, nil
		}
		r107 := make(map[uint32]*dpaProcessEvent, len(v107))
		for _, pair := range v107 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loaddpaProcessEvent(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r107[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r107[k] = value
		}
		return r107, nil
	}(v.DpaProcessEvents)
	if err != nil {
		return r, err
	}
	r.dpaProcesses, err = dpa.LoadCheckpointProcesses(g, v.DpaProcesses)
	if err != nil {
		return r, err
	}
	r.dpaUARs, err = func(v108 []struct {
		Key   uint32
		Value checkpointdpaOutboxResource
	}) (map[uint32]dpaOutboxResource, error) {
		if v108 == nil {
			return nil, nil
		}
		r108 := make(map[uint32]dpaOutboxResource, len(v108))
		for _, pair := range v108 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := decodedpaOutboxResource(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r108[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r108[k] = value
		}
		return r108, nil
	}(v.DpaUARs)
	if err != nil {
		return r, err
	}
	r.dpaOutboxes, err = func(v109 []struct {
		Key   uint32
		Value checkpointdpaOutboxResource
	}) (map[uint32]dpaOutboxResource, error) {
		if v109 == nil {
			return nil, nil
		}
		r109 := make(map[uint32]dpaOutboxResource, len(v109))
		for _, pair := range v109 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := decodedpaOutboxResource(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r109[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r109[k] = value
		}
		return r109, nil
	}(v.DpaOutboxes)
	if err != nil {
		return r, err
	}
	r.dpaThreads, err = func(v110 []struct {
		Key   uint32
		Value checkpointdpaThreadResource
	}) (map[uint32]dpaThreadResource, error) {
		if v110 == nil {
			return nil, nil
		}
		r110 := make(map[uint32]dpaThreadResource, len(v110))
		for _, pair := range v110 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := decodedpaThreadResource(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r110[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r110[k] = value
		}
		return r110, nil
	}(v.DpaThreads)
	if err != nil {
		return r, err
	}
	r.dpaWindows, err = func(v111 []struct {
		Key   uint32
		Value checkpointdpaWindowResource
	}) (map[uint32]dpaWindowResource, error) {
		if v111 == nil {
			return nil, nil
		}
		r111 := make(map[uint32]dpaWindowResource, len(v111))
		for _, pair := range v111 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := decodedpaWindowResource(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r111[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r111[k] = value
		}
		return r111, nil
	}(v.DpaWindows)
	if err != nil {
		return r, err
	}
	r.dpaProcessIDs, err = func(v112 []struct {
		Key   uint32
		Value dpa.Handle
	}) (map[uint32]dpa.Handle, error) {
		if v112 == nil {
			return nil, nil
		}
		r112 := make(map[uint32]dpa.Handle, len(v112))
		for _, pair := range v112 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (dpa.Handle, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r112[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r112[k] = value
		}
		return r112, nil
	}(v.DpaProcessIDs)
	if err != nil {
		return r, err
	}
	r.pccConfigs, err = func(v113 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*pccConfigResource, error) {
		if v113 == nil {
			return nil, nil
		}
		r113 := make(map[uint32]*pccConfigResource, len(v113))
		for _, pair := range v113 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadpccConfigResource(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r113[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r113[k] = value
		}
		return r113, nil
	}(v.PccConfigs)
	if err != nil {
		return r, err
	}
	r.resourceLimits, err = func(v114 []struct {
		Key   string
		Value uint32
	}) (map[string]uint32, error) {
		if v114 == nil {
			return nil, nil
		}
		r114 := make(map[string]uint32, len(v114))
		for _, pair := range v114 {
			k, err := func() (string, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (uint32, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r114[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r114[k] = value
		}
		return r114, nil
	}(v.ResourceLimits)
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "Model"})
	data, err := encodeModel(g, v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeModel(g, data)
	if err != nil {
		return nil, err
	}
	v.connectX9 = value.connectX9
	v.nvSRIOV = value.nvSRIOV
	v.hostVFMax = value.hostVFMax
	v.remoteVFCount = value.remoteVFCount
	v.vfDefaultMAC = value.vfDefaultMAC
	v.vfDefaultGUID = value.vfDefaultGUID
	v.vfCount = value.vfCount
	v.vfLimit = value.vfLimit
	v.vfEnabled = value.vfEnabled
	v.vfVports = value.vfVports
	v.pccReactionPoint = value.pccReactionPoint
	v.givenPages = value.givenPages
	v.counters = value.counters
	v.vportCounterBase = value.vportCounterBase
	v.function = value.function
	v.sfSupported = value.sfSupported
	v.sfCount = value.sfCount
	v.sfLogSizeKiB = value.sfLogSizeKiB
	v.sfs = value.sfs
	v.sfEvents = value.sfEvents
	v.sfC0Pass = value.sfC0Pass
	v.pendingSFs = value.pendingSFs
	v.hwsLeaves = value.hwsLeaves
	v.resourceLife = value.resourceLife
	v.retiredSlots = value.retiredSlots
	v.flowCounters = value.flowCounters
	v.meters = value.meters
	v.tables = value.tables
	v.modifyHeaders = value.modifyHeaders
	v.ingressRoots = value.ingressRoots
	v.egressRoots = value.egressRoots
	v.managerC0Pass = value.managerC0Pass
	v.rootTable = value.rootTable
	v.txRoot = value.txRoot
	v.fdbRoot = value.fdbRoot
	v.ready = value.ready
	v.queued = value.queued
	v.blocked = value.blocked
	v.mkeys = value.mkeys
	v.mkeyPages = value.mkeyPages
	v.registeredKeys = value.registeredKeys
	v.cqs = value.cqs
	v.objects = value.objects
	v.nextNICIDs = value.nextNICIDs
	v.started = value.started
	v.queue = value.queue
	v.enabled = value.enabled
	v.issi = value.issi
	v.initialized = value.initialized
	v.hostEndian = value.hostEndian
	v.caps = value.caps
	v.nodeDescription = value.nodeDescription
	v.resources = value.resources
	v.resourceOwners = value.resourceOwners
	v.qCounters = value.qCounters
	v.qCounterOutOfBuffer = value.qCounterOutOfBuffer
	v.eqs = value.eqs
	v.pending = value.pending
	v.pendingHigh = value.pendingHigh
	v.userContexts = value.userContexts
	v.toolsContexts = value.toolsContexts
	v.userMemory = value.userMemory
	v.portChangePending = value.portChangePending
	v.linkRateMbps = value.linkRateMbps
	v.port = value.port
	v.embedded = value.embedded
	v.plane = value.plane
	v.eswitchManager = value.eswitchManager
	v.managedHost = value.managedHost
	v.hostEnabled = value.hostEnabled
	v.hostAdmin = value.hostAdmin
	v.remoteAdmin = value.remoteAdmin
	v.hostCVLAN = value.hostCVLAN
	v.deviceGUID = value.deviceGUID
	v.hostFactoryMAC = value.hostFactoryMAC
	v.remoteVport = value.remoteVport
	v.remoteVportPresent = value.remoteVportPresent
	v.remoteVportEvents = value.remoteVportEvents
	v.remoteVportPending = value.remoteVportPending
	v.functionChangePending = value.functionChangePending
	v.wireUp = value.wireUp
	v.managedWireQueue = value.managedWireQueue
	v.roceAddresses = value.roceAddresses
	v.nextRDMAQP = value.nextRDMAQP
	v.nextPCCConfigID = value.nextPCCConfigID
	v.nextDPAUARID = value.nextDPAUARID
	v.nextDPAOutboxID = value.nextDPAOutboxID
	v.nextDPAThreadID = value.nextDPAThreadID
	v.nextDPAWindowID = value.nextDPAWindowID
	v.nextDPAProcessID = value.nextDPAProcessID
	v.preboot = value.preboot
	v.multiportGeneration = value.multiportGeneration
	v.remoteRootToken = value.remoteRootToken
	v.remoteRootEpoch = value.remoteRootEpoch
	v.remoteRoot = value.remoteRoot
	v.remoteRootOwner = value.remoteRootOwner
	v.multiportVportLag = value.multiportVportLag
	v.multiportForward = value.multiportForward
	v.rdmaQPs = value.rdmaQPs
	v.pccResponder = value.pccResponder
	v.dpaProcessEvents = value.dpaProcessEvents
	v.dpaProcesses = value.dpaProcesses
	v.dpaUARs = value.dpaUARs
	v.dpaOutboxes = value.dpaOutboxes
	v.dpaThreads = value.dpaThreads
	v.dpaWindows = value.dpaWindows
	v.dpaProcessIDs = value.dpaProcessIDs
	v.pccConfigs = value.pccConfigs
	v.resourceLimits = value.resourceLimits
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	PendingArmConsumer  uint32   `json:"pendingArmConsumer"`
	PendingNotification bool     `json:"pendingNotification"`
	Dumem               uint32   `json:"dumem"`
	DpaThread           uint32   `json:"dpaThread"`
	DpaUAR              uint32   `json:"dpaUAR"`
	Umem                uint32   `json:"umem"`
	DoorbellUMEM        uint32   `json:"doorbellUMEM"`
	Doorbell            uint64   `json:"doorbell"`
	Owner               uint16   `json:"owner"`
	Context             [64]byte `json:"context"`
	Ring                dmaRing  `json:"ring"`
	Producer            uint32   `json:"producer"`
	Armed               bool     `json:"armed"`
	ArmConsumer         uint32   `json:"armConsumer"`
	ArmOutbox           int      `json:"armOutbox"`
}

func encodecompletionQueue(g *checkpointEncoder, v completionQueue) (checkpointcompletionQueue, error) {
	var r checkpointcompletionQueue
	var err error
	r.PendingArmConsumer, err = func() (uint32, error) { return v.pendingArmConsumer, nil }()
	if err != nil {
		return r, err
	}
	r.PendingNotification, err = func() (bool, error) { return v.pendingNotification, nil }()
	if err != nil {
		return r, err
	}
	r.Dumem, err = func() (uint32, error) { return v.dumem, nil }()
	if err != nil {
		return r, err
	}
	r.DpaThread, err = func() (uint32, error) { return v.dpaThread, nil }()
	if err != nil {
		return r, err
	}
	r.DpaUAR, err = func() (uint32, error) { return v.dpaUAR, nil }()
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
	r.Doorbell, err = func() (uint64, error) { return v.doorbell, nil }()
	if err != nil {
		return r, err
	}
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Context, err = func(v115 [64]byte) ([64]byte, error) {
		var r115 [64]byte
		for i := range v115 {
			item, err := func() (byte, error) { return v115[i], nil }()
			if err != nil {
				return r115, err
			}
			r115[i] = item
		}
		return r115, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.Ring, err = func() (dmaRing, error) { return v.ring, nil }()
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
	r.ArmOutbox, err = savedpaSendOutbox(g, v.armOutbox)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodecompletionQueue(g *checkpointDecoder, v checkpointcompletionQueue) (completionQueue, error) {
	var r completionQueue
	var err error
	r.pendingArmConsumer, err = func() (uint32, error) { return v.PendingArmConsumer, nil }()
	if err != nil {
		return r, err
	}
	r.pendingNotification, err = func() (bool, error) { return v.PendingNotification, nil }()
	if err != nil {
		return r, err
	}
	r.dumem, err = func() (uint32, error) { return v.Dumem, nil }()
	if err != nil {
		return r, err
	}
	r.dpaThread, err = func() (uint32, error) { return v.DpaThread, nil }()
	if err != nil {
		return r, err
	}
	r.dpaUAR, err = func() (uint32, error) { return v.DpaUAR, nil }()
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
	r.doorbell, err = func() (uint64, error) { return v.Doorbell, nil }()
	if err != nil {
		return r, err
	}
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.context, err = func(v116 [64]byte) ([64]byte, error) {
		var r116 [64]byte
		for i := range v116 {
			item, err := func() (byte, error) { return v116[i], nil }()
			if err != nil {
				return r116, err
			}
			r116[i] = item
		}
		return r116, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.ring, err = func() (dmaRing, error) { return v.Ring, nil }()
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
	r.armOutbox, err = loaddpaSendOutbox(g, v.ArmOutbox)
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodecompletionQueue(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointcvlanPolicy struct {
	Insert bool   `json:"insert"`
	Strip  bool   `json:"strip"`
	Tci    uint16 `json:"tci"`
}

func encodecvlanPolicy(g *checkpointEncoder, v cvlanPolicy) (checkpointcvlanPolicy, error) {
	var r checkpointcvlanPolicy
	var err error
	r.Insert, err = func() (bool, error) { return v.insert, nil }()
	if err != nil {
		return r, err
	}
	r.Strip, err = func() (bool, error) { return v.strip, nil }()
	if err != nil {
		return r, err
	}
	r.Tci, err = func() (uint16, error) { return v.tci, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodecvlanPolicy(g *checkpointDecoder, v checkpointcvlanPolicy) (cvlanPolicy, error) {
	var r cvlanPolicy
	var err error
	r.insert, err = func() (bool, error) { return v.Insert, nil }()
	if err != nil {
		return r, err
	}
	r.strip, err = func() (bool, error) { return v.Strip, nil }()
	if err != nil {
		return r, err
	}
	r.tci, err = func() (uint16, error) { return v.Tci, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savecvlanPolicy(g *checkpointEncoder, v *cvlanPolicy) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "cvlanPolicy"})
	data, err := encodecvlanPolicy(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadcvlanPolicy(g *checkpointDecoder, id int) (*cvlanPolicy, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "cvlanPolicy" {
		return nil, fmt.Errorf("invalid cvlanPolicy checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*cvlanPolicy)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(cvlanPolicy)
	g.values[id] = v
	var data checkpointcvlanPolicy
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodecvlanPolicy(g, data)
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
	r.Class, err = func(v117 [3]trafficCount) ([3]checkpointtrafficCount, error) {
		var r117 [3]checkpointtrafficCount
		for i := range v117 {
			item, err := encodetrafficCount(g, v117[i])
			if err != nil {
				return r117, err
			}
			r117[i] = item
		}
		return r117, nil
	}(v.class)
	if err != nil {
		return r, err
	}
	r.Priority, err = func(v118 [8]trafficCount) ([8]checkpointtrafficCount, error) {
		var r118 [8]checkpointtrafficCount
		for i := range v118 {
			item, err := encodetrafficCount(g, v118[i])
			if err != nil {
				return r118, err
			}
			r118[i] = item
		}
		return r118, nil
	}(v.priority)
	if err != nil {
		return r, err
	}
	r.Sizes, err = func(v119 [10]uint64) ([10]uint64, error) {
		var r119 [10]uint64
		for i := range v119 {
			item, err := func() (uint64, error) { return v119[i], nil }()
			if err != nil {
				return r119, err
			}
			r119[i] = item
		}
		return r119, nil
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
	r.class, err = func(v120 [3]checkpointtrafficCount) ([3]trafficCount, error) {
		var r120 [3]trafficCount
		for i := range v120 {
			item, err := decodetrafficCount(g, v120[i])
			if err != nil {
				return r120, err
			}
			r120[i] = item
		}
		return r120, nil
	}(v.Class)
	if err != nil {
		return r, err
	}
	r.priority, err = func(v121 [8]checkpointtrafficCount) ([8]trafficCount, error) {
		var r121 [8]trafficCount
		for i := range v121 {
			item, err := decodetrafficCount(g, v121[i])
			if err != nil {
				return r121, err
			}
			r121[i] = item
		}
		return r121, nil
	}(v.Priority)
	if err != nil {
		return r, err
	}
	r.sizes, err = func(v122 [10]uint64) ([10]uint64, error) {
		var r122 [10]uint64
		for i := range v122 {
			item, err := func() (uint64, error) { return v122[i], nil }()
			if err != nil {
				return r122, err
			}
			r122[i] = item
		}
		return r122, nil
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodedirectionCounters(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointdpaHostWindow struct {
	Model int    `json:"model"`
	Owner uint16 `json:"owner"`
	Pd    uint32 `json:"pd"`
}

func encodedpaHostWindow(g *checkpointEncoder, v dpaHostWindow) (checkpointdpaHostWindow, error) {
	var r checkpointdpaHostWindow
	var err error
	r.Model, err = saveModel(g, v.model)
	if err != nil {
		return r, err
	}
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Pd, err = func() (uint32, error) { return v.pd, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodedpaHostWindow(g *checkpointDecoder, v checkpointdpaHostWindow) (dpaHostWindow, error) {
	var r dpaHostWindow
	var err error
	r.model, err = loadModel(g, v.Model)
	if err != nil {
		return r, err
	}
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.pd, err = func() (uint32, error) { return v.Pd, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savedpaHostWindow(g *checkpointEncoder, v *dpaHostWindow) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "dpaHostWindow"})
	data, err := encodedpaHostWindow(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loaddpaHostWindow(g *checkpointDecoder, id int) (*dpaHostWindow, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "dpaHostWindow" {
		return nil, fmt.Errorf("invalid dpaHostWindow checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*dpaHostWindow)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(dpaHostWindow)
	g.values[id] = v
	var data checkpointdpaHostWindow
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodedpaHostWindow(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointdpaOutboxResource struct {
	PccEnabled bool       `json:"pccEnabled"`
	Pcc        int        `json:"pcc"`
	Owner      uint16     `json:"owner"`
	Process    dpa.Handle `json:"process"`
	Uar        uint32     `json:"uar"`
}

func encodedpaOutboxResource(g *checkpointEncoder, v dpaOutboxResource) (checkpointdpaOutboxResource, error) {
	var r checkpointdpaOutboxResource
	var err error
	r.PccEnabled, err = func() (bool, error) { return v.pccEnabled, nil }()
	if err != nil {
		return r, err
	}
	r.Pcc, err = savepccRateBinding(g, v.pcc)
	if err != nil {
		return r, err
	}
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Process, err = func() (dpa.Handle, error) { return v.process, nil }()
	if err != nil {
		return r, err
	}
	r.Uar, err = func() (uint32, error) { return v.uar, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodedpaOutboxResource(g *checkpointDecoder, v checkpointdpaOutboxResource) (dpaOutboxResource, error) {
	var r dpaOutboxResource
	var err error
	r.pccEnabled, err = func() (bool, error) { return v.PccEnabled, nil }()
	if err != nil {
		return r, err
	}
	r.pcc, err = loadpccRateBinding(g, v.Pcc)
	if err != nil {
		return r, err
	}
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.process, err = func() (dpa.Handle, error) { return v.Process, nil }()
	if err != nil {
		return r, err
	}
	r.uar, err = func() (uint32, error) { return v.Uar, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savedpaOutboxResource(g *checkpointEncoder, v *dpaOutboxResource) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "dpaOutboxResource"})
	data, err := encodedpaOutboxResource(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loaddpaOutboxResource(g *checkpointDecoder, id int) (*dpaOutboxResource, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "dpaOutboxResource" {
		return nil, fmt.Errorf("invalid dpaOutboxResource checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*dpaOutboxResource)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(dpaOutboxResource)
	g.values[id] = v
	var data checkpointdpaOutboxResource
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodedpaOutboxResource(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointdpaProcessEvent struct {
	Process dpa.Handle `json:"process"`
	Queues  []struct {
		Key   byte
		Value int
	} `json:"queues"`
}

func encodedpaProcessEvent(g *checkpointEncoder, v dpaProcessEvent) (checkpointdpaProcessEvent, error) {
	var r checkpointdpaProcessEvent
	var err error
	r.Process, err = func() (dpa.Handle, error) { return v.process, nil }()
	if err != nil {
		return r, err
	}
	r.Queues, err = func(v123 map[byte]*eventQueue) ([]struct {
		Key   byte
		Value int
	}, error) {
		if v123 == nil {
			return nil, nil
		}
		r123 := make([]struct {
			Key   byte
			Value int
		}, 0, len(v123))
		for key, value := range v123 {
			k, err := func() (byte, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveeventQueue(g, value)
			if err != nil {
				return nil, err
			}
			r123 = append(r123, struct {
				Key   byte
				Value int
			}{k, val})
		}
		return r123, nil
	}(v.queues)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodedpaProcessEvent(g *checkpointDecoder, v checkpointdpaProcessEvent) (dpaProcessEvent, error) {
	var r dpaProcessEvent
	var err error
	r.process, err = func() (dpa.Handle, error) { return v.Process, nil }()
	if err != nil {
		return r, err
	}
	r.queues, err = func(v124 []struct {
		Key   byte
		Value int
	}) (map[byte]*eventQueue, error) {
		if v124 == nil {
			return nil, nil
		}
		r124 := make(map[byte]*eventQueue, len(v124))
		for _, pair := range v124 {
			k, err := func() (byte, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadeventQueue(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r124[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r124[k] = value
		}
		return r124, nil
	}(v.Queues)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savedpaProcessEvent(g *checkpointEncoder, v *dpaProcessEvent) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "dpaProcessEvent"})
	data, err := encodedpaProcessEvent(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loaddpaProcessEvent(g *checkpointDecoder, id int) (*dpaProcessEvent, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "dpaProcessEvent" {
		return nil, fmt.Errorf("invalid dpaProcessEvent checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*dpaProcessEvent)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(dpaProcessEvent)
	g.values[id] = v
	var data checkpointdpaProcessEvent
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodedpaProcessEvent(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointdpaSendOutbox struct {
	Model         int        `json:"model"`
	Owner         uint16     `json:"owner"`
	Process       dpa.Handle `json:"process"`
	Configuration uint32     `json:"configuration"`
	Uar           uint32     `json:"uar"`
	Pending       bool       `json:"pending"`
}

func encodedpaSendOutbox(g *checkpointEncoder, v dpaSendOutbox) (checkpointdpaSendOutbox, error) {
	var r checkpointdpaSendOutbox
	var err error
	r.Model, err = saveModel(g, v.model)
	if err != nil {
		return r, err
	}
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Process, err = func() (dpa.Handle, error) { return v.process, nil }()
	if err != nil {
		return r, err
	}
	r.Configuration, err = func() (uint32, error) { return v.configuration, nil }()
	if err != nil {
		return r, err
	}
	r.Uar, err = func() (uint32, error) { return v.uar, nil }()
	if err != nil {
		return r, err
	}
	r.Pending, err = func() (bool, error) { return v.pending, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodedpaSendOutbox(g *checkpointDecoder, v checkpointdpaSendOutbox) (dpaSendOutbox, error) {
	var r dpaSendOutbox
	var err error
	r.model, err = loadModel(g, v.Model)
	if err != nil {
		return r, err
	}
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.process, err = func() (dpa.Handle, error) { return v.Process, nil }()
	if err != nil {
		return r, err
	}
	r.configuration, err = func() (uint32, error) { return v.Configuration, nil }()
	if err != nil {
		return r, err
	}
	r.uar, err = func() (uint32, error) { return v.Uar, nil }()
	if err != nil {
		return r, err
	}
	r.pending, err = func() (bool, error) { return v.Pending, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savedpaSendOutbox(g *checkpointEncoder, v *dpaSendOutbox) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "dpaSendOutbox"})
	data, err := encodedpaSendOutbox(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loaddpaSendOutbox(g *checkpointDecoder, id int) (*dpaSendOutbox, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "dpaSendOutbox" {
		return nil, fmt.Errorf("invalid dpaSendOutbox checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*dpaSendOutbox)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(dpaSendOutbox)
	g.values[id] = v
	var data checkpointdpaSendOutbox
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodedpaSendOutbox(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointdpaThreadResource struct {
	Owner   uint16     `json:"owner"`
	Process dpa.Handle `json:"process"`
	State   int        `json:"state"`
}

func encodedpaThreadResource(g *checkpointEncoder, v dpaThreadResource) (checkpointdpaThreadResource, error) {
	var r checkpointdpaThreadResource
	var err error
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Process, err = func() (dpa.Handle, error) { return v.process, nil }()
	if err != nil {
		return r, err
	}
	r.State, err = dpa.SaveCheckpointThread(g, v.state)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodedpaThreadResource(g *checkpointDecoder, v checkpointdpaThreadResource) (dpaThreadResource, error) {
	var r dpaThreadResource
	var err error
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.process, err = func() (dpa.Handle, error) { return v.Process, nil }()
	if err != nil {
		return r, err
	}
	r.state, err = dpa.LoadCheckpointThread(g, v.State)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savedpaThreadResource(g *checkpointEncoder, v *dpaThreadResource) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "dpaThreadResource"})
	data, err := encodedpaThreadResource(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loaddpaThreadResource(g *checkpointDecoder, id int) (*dpaThreadResource, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "dpaThreadResource" {
		return nil, fmt.Errorf("invalid dpaThreadResource checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*dpaThreadResource)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(dpaThreadResource)
	g.values[id] = v
	var data checkpointdpaThreadResource
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodedpaThreadResource(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointdpaWindowResource struct {
	Owner   uint16     `json:"owner"`
	Pd      uint32     `json:"pd"`
	Process dpa.Handle `json:"process"`
}

func encodedpaWindowResource(g *checkpointEncoder, v dpaWindowResource) (checkpointdpaWindowResource, error) {
	var r checkpointdpaWindowResource
	var err error
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Pd, err = func() (uint32, error) { return v.pd, nil }()
	if err != nil {
		return r, err
	}
	r.Process, err = func() (dpa.Handle, error) { return v.process, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodedpaWindowResource(g *checkpointDecoder, v checkpointdpaWindowResource) (dpaWindowResource, error) {
	var r dpaWindowResource
	var err error
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.pd, err = func() (uint32, error) { return v.Pd, nil }()
	if err != nil {
		return r, err
	}
	r.process, err = func() (dpa.Handle, error) { return v.Process, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savedpaWindowResource(g *checkpointEncoder, v *dpaWindowResource) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "dpaWindowResource"})
	data, err := encodedpaWindowResource(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loaddpaWindowResource(g *checkpointDecoder, id int) (*dpaWindowResource, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "dpaWindowResource" {
		return nil, fmt.Errorf("invalid dpaWindowResource checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*dpaWindowResource)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(dpaWindowResource)
	g.values[id] = v
	var data checkpointdpaWindowResource
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodedpaWindowResource(g, data)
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	Pages     []uint64  `json:"Pages"`
	PageShift uint      `json:"PageShift"`
	LogSize   uint      `json:"LogSize"`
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
	r.Context, err = func(v125 [64]byte) ([64]byte, error) {
		var r125 [64]byte
		for i := range v125 {
			item, err := func() (byte, error) { return v125[i], nil }()
			if err != nil {
				return r125, err
			}
			r125[i] = item
		}
		return r125, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.Pages, err = func(v126 []uint64) ([]uint64, error) {
		if v126 == nil {
			return nil, nil
		}
		r126 := make([]uint64, len(v126))
		for i := range v126 {
			item, err := func() (uint64, error) { return v126[i], nil }()
			if err != nil {
				return r126, err
			}
			r126[i] = item
		}
		return r126, nil
	}(v.Pages)
	if err != nil {
		return r, err
	}
	r.PageShift, err = func() (uint, error) { return v.PageShift, nil }()
	if err != nil {
		return r, err
	}
	r.LogSize, err = func() (uint, error) { return v.LogSize, nil }()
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
	r.Mask, err = func(v127 [4]uint64) ([4]uint64, error) {
		var r127 [4]uint64
		for i := range v127 {
			item, err := func() (uint64, error) { return v127[i], nil }()
			if err != nil {
				return r127, err
			}
			r127[i] = item
		}
		return r127, nil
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
	r.context, err = func(v128 [64]byte) ([64]byte, error) {
		var r128 [64]byte
		for i := range v128 {
			item, err := func() (byte, error) { return v128[i], nil }()
			if err != nil {
				return r128, err
			}
			r128[i] = item
		}
		return r128, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.Pages, err = func(v129 []uint64) ([]uint64, error) {
		if v129 == nil {
			return nil, nil
		}
		r129 := make([]uint64, len(v129))
		for i := range v129 {
			item, err := func() (uint64, error) { return v129[i], nil }()
			if err != nil {
				return r129, err
			}
			r129[i] = item
		}
		return r129, nil
	}(v.Pages)
	if err != nil {
		return r, err
	}
	r.PageShift, err = func() (uint, error) { return v.PageShift, nil }()
	if err != nil {
		return r, err
	}
	r.LogSize, err = func() (uint, error) { return v.LogSize, nil }()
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
	r.mask, err = func(v130 [4]uint64) ([4]uint64, error) {
		var r130 [4]uint64
		for i := range v130 {
			item, err := func() (uint64, error) { return v130[i], nil }()
			if err != nil {
				return r130, err
			}
			r130[i] = item
		}
		return r130, nil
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	MultiportSetupSession [2]uint64 `json:"multiportSetupSession"`
	KernelMultiportSetup  bool      `json:"kernelMultiportSetup"`
	DestinationOwner      uint16    `json:"destinationOwner"`
	TargetLease           uint64    `json:"targetLease"`
	ForeignGeneration     uint64    `json:"foreignGeneration"`
	Meter                 int       `json:"meter"`
	ActionSTE             int       `json:"actionSTE"`
	FdbRX                 bool      `json:"fdbRX"`
	Tag                   *uint32   `json:"tag"`
	VxlanDecap            int       `json:"vxlanDecap"`
	VlanPushHWS           int       `json:"vlanPushHWS"`
	VlanPop               int       `json:"vlanPop"`
	EtherType             int       `json:"etherType"`
	Metadata              int       `json:"metadata"`
	Pattern               int       `json:"pattern"`
	HeaderInsert          int       `json:"headerInsert"`
	Reparse               bool      `json:"reparse"`
	Branches              []uint32  `json:"branches"`
	VlanPush              uint32    `json:"vlanPush"`
	VlanPush2             uint32    `json:"vlanPush2"`
	ModifyHeader          uint32    `json:"modifyHeader"`
	Counter               uint32    `json:"counter"`
	Group                 uint32    `json:"group"`
	Value                 []byte    `json:"value"`
	Action                uint64    `json:"action"`
	Destination           uint32    `json:"destination"`
	DestinationEpoch      uint64    `json:"destinationEpoch"`
	FlowTag               uint32    `json:"flowTag"`
	Kind                  byte      `json:"kind"`
}

func encodeflowEntry(g *checkpointEncoder, v flowEntry) (checkpointflowEntry, error) {
	var r checkpointflowEntry
	var err error
	r.MultiportSetupSession, err = func(v131 [2]uint64) ([2]uint64, error) {
		var r131 [2]uint64
		for i := range v131 {
			item, err := func() (uint64, error) { return v131[i], nil }()
			if err != nil {
				return r131, err
			}
			r131[i] = item
		}
		return r131, nil
	}(v.multiportSetupSession)
	if err != nil {
		return r, err
	}
	r.KernelMultiportSetup, err = func() (bool, error) { return v.kernelMultiportSetup, nil }()
	if err != nil {
		return r, err
	}
	r.DestinationOwner, err = func() (uint16, error) { return v.destinationOwner, nil }()
	if err != nil {
		return r, err
	}
	r.TargetLease, err = func() (uint64, error) { return v.targetLease, nil }()
	if err != nil {
		return r, err
	}
	r.ForeignGeneration, err = func() (uint64, error) { return v.foreignGeneration, nil }()
	if err != nil {
		return r, err
	}
	r.Meter, err = savemeterAction(g, v.meter)
	if err != nil {
		return r, err
	}
	r.ActionSTE, err = saveactionSTEJump(g, v.actionSTE)
	if err != nil {
		return r, err
	}
	r.FdbRX, err = func() (bool, error) { return v.fdbRX, nil }()
	if err != nil {
		return r, err
	}
	r.Tag, err = func(v132 *uint32) (*uint32, error) {
		if v132 == nil {
			return nil, nil
		}
		item, err := func() (uint32, error) { return *v132, nil }()
		if err != nil {
			return nil, err
		}
		return &item, nil
	}(v.tag)
	if err != nil {
		return r, err
	}
	r.VxlanDecap, err = savevxlanDecapEdit(g, v.vxlanDecap)
	if err != nil {
		return r, err
	}
	r.VlanPushHWS, err = savevlanPushEdit(g, v.vlanPushHWS)
	if err != nil {
		return r, err
	}
	r.VlanPop, err = savevlanPopEdit(g, v.vlanPop)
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
	r.Branches, err = func(v133 []uint32) ([]uint32, error) {
		if v133 == nil {
			return nil, nil
		}
		r133 := make([]uint32, len(v133))
		for i := range v133 {
			item, err := func() (uint32, error) { return v133[i], nil }()
			if err != nil {
				return r133, err
			}
			r133[i] = item
		}
		return r133, nil
	}(v.branches)
	if err != nil {
		return r, err
	}
	r.VlanPush, err = func() (uint32, error) { return v.vlanPush, nil }()
	if err != nil {
		return r, err
	}
	r.VlanPush2, err = func() (uint32, error) { return v.vlanPush2, nil }()
	if err != nil {
		return r, err
	}
	r.ModifyHeader, err = func() (uint32, error) { return v.modifyHeader, nil }()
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
	r.Value, err = func(v134 []byte) ([]byte, error) {
		if v134 == nil {
			return nil, nil
		}
		r134 := make([]byte, len(v134))
		for i := range v134 {
			item, err := func() (byte, error) { return v134[i], nil }()
			if err != nil {
				return r134, err
			}
			r134[i] = item
		}
		return r134, nil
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
	r.DestinationEpoch, err = func() (uint64, error) { return v.destinationEpoch, nil }()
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
	return r, nil
}
func decodeflowEntry(g *checkpointDecoder, v checkpointflowEntry) (flowEntry, error) {
	var r flowEntry
	var err error
	r.multiportSetupSession, err = func(v135 [2]uint64) ([2]uint64, error) {
		var r135 [2]uint64
		for i := range v135 {
			item, err := func() (uint64, error) { return v135[i], nil }()
			if err != nil {
				return r135, err
			}
			r135[i] = item
		}
		return r135, nil
	}(v.MultiportSetupSession)
	if err != nil {
		return r, err
	}
	r.kernelMultiportSetup, err = func() (bool, error) { return v.KernelMultiportSetup, nil }()
	if err != nil {
		return r, err
	}
	r.destinationOwner, err = func() (uint16, error) { return v.DestinationOwner, nil }()
	if err != nil {
		return r, err
	}
	r.targetLease, err = func() (uint64, error) { return v.TargetLease, nil }()
	if err != nil {
		return r, err
	}
	r.foreignGeneration, err = func() (uint64, error) { return v.ForeignGeneration, nil }()
	if err != nil {
		return r, err
	}
	r.meter, err = loadmeterAction(g, v.Meter)
	if err != nil {
		return r, err
	}
	r.actionSTE, err = loadactionSTEJump(g, v.ActionSTE)
	if err != nil {
		return r, err
	}
	r.fdbRX, err = func() (bool, error) { return v.FdbRX, nil }()
	if err != nil {
		return r, err
	}
	r.tag, err = func(v136 *uint32) (*uint32, error) {
		if v136 == nil {
			return nil, nil
		}
		item, err := func() (uint32, error) { return *v136, nil }()
		if err != nil {
			return nil, err
		}
		return &item, nil
	}(v.Tag)
	if err != nil {
		return r, err
	}
	r.vxlanDecap, err = loadvxlanDecapEdit(g, v.VxlanDecap)
	if err != nil {
		return r, err
	}
	r.vlanPushHWS, err = loadvlanPushEdit(g, v.VlanPushHWS)
	if err != nil {
		return r, err
	}
	r.vlanPop, err = loadvlanPopEdit(g, v.VlanPop)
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
	r.branches, err = func(v137 []uint32) ([]uint32, error) {
		if v137 == nil {
			return nil, nil
		}
		r137 := make([]uint32, len(v137))
		for i := range v137 {
			item, err := func() (uint32, error) { return v137[i], nil }()
			if err != nil {
				return r137, err
			}
			r137[i] = item
		}
		return r137, nil
	}(v.Branches)
	if err != nil {
		return r, err
	}
	r.vlanPush, err = func() (uint32, error) { return v.VlanPush, nil }()
	if err != nil {
		return r, err
	}
	r.vlanPush2, err = func() (uint32, error) { return v.VlanPush2, nil }()
	if err != nil {
		return r, err
	}
	r.modifyHeader, err = func() (uint32, error) { return v.ModifyHeader, nil }()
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
	r.value, err = func(v138 []byte) ([]byte, error) {
		if v138 == nil {
			return nil, nil
		}
		r138 := make([]byte, len(v138))
		for i := range v138 {
			item, err := func() (byte, error) { return v138[i], nil }()
			if err != nil {
				return r138, err
			}
			r138[i] = item
		}
		return r138, nil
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
	r.destinationEpoch, err = func() (uint64, error) { return v.DestinationEpoch, nil }()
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
	return r, nil
}
func saveflowEntry(g *checkpointEncoder, v *flowEntry) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	Now    time.Time `json:"now"`
	Meters []struct {
		Key   int
		Value [2]checkpointmeterCredit
	} `json:"meters"`
	Metadata     [32]byte `json:"metadata"`
	RegisterB    uint32   `json:"registerB"`
	FlowTag      uint32   `json:"flowTag"`
	FirstCounter int      `json:"firstCounter"`
	Counters     []int    `json:"counters"`
	Octets       uint64   `json:"octets"`
}

func encodeflowEvaluation(g *checkpointEncoder, v flowEvaluation) (checkpointflowEvaluation, error) {
	var r checkpointflowEvaluation
	var err error
	r.Now, err = func() (time.Time, error) { return v.now, nil }()
	if err != nil {
		return r, err
	}
	r.Meters, err = func(v139 map[*meterObject][2]meterCredit) ([]struct {
		Key   int
		Value [2]checkpointmeterCredit
	}, error) {
		if v139 == nil {
			return nil, nil
		}
		r139 := make([]struct {
			Key   int
			Value [2]checkpointmeterCredit
		}, 0, len(v139))
		for key, value := range v139 {
			k, err := savemeterObject(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func(v140 [2]meterCredit) ([2]checkpointmeterCredit, error) {
				var r140 [2]checkpointmeterCredit
				for i := range v140 {
					item, err := encodemeterCredit(g, v140[i])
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
				Key   int
				Value [2]checkpointmeterCredit
			}{k, val})
		}
		return r139, nil
	}(v.meters)
	if err != nil {
		return r, err
	}
	r.Metadata, err = func(v141 [32]byte) ([32]byte, error) {
		var r141 [32]byte
		for i := range v141 {
			item, err := func() (byte, error) { return v141[i], nil }()
			if err != nil {
				return r141, err
			}
			r141[i] = item
		}
		return r141, nil
	}(v.metadata)
	if err != nil {
		return r, err
	}
	r.RegisterB, err = func() (uint32, error) { return v.registerB, nil }()
	if err != nil {
		return r, err
	}
	r.FlowTag, err = func() (uint32, error) { return v.flowTag, nil }()
	if err != nil {
		return r, err
	}
	r.FirstCounter, err = saveflowCounter(g, v.firstCounter)
	if err != nil {
		return r, err
	}
	r.Counters, err = func(v142 []*flowCounter) ([]int, error) {
		if v142 == nil {
			return nil, nil
		}
		r142 := make([]int, len(v142))
		for i := range v142 {
			item, err := saveflowCounter(g, v142[i])
			if err != nil {
				return r142, err
			}
			r142[i] = item
		}
		return r142, nil
	}(v.counters)
	if err != nil {
		return r, err
	}
	r.Octets, err = func() (uint64, error) { return v.octets, nil }()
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
	r.meters, err = func(v143 []struct {
		Key   int
		Value [2]checkpointmeterCredit
	}) (map[*meterObject][2]meterCredit, error) {
		if v143 == nil {
			return nil, nil
		}
		r143 := make(map[*meterObject][2]meterCredit, len(v143))
		for _, pair := range v143 {
			k, err := loadmeterObject(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func(v144 [2]checkpointmeterCredit) ([2]meterCredit, error) {
				var r144 [2]meterCredit
				for i := range v144 {
					item, err := decodemeterCredit(g, v144[i])
					if err != nil {
						return r144, err
					}
					r144[i] = item
				}
				return r144, nil
			}(pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r143[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r143[k] = value
		}
		return r143, nil
	}(v.Meters)
	if err != nil {
		return r, err
	}
	r.metadata, err = func(v145 [32]byte) ([32]byte, error) {
		var r145 [32]byte
		for i := range v145 {
			item, err := func() (byte, error) { return v145[i], nil }()
			if err != nil {
				return r145, err
			}
			r145[i] = item
		}
		return r145, nil
	}(v.Metadata)
	if err != nil {
		return r, err
	}
	r.registerB, err = func() (uint32, error) { return v.RegisterB, nil }()
	if err != nil {
		return r, err
	}
	r.flowTag, err = func() (uint32, error) { return v.FlowTag, nil }()
	if err != nil {
		return r, err
	}
	r.firstCounter, err = loadflowCounter(g, v.FirstCounter)
	if err != nil {
		return r, err
	}
	r.counters, err = func(v146 []int) ([]*flowCounter, error) {
		if v146 == nil {
			return nil, nil
		}
		r146 := make([]*flowCounter, len(v146))
		for i := range v146 {
			item, err := loadflowCounter(g, v146[i])
			if err != nil {
				return r146, err
			}
			r146[i] = item
		}
		return r146, nil
	}(v.Counters)
	if err != nil {
		return r, err
	}
	r.octets, err = func() (uint64, error) { return v.Octets, nil }()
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	r.Mask, err = func(v147 []byte) ([]byte, error) {
		if v147 == nil {
			return nil, nil
		}
		r147 := make([]byte, len(v147))
		for i := range v147 {
			item, err := func() (byte, error) { return v147[i], nil }()
			if err != nil {
				return r147, err
			}
			r147[i] = item
		}
		return r147, nil
	}(v.mask)
	if err != nil {
		return r, err
	}
	r.Words, err = func(v148 []int) ([]int, error) {
		if v148 == nil {
			return nil, nil
		}
		r148 := make([]int, len(v148))
		for i := range v148 {
			item, err := func() (int, error) { return v148[i], nil }()
			if err != nil {
				return r148, err
			}
			r148[i] = item
		}
		return r148, nil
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
	r.mask, err = func(v149 []byte) ([]byte, error) {
		if v149 == nil {
			return nil, nil
		}
		r149 := make([]byte, len(v149))
		for i := range v149 {
			item, err := func() (byte, error) { return v149[i], nil }()
			if err != nil {
				return r149, err
			}
			r149[i] = item
		}
		return r149, nil
	}(v.Mask)
	if err != nil {
		return r, err
	}
	r.words, err = func(v150 []int) ([]int, error) {
		if v150 == nil {
			return nil, nil
		}
		r150 := make([]int, len(v150))
		for i := range v150 {
			item, err := func() (int, error) { return v150[i], nil }()
			if err != nil {
				return r150, err
			}
			r150[i] = item
		}
		return r150, nil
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeflowGroup(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointflowTable struct {
	LagDemuxGeneration uint64    `json:"lagDemuxGeneration"`
	LagDemux           bool      `json:"lagDemux"`
	Rtc                bool      `json:"rtc"`
	Rtcs               [2]uint32 `json:"rtcs"`
	Owner              uint16    `json:"owner"`
	Kind               byte      `json:"kind"`
	Vport              uint16    `json:"vport"`
	Context            []byte    `json:"context"`
	Groups             []struct {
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
	r.LagDemuxGeneration, err = func() (uint64, error) { return v.lagDemuxGeneration, nil }()
	if err != nil {
		return r, err
	}
	r.LagDemux, err = func() (bool, error) { return v.lagDemux, nil }()
	if err != nil {
		return r, err
	}
	r.Rtc, err = func() (bool, error) { return v.rtc, nil }()
	if err != nil {
		return r, err
	}
	r.Rtcs, err = func(v151 [2]uint32) ([2]uint32, error) {
		var r151 [2]uint32
		for i := range v151 {
			item, err := func() (uint32, error) { return v151[i], nil }()
			if err != nil {
				return r151, err
			}
			r151[i] = item
		}
		return r151, nil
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
	r.Context, err = func(v152 []byte) ([]byte, error) {
		if v152 == nil {
			return nil, nil
		}
		r152 := make([]byte, len(v152))
		for i := range v152 {
			item, err := func() (byte, error) { return v152[i], nil }()
			if err != nil {
				return r152, err
			}
			r152[i] = item
		}
		return r152, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.Groups, err = func(v153 map[uint32]*flowGroup) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v153 == nil {
			return nil, nil
		}
		r153 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v153))
		for key, value := range v153 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveflowGroup(g, value)
			if err != nil {
				return nil, err
			}
			r153 = append(r153, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r153, nil
	}(v.groups)
	if err != nil {
		return r, err
	}
	r.Entries, err = func(v154 map[uint32]*flowEntry) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v154 == nil {
			return nil, nil
		}
		r154 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v154))
		for key, value := range v154 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveflowEntry(g, value)
			if err != nil {
				return nil, err
			}
			r154 = append(r154, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r154, nil
	}(v.entries)
	if err != nil {
		return r, err
	}
	r.Indices, err = func(v155 []uint32) ([]uint32, error) {
		if v155 == nil {
			return nil, nil
		}
		r155 := make([]uint32, len(v155))
		for i := range v155 {
			item, err := func() (uint32, error) { return v155[i], nil }()
			if err != nil {
				return r155, err
			}
			r155[i] = item
		}
		return r155, nil
	}(v.indices)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeflowTable(g *checkpointDecoder, v checkpointflowTable) (flowTable, error) {
	var r flowTable
	var err error
	r.lagDemuxGeneration, err = func() (uint64, error) { return v.LagDemuxGeneration, nil }()
	if err != nil {
		return r, err
	}
	r.lagDemux, err = func() (bool, error) { return v.LagDemux, nil }()
	if err != nil {
		return r, err
	}
	r.rtc, err = func() (bool, error) { return v.Rtc, nil }()
	if err != nil {
		return r, err
	}
	r.rtcs, err = func(v156 [2]uint32) ([2]uint32, error) {
		var r156 [2]uint32
		for i := range v156 {
			item, err := func() (uint32, error) { return v156[i], nil }()
			if err != nil {
				return r156, err
			}
			r156[i] = item
		}
		return r156, nil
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
	r.context, err = func(v157 []byte) ([]byte, error) {
		if v157 == nil {
			return nil, nil
		}
		r157 := make([]byte, len(v157))
		for i := range v157 {
			item, err := func() (byte, error) { return v157[i], nil }()
			if err != nil {
				return r157, err
			}
			r157[i] = item
		}
		return r157, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.groups, err = func(v158 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*flowGroup, error) {
		if v158 == nil {
			return nil, nil
		}
		r158 := make(map[uint32]*flowGroup, len(v158))
		for _, pair := range v158 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadflowGroup(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r158[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r158[k] = value
		}
		return r158, nil
	}(v.Groups)
	if err != nil {
		return r, err
	}
	r.entries, err = func(v159 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*flowEntry, error) {
		if v159 == nil {
			return nil, nil
		}
		r159 := make(map[uint32]*flowEntry, len(v159))
		for _, pair := range v159 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadflowEntry(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r159[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r159[k] = value
		}
		return r159, nil
	}(v.Entries)
	if err != nil {
		return r, err
	}
	r.indices, err = func(v160 []uint32) ([]uint32, error) {
		if v160 == nil {
			return nil, nil
		}
		r160 := make([]uint32, len(v160))
		for i := range v160 {
			item, err := func() (uint32, error) { return v160[i], nil }()
			if err != nil {
				return r160, err
			}
			r160[i] = item
		}
		return r160, nil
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	r.Frame, err = func(v161 []byte) ([]byte, error) {
		if v161 == nil {
			return nil, nil
		}
		r161 := make([]byte, len(v161))
		for i := range v161 {
			item, err := func() (byte, error) { return v161[i], nil }()
			if err != nil {
				return r161, err
			}
			r161[i] = item
		}
		return r161, nil
	}(v.frame)
	if err != nil {
		return r, err
	}
	r.Match, err = func(v162 [512]byte) ([512]byte, error) {
		var r162 [512]byte
		for i := range v162 {
			item, err := func() (byte, error) { return v162[i], nil }()
			if err != nil {
				return r162, err
			}
			r162[i] = item
		}
		return r162, nil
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
	r.frame, err = func(v163 []byte) ([]byte, error) {
		if v163 == nil {
			return nil, nil
		}
		r163 := make([]byte, len(v163))
		for i := range v163 {
			item, err := func() (byte, error) { return v163[i], nil }()
			if err != nil {
				return r163, err
			}
			r163[i] = item
		}
		return r163, nil
	}(v.Frame)
	if err != nil {
		return r, err
	}
	r.match, err = func(v164 [512]byte) ([512]byte, error) {
		var r164 [512]byte
		for i := range v164 {
			item, err := func() (byte, error) { return v164[i], nil }()
			if err != nil {
				return r164, err
			}
			r164[i] = item
		}
		return r164, nil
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	Size     uint32 `json:"size"`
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
	r.Size, err = func() (uint32, error) { return v.size, nil }()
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
	r.size, err = func() (uint32, error) { return v.Size, nil }()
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeheaderInsertEdit(g, data)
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
	Retired bool                `json:"retired"`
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
	r.Offsets, err = func(v165 [5]uint32) ([5]uint32, error) {
		var r165 [5]uint32
		for i := range v165 {
			item, err := func() (uint32, error) { return v165[i], nil }()
			if err != nil {
				return r165, err
			}
			r165[i] = item
		}
		return r165, nil
	}(v.offsets)
	if err != nil {
		return r, err
	}
	r.Used, err = func() (uint8, error) { return v.used, nil }()
	if err != nil {
		return r, err
	}
	r.Retired, err = func() (bool, error) { return v.retired, nil }()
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
	r.offsets, err = func(v166 [5]uint32) ([5]uint32, error) {
		var r166 [5]uint32
		for i := range v166 {
			item, err := func() (uint32, error) { return v166[i], nil }()
			if err != nil {
				return r166, err
			}
			r166[i] = item
		}
		return r166, nil
	}(v.Offsets)
	if err != nil {
		return r, err
	}
	r.used, err = func() (uint8, error) { return v.Used, nil }()
	if err != nil {
		return r, err
	}
	r.retired, err = func() (bool, error) { return v.Retired, nil }()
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	r.Context, err = func(v167 [128]byte) ([128]byte, error) {
		var r167 [128]byte
		for i := range v167 {
			item, err := func() (byte, error) { return v167[i], nil }()
			if err != nil {
				return r167, err
			}
			r167[i] = item
		}
		return r167, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.ArgData, err = func(v168 []byte) ([]byte, error) {
		if v168 == nil {
			return nil, nil
		}
		r168 := make([]byte, len(v168))
		for i := range v168 {
			item, err := func() (byte, error) { return v168[i], nil }()
			if err != nil {
				return r168, err
			}
			r168[i] = item
		}
		return r168, nil
	}(v.argData)
	if err != nil {
		return r, err
	}
	r.Pattern, err = func(v169 [][8]byte) ([][8]byte, error) {
		if v169 == nil {
			return nil, nil
		}
		r169 := make([][8]byte, len(v169))
		for i := range v169 {
			item, err := func(v170 [8]byte) ([8]byte, error) {
				var r170 [8]byte
				for i := range v170 {
					item, err := func() (byte, error) { return v170[i], nil }()
					if err != nil {
						return r170, err
					}
					r170[i] = item
				}
				return r170, nil
			}(v169[i])
			if err != nil {
				return r169, err
			}
			r169[i] = item
		}
		return r169, nil
	}(v.pattern)
	if err != nil {
		return r, err
	}
	r.Actions, err = func(v171 map[uint32][128]byte) ([]struct {
		Key   uint32
		Value [128]byte
	}, error) {
		if v171 == nil {
			return nil, nil
		}
		r171 := make([]struct {
			Key   uint32
			Value [128]byte
		}, 0, len(v171))
		for key, value := range v171 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func(v172 [128]byte) ([128]byte, error) {
				var r172 [128]byte
				for i := range v172 {
					item, err := func() (byte, error) { return v172[i], nil }()
					if err != nil {
						return r172, err
					}
					r172[i] = item
				}
				return r172, nil
			}(value)
			if err != nil {
				return nil, err
			}
			r171 = append(r171, struct {
				Key   uint32
				Value [128]byte
			}{k, val})
		}
		return r171, nil
	}(v.actions)
	if err != nil {
		return r, err
	}
	r.Entries, err = func(v173 map[[44]byte]*hwsEntry) ([]struct {
		Key   [44]byte
		Value int
	}, error) {
		if v173 == nil {
			return nil, nil
		}
		r173 := make([]struct {
			Key   [44]byte
			Value int
		}, 0, len(v173))
		for key, value := range v173 {
			k, err := func(v174 [44]byte) ([44]byte, error) {
				var r174 [44]byte
				for i := range v174 {
					item, err := func() (byte, error) { return v174[i], nil }()
					if err != nil {
						return r174, err
					}
					r174[i] = item
				}
				return r174, nil
			}(key)
			if err != nil {
				return nil, err
			}
			val, err := savehwsEntry(g, value)
			if err != nil {
				return nil, err
			}
			r173 = append(r173, struct {
				Key   [44]byte
				Value int
			}{k, val})
		}
		return r173, nil
	}(v.entries)
	if err != nil {
		return r, err
	}
	r.Indexed, err = func(v175 map[uint32]*hwsEntry) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v175 == nil {
			return nil, nil
		}
		r175 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v175))
		for key, value := range v175 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savehwsEntry(g, value)
			if err != nil {
				return nil, err
			}
			r175 = append(r175, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r175, nil
	}(v.indexed)
	if err != nil {
		return r, err
	}
	r.Slots, err = func(v176 map[uint32]*hwsEntry) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v176 == nil {
			return nil, nil
		}
		r176 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v176))
		for key, value := range v176 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savehwsEntry(g, value)
			if err != nil {
				return nil, err
			}
			r176 = append(r176, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r176, nil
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
	r.context, err = func(v177 [128]byte) ([128]byte, error) {
		var r177 [128]byte
		for i := range v177 {
			item, err := func() (byte, error) { return v177[i], nil }()
			if err != nil {
				return r177, err
			}
			r177[i] = item
		}
		return r177, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.argData, err = func(v178 []byte) ([]byte, error) {
		if v178 == nil {
			return nil, nil
		}
		r178 := make([]byte, len(v178))
		for i := range v178 {
			item, err := func() (byte, error) { return v178[i], nil }()
			if err != nil {
				return r178, err
			}
			r178[i] = item
		}
		return r178, nil
	}(v.ArgData)
	if err != nil {
		return r, err
	}
	r.pattern, err = func(v179 [][8]byte) ([][8]byte, error) {
		if v179 == nil {
			return nil, nil
		}
		r179 := make([][8]byte, len(v179))
		for i := range v179 {
			item, err := func(v180 [8]byte) ([8]byte, error) {
				var r180 [8]byte
				for i := range v180 {
					item, err := func() (byte, error) { return v180[i], nil }()
					if err != nil {
						return r180, err
					}
					r180[i] = item
				}
				return r180, nil
			}(v179[i])
			if err != nil {
				return r179, err
			}
			r179[i] = item
		}
		return r179, nil
	}(v.Pattern)
	if err != nil {
		return r, err
	}
	r.actions, err = func(v181 []struct {
		Key   uint32
		Value [128]byte
	}) (map[uint32][128]byte, error) {
		if v181 == nil {
			return nil, nil
		}
		r181 := make(map[uint32][128]byte, len(v181))
		for _, pair := range v181 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func(v182 [128]byte) ([128]byte, error) {
				var r182 [128]byte
				for i := range v182 {
					item, err := func() (byte, error) { return v182[i], nil }()
					if err != nil {
						return r182, err
					}
					r182[i] = item
				}
				return r182, nil
			}(pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r181[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r181[k] = value
		}
		return r181, nil
	}(v.Actions)
	if err != nil {
		return r, err
	}
	r.entries, err = func(v183 []struct {
		Key   [44]byte
		Value int
	}) (map[[44]byte]*hwsEntry, error) {
		if v183 == nil {
			return nil, nil
		}
		r183 := make(map[[44]byte]*hwsEntry, len(v183))
		for _, pair := range v183 {
			k, err := func(v184 [44]byte) ([44]byte, error) {
				var r184 [44]byte
				for i := range v184 {
					item, err := func() (byte, error) { return v184[i], nil }()
					if err != nil {
						return r184, err
					}
					r184[i] = item
				}
				return r184, nil
			}(pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := loadhwsEntry(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r183[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r183[k] = value
		}
		return r183, nil
	}(v.Entries)
	if err != nil {
		return r, err
	}
	r.indexed, err = func(v185 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*hwsEntry, error) {
		if v185 == nil {
			return nil, nil
		}
		r185 := make(map[uint32]*hwsEntry, len(v185))
		for _, pair := range v185 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadhwsEntry(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r185[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r185[k] = value
		}
		return r185, nil
	}(v.Indexed)
	if err != nil {
		return r, err
	}
	r.slots, err = func(v186 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*hwsEntry, error) {
		if v186 == nil {
			return nil, nil
		}
		r186 := make(map[uint32]*hwsEntry, len(v186))
		for _, pair := range v186 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadhwsEntry(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r186[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r186[k] = value
		}
		return r186, nil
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodehwsLeaf(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointmanagedWireQueue struct {
	Frames [limits.SoftwareQueueDepth][]byte `json:"frames"`
	Head   int                               `json:"head"`
	Count  int                               `json:"count"`
}

func encodemanagedWireQueue(g *checkpointEncoder, v managedWireQueue) (checkpointmanagedWireQueue, error) {
	var r checkpointmanagedWireQueue
	var err error
	r.Frames, err = func(v187 [limits.SoftwareQueueDepth][]byte) ([limits.SoftwareQueueDepth][]byte, error) {
		var r187 [limits.SoftwareQueueDepth][]byte
		for i := range v187 {
			item, err := func(v188 []byte) ([]byte, error) {
				if v188 == nil {
					return nil, nil
				}
				r188 := make([]byte, len(v188))
				for i := range v188 {
					item, err := func() (byte, error) { return v188[i], nil }()
					if err != nil {
						return r188, err
					}
					r188[i] = item
				}
				return r188, nil
			}(v187[i])
			if err != nil {
				return r187, err
			}
			r187[i] = item
		}
		return r187, nil
	}(v.frames)
	if err != nil {
		return r, err
	}
	r.Head, err = func() (int, error) { return v.head, nil }()
	if err != nil {
		return r, err
	}
	r.Count, err = func() (int, error) { return v.count, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodemanagedWireQueue(g *checkpointDecoder, v checkpointmanagedWireQueue) (managedWireQueue, error) {
	var r managedWireQueue
	var err error
	r.frames, err = func(v189 [limits.SoftwareQueueDepth][]byte) ([limits.SoftwareQueueDepth][]byte, error) {
		var r189 [limits.SoftwareQueueDepth][]byte
		for i := range v189 {
			item, err := func(v190 []byte) ([]byte, error) {
				if v190 == nil {
					return nil, nil
				}
				r190 := make([]byte, len(v190))
				for i := range v190 {
					item, err := func() (byte, error) { return v190[i], nil }()
					if err != nil {
						return r190, err
					}
					r190[i] = item
				}
				return r190, nil
			}(v189[i])
			if err != nil {
				return r189, err
			}
			r189[i] = item
		}
		return r189, nil
	}(v.Frames)
	if err != nil {
		return r, err
	}
	r.head, err = func() (int, error) { return v.Head, nil }()
	if err != nil {
		return r, err
	}
	r.count, err = func() (int, error) { return v.Count, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savemanagedWireQueue(g *checkpointEncoder, v *managedWireQueue) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "managedWireQueue"})
	data, err := encodemanagedWireQueue(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadmanagedWireQueue(g *checkpointDecoder, id int) (*managedWireQueue, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "managedWireQueue" {
		return nil, fmt.Errorf("invalid managedWireQueue checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*managedWireQueue)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(managedWireQueue)
	g.values[id] = v
	var data checkpointmanagedWireQueue
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodemanagedWireQueue(g, data)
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	r.Credit, err = func(v191 [2]meterCredit) ([2]checkpointmeterCredit, error) {
		var r191 [2]checkpointmeterCredit
		for i := range v191 {
			item, err := encodemeterCredit(g, v191[i])
			if err != nil {
				return r191, err
			}
			r191[i] = item
		}
		return r191, nil
	}(v.credit)
	if err != nil {
		return r, err
	}
	r.Data, err = func(v192 [64]byte) ([64]byte, error) {
		var r192 [64]byte
		for i := range v192 {
			item, err := func() (byte, error) { return v192[i], nil }()
			if err != nil {
				return r192, err
			}
			r192[i] = item
		}
		return r192, nil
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
	r.credit, err = func(v193 [2]checkpointmeterCredit) ([2]meterCredit, error) {
		var r193 [2]meterCredit
		for i := range v193 {
			item, err := decodemeterCredit(g, v193[i])
			if err != nil {
				return r193, err
			}
			r193[i] = item
		}
		return r193, nil
	}(v.Credit)
	if err != nil {
		return r, err
	}
	r.data, err = func(v194 [64]byte) ([64]byte, error) {
		var r194 [64]byte
		for i := range v194 {
			item, err := func() (byte, error) { return v194[i], nil }()
			if err != nil {
				return r194, err
			}
			r194[i] = item
		}
		return r194, nil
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	r.Actions, err = func(v195 []metadataSet) ([]checkpointmetadataSet, error) {
		if v195 == nil {
			return nil, nil
		}
		r195 := make([]checkpointmetadataSet, len(v195))
		for i := range v195 {
			item, err := encodemetadataSet(g, v195[i])
			if err != nil {
				return r195, err
			}
			r195[i] = item
		}
		return r195, nil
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
	r.actions, err = func(v196 []checkpointmetadataSet) ([]metadataSet, error) {
		if v196 == nil {
			return nil, nil
		}
		r196 := make([]metadataSet, len(v196))
		for i := range v196 {
			item, err := decodemetadataSet(g, v196[i])
			if err != nil {
				return r196, err
			}
			r196[i] = item
		}
		return r196, nil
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodemodifyHeader(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointmultiportForwarding struct {
	VportLAG        bool      `json:"vportLAG"`
	VportGeneration uint64    `json:"vportGeneration"`
	Plane           uint8     `json:"plane"`
	Session         [2]uint64 `json:"session"`
	Generation      uint64    `json:"generation"`
	Serial          uint64    `json:"serial"`
	Enabled         bool      `json:"enabled"`
	Targets         []struct {
		Key   checkpointmultiportTargetKey
		Value checkpointmultiportTargetLease
	} `json:"targets"`
	Root int `json:"root"`
}

func encodemultiportForwarding(g *checkpointEncoder, v multiportForwarding) (checkpointmultiportForwarding, error) {
	var r checkpointmultiportForwarding
	var err error
	r.VportLAG, err = func() (bool, error) { return v.vportLAG, nil }()
	if err != nil {
		return r, err
	}
	r.VportGeneration, err = func() (uint64, error) { return v.vportGeneration, nil }()
	if err != nil {
		return r, err
	}
	r.Plane, err = func() (uint8, error) { return v.plane, nil }()
	if err != nil {
		return r, err
	}
	r.Session, err = func(v197 [2]uint64) ([2]uint64, error) {
		var r197 [2]uint64
		for i := range v197 {
			item, err := func() (uint64, error) { return v197[i], nil }()
			if err != nil {
				return r197, err
			}
			r197[i] = item
		}
		return r197, nil
	}(v.session)
	if err != nil {
		return r, err
	}
	r.Generation, err = func() (uint64, error) { return v.generation, nil }()
	if err != nil {
		return r, err
	}
	r.Serial, err = func() (uint64, error) { return v.serial, nil }()
	if err != nil {
		return r, err
	}
	r.Enabled, err = func() (bool, error) { return v.enabled, nil }()
	if err != nil {
		return r, err
	}
	r.Targets, err = func(v198 map[multiportTargetKey]multiportTargetLease) ([]struct {
		Key   checkpointmultiportTargetKey
		Value checkpointmultiportTargetLease
	}, error) {
		if v198 == nil {
			return nil, nil
		}
		r198 := make([]struct {
			Key   checkpointmultiportTargetKey
			Value checkpointmultiportTargetLease
		}, 0, len(v198))
		for key, value := range v198 {
			k, err := encodemultiportTargetKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := encodemultiportTargetLease(g, value)
			if err != nil {
				return nil, err
			}
			r198 = append(r198, struct {
				Key   checkpointmultiportTargetKey
				Value checkpointmultiportTargetLease
			}{k, val})
		}
		return r198, nil
	}(v.targets)
	if err != nil {
		return r, err
	}
	r.Root, err = saveflowEntry(g, v.root)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodemultiportForwarding(g *checkpointDecoder, v checkpointmultiportForwarding) (multiportForwarding, error) {
	var r multiportForwarding
	var err error
	r.vportLAG, err = func() (bool, error) { return v.VportLAG, nil }()
	if err != nil {
		return r, err
	}
	r.vportGeneration, err = func() (uint64, error) { return v.VportGeneration, nil }()
	if err != nil {
		return r, err
	}
	r.plane, err = func() (uint8, error) { return v.Plane, nil }()
	if err != nil {
		return r, err
	}
	r.session, err = func(v199 [2]uint64) ([2]uint64, error) {
		var r199 [2]uint64
		for i := range v199 {
			item, err := func() (uint64, error) { return v199[i], nil }()
			if err != nil {
				return r199, err
			}
			r199[i] = item
		}
		return r199, nil
	}(v.Session)
	if err != nil {
		return r, err
	}
	r.generation, err = func() (uint64, error) { return v.Generation, nil }()
	if err != nil {
		return r, err
	}
	r.serial, err = func() (uint64, error) { return v.Serial, nil }()
	if err != nil {
		return r, err
	}
	r.enabled, err = func() (bool, error) { return v.Enabled, nil }()
	if err != nil {
		return r, err
	}
	r.targets, err = func(v200 []struct {
		Key   checkpointmultiportTargetKey
		Value checkpointmultiportTargetLease
	}) (map[multiportTargetKey]multiportTargetLease, error) {
		if v200 == nil {
			return nil, nil
		}
		r200 := make(map[multiportTargetKey]multiportTargetLease, len(v200))
		for _, pair := range v200 {
			k, err := decodemultiportTargetKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := decodemultiportTargetLease(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r200[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r200[k] = value
		}
		return r200, nil
	}(v.Targets)
	if err != nil {
		return r, err
	}
	r.root, err = loadflowEntry(g, v.Root)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savemultiportForwarding(g *checkpointEncoder, v *multiportForwarding) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "multiportForwarding"})
	data, err := encodemultiportForwarding(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadmultiportForwarding(g *checkpointDecoder, id int) (*multiportForwarding, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "multiportForwarding" {
		return nil, fmt.Errorf("invalid multiportForwarding checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*multiportForwarding)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(multiportForwarding)
	g.values[id] = v
	var data checkpointmultiportForwarding
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodemultiportForwarding(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointmultiportTargetKey struct {
	Deliver bool   `json:"deliver"`
	Id      uint32 `json:"id"`
}

func encodemultiportTargetKey(g *checkpointEncoder, v multiportTargetKey) (checkpointmultiportTargetKey, error) {
	var r checkpointmultiportTargetKey
	var err error
	r.Deliver, err = func() (bool, error) { return v.deliver, nil }()
	if err != nil {
		return r, err
	}
	r.Id, err = func() (uint32, error) { return v.id, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodemultiportTargetKey(g *checkpointDecoder, v checkpointmultiportTargetKey) (multiportTargetKey, error) {
	var r multiportTargetKey
	var err error
	r.deliver, err = func() (bool, error) { return v.Deliver, nil }()
	if err != nil {
		return r, err
	}
	r.id, err = func() (uint32, error) { return v.Id, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savemultiportTargetKey(g *checkpointEncoder, v *multiportTargetKey) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "multiportTargetKey"})
	data, err := encodemultiportTargetKey(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadmultiportTargetKey(g *checkpointDecoder, id int) (*multiportTargetKey, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "multiportTargetKey" {
		return nil, fmt.Errorf("invalid multiportTargetKey checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*multiportTargetKey)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(multiportTargetKey)
	g.values[id] = v
	var data checkpointmultiportTargetKey
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodemultiportTargetKey(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointmultiportTargetLease struct {
	Table  int    `json:"table"`
	Child  int    `json:"child"`
	Nonce  uint64 `json:"nonce"`
	Serial uint64 `json:"serial"`
}

func encodemultiportTargetLease(g *checkpointEncoder, v multiportTargetLease) (checkpointmultiportTargetLease, error) {
	var r checkpointmultiportTargetLease
	var err error
	r.Table, err = saveflowTable(g, v.table)
	if err != nil {
		return r, err
	}
	r.Child, err = saveModel(g, v.child)
	if err != nil {
		return r, err
	}
	r.Nonce, err = func() (uint64, error) { return v.nonce, nil }()
	if err != nil {
		return r, err
	}
	r.Serial, err = func() (uint64, error) { return v.serial, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodemultiportTargetLease(g *checkpointDecoder, v checkpointmultiportTargetLease) (multiportTargetLease, error) {
	var r multiportTargetLease
	var err error
	r.table, err = loadflowTable(g, v.Table)
	if err != nil {
		return r, err
	}
	r.child, err = loadModel(g, v.Child)
	if err != nil {
		return r, err
	}
	r.nonce, err = func() (uint64, error) { return v.Nonce, nil }()
	if err != nil {
		return r, err
	}
	r.serial, err = func() (uint64, error) { return v.Serial, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savemultiportTargetLease(g *checkpointEncoder, v *multiportTargetLease) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "multiportTargetLease"})
	data, err := encodemultiportTargetLease(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadmultiportTargetLease(g *checkpointDecoder, id int) (*multiportTargetLease, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "multiportTargetLease" {
		return nil, fmt.Errorf("invalid multiportTargetLease checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*multiportTargetLease)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(multiportTargetLease)
	g.values[id] = v
	var data checkpointmultiportTargetLease
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodemultiportTargetLease(g, data)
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
	Ring              dmaRing                   `json:"ring"`
	Consumer          uint32                    `json:"consumer"`
	Pending           [][]byte                  `json:"pending"`
	PendingTX         []int                     `json:"pendingTX"`
	TxFrame           []byte                    `json:"txFrame"`
	TxSegments        []byte                    `json:"txSegments"`
	TxFrames          [][]byte                  `json:"txFrames"`
	Sent              int                       `json:"sent"`
	Wait              waitReason                `json:"wait"`
}

func encodenicObject(g *checkpointEncoder, v nicObject) (checkpointnicObject, error) {
	var r checkpointnicObject
	var err error
	if g.configurationOnly {
		v = configurationnicObject(v)
	}
	r.Hairpin, err = func() (bool, error) { return v.hairpin, nil }()
	if err != nil {
		return r, err
	}
	r.HairpinPackets, err = func(v201 []hairpinPacket) ([]checkpointhairpinPacket, error) {
		if v201 == nil {
			return nil, nil
		}
		r201 := make([]checkpointhairpinPacket, len(v201))
		for i := range v201 {
			item, err := encodehairpinPacket(g, v201[i])
			if err != nil {
				return r201, err
			}
			r201[i] = item
		}
		return r201, nil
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
	r.Context, err = func(v202 []byte) ([]byte, error) {
		if v202 == nil {
			return nil, nil
		}
		r202 := make([]byte, len(v202))
		for i := range v202 {
			item, err := func() (byte, error) { return v202[i], nil }()
			if err != nil {
				return r202, err
			}
			r202[i] = item
		}
		return r202, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.Ring, err = func() (dmaRing, error) { return v.ring, nil }()
	if err != nil {
		return r, err
	}
	r.Consumer, err = func() (uint32, error) { return v.consumer, nil }()
	if err != nil {
		return r, err
	}
	r.Pending, err = func(v203 [][]byte) ([][]byte, error) {
		if v203 == nil {
			return nil, nil
		}
		r203 := make([][]byte, len(v203))
		for i := range v203 {
			item, err := func(v204 []byte) ([]byte, error) {
				if v204 == nil {
					return nil, nil
				}
				r204 := make([]byte, len(v204))
				for i := range v204 {
					item, err := func() (byte, error) { return v204[i], nil }()
					if err != nil {
						return r204, err
					}
					r204[i] = item
				}
				return r204, nil
			}(v203[i])
			if err != nil {
				return r203, err
			}
			r203[i] = item
		}
		return r203, nil
	}(v.pending)
	if err != nil {
		return r, err
	}
	r.PendingTX, err = func(v205 []*flowEvaluation) ([]int, error) {
		if v205 == nil {
			return nil, nil
		}
		r205 := make([]int, len(v205))
		for i := range v205 {
			item, err := saveflowEvaluation(g, v205[i])
			if err != nil {
				return r205, err
			}
			r205[i] = item
		}
		return r205, nil
	}(v.pendingTX)
	if err != nil {
		return r, err
	}
	r.TxFrame, err = func(v206 []byte) ([]byte, error) {
		if v206 == nil {
			return nil, nil
		}
		r206 := make([]byte, len(v206))
		for i := range v206 {
			item, err := func() (byte, error) { return v206[i], nil }()
			if err != nil {
				return r206, err
			}
			r206[i] = item
		}
		return r206, nil
	}(v.txFrame)
	if err != nil {
		return r, err
	}
	r.TxSegments, err = func(v207 []byte) ([]byte, error) {
		if v207 == nil {
			return nil, nil
		}
		r207 := make([]byte, len(v207))
		for i := range v207 {
			item, err := func() (byte, error) { return v207[i], nil }()
			if err != nil {
				return r207, err
			}
			r207[i] = item
		}
		return r207, nil
	}(v.txSegments)
	if err != nil {
		return r, err
	}
	r.TxFrames, err = func(v208 [][]byte) ([][]byte, error) {
		if v208 == nil {
			return nil, nil
		}
		r208 := make([][]byte, len(v208))
		for i := range v208 {
			item, err := func(v209 []byte) ([]byte, error) {
				if v209 == nil {
					return nil, nil
				}
				r209 := make([]byte, len(v209))
				for i := range v209 {
					item, err := func() (byte, error) { return v209[i], nil }()
					if err != nil {
						return r209, err
					}
					r209[i] = item
				}
				return r209, nil
			}(v208[i])
			if err != nil {
				return r208, err
			}
			r208[i] = item
		}
		return r208, nil
	}(v.txFrames)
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
	r.hairpinPackets, err = func(v210 []checkpointhairpinPacket) ([]hairpinPacket, error) {
		if v210 == nil {
			return nil, nil
		}
		r210 := make([]hairpinPacket, len(v210))
		for i := range v210 {
			item, err := decodehairpinPacket(g, v210[i])
			if err != nil {
				return r210, err
			}
			r210[i] = item
		}
		return r210, nil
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
	r.context, err = func(v211 []byte) ([]byte, error) {
		if v211 == nil {
			return nil, nil
		}
		r211 := make([]byte, len(v211))
		for i := range v211 {
			item, err := func() (byte, error) { return v211[i], nil }()
			if err != nil {
				return r211, err
			}
			r211[i] = item
		}
		return r211, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.ring, err = func() (dmaRing, error) { return v.Ring, nil }()
	if err != nil {
		return r, err
	}
	r.consumer, err = func() (uint32, error) { return v.Consumer, nil }()
	if err != nil {
		return r, err
	}
	r.pending, err = func(v212 [][]byte) ([][]byte, error) {
		if v212 == nil {
			return nil, nil
		}
		r212 := make([][]byte, len(v212))
		for i := range v212 {
			item, err := func(v213 []byte) ([]byte, error) {
				if v213 == nil {
					return nil, nil
				}
				r213 := make([]byte, len(v213))
				for i := range v213 {
					item, err := func() (byte, error) { return v213[i], nil }()
					if err != nil {
						return r213, err
					}
					r213[i] = item
				}
				return r213, nil
			}(v212[i])
			if err != nil {
				return r212, err
			}
			r212[i] = item
		}
		return r212, nil
	}(v.Pending)
	if err != nil {
		return r, err
	}
	r.pendingTX, err = func(v214 []int) ([]*flowEvaluation, error) {
		if v214 == nil {
			return nil, nil
		}
		r214 := make([]*flowEvaluation, len(v214))
		for i := range v214 {
			item, err := loadflowEvaluation(g, v214[i])
			if err != nil {
				return r214, err
			}
			r214[i] = item
		}
		return r214, nil
	}(v.PendingTX)
	if err != nil {
		return r, err
	}
	r.txFrame, err = func(v215 []byte) ([]byte, error) {
		if v215 == nil {
			return nil, nil
		}
		r215 := make([]byte, len(v215))
		for i := range v215 {
			item, err := func() (byte, error) { return v215[i], nil }()
			if err != nil {
				return r215, err
			}
			r215[i] = item
		}
		return r215, nil
	}(v.TxFrame)
	if err != nil {
		return r, err
	}
	r.txSegments, err = func(v216 []byte) ([]byte, error) {
		if v216 == nil {
			return nil, nil
		}
		r216 := make([]byte, len(v216))
		for i := range v216 {
			item, err := func() (byte, error) { return v216[i], nil }()
			if err != nil {
				return r216, err
			}
			r216[i] = item
		}
		return r216, nil
	}(v.TxSegments)
	if err != nil {
		return r, err
	}
	r.txFrames, err = func(v217 [][]byte) ([][]byte, error) {
		if v217 == nil {
			return nil, nil
		}
		r217 := make([][]byte, len(v217))
		for i := range v217 {
			item, err := func(v218 []byte) ([]byte, error) {
				if v218 == nil {
					return nil, nil
				}
				r218 := make([]byte, len(v218))
				for i := range v218 {
					item, err := func() (byte, error) { return v218[i], nil }()
					if err != nil {
						return r218, err
					}
					r218[i] = item
				}
				return r218, nil
			}(v217[i])
			if err != nil {
				return r217, err
			}
			r217[i] = item
		}
		return r217, nil
	}(v.TxFrames)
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	Cq    int      `json:"cq"`
	Model int      `json:"model"`
	Sq    int      `json:"sq"`
	Id    uint32   `json:"id"`
	Kind  workKind `json:"kind"`
}

func encodepacketWork(g *checkpointEncoder, v packetWork) (checkpointpacketWork, error) {
	var r checkpointpacketWork
	var err error
	r.Cq, err = savecompletionQueue(g, v.cq)
	if err != nil {
		return r, err
	}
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
	r.cq, err = loadcompletionQueue(g, v.Cq)
	if err != nil {
		return r, err
	}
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodepatternEdit(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointpccConfigResource struct {
	Binding   int                     `json:"binding"`
	Outbox    uint32                  `json:"outbox"`
	Owner     uint16                  `json:"owner"`
	Request   dpa.CheckpointPCCCreate `json:"request"`
	Resources checkpointpccResources  `json:"resources"`
	Slots     dpa.CheckpointPCCSlots  `json:"slots"`
}

func encodepccConfigResource(g *checkpointEncoder, v pccConfigResource) (checkpointpccConfigResource, error) {
	var r checkpointpccConfigResource
	var err error
	r.Binding, err = savepccRateBinding(g, v.binding)
	if err != nil {
		return r, err
	}
	r.Outbox, err = func() (uint32, error) { return v.outbox, nil }()
	if err != nil {
		return r, err
	}
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Request, err = dpa.EncodeCheckpointPCCCreate(g, v.request)
	if err != nil {
		return r, err
	}
	r.Resources, err = encodepccResources(g, v.resources)
	if err != nil {
		return r, err
	}
	r.Slots, err = dpa.EncodeCheckpointPCCSlots(g, v.slots)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodepccConfigResource(g *checkpointDecoder, v checkpointpccConfigResource) (pccConfigResource, error) {
	var r pccConfigResource
	var err error
	r.binding, err = loadpccRateBinding(g, v.Binding)
	if err != nil {
		return r, err
	}
	r.outbox, err = func() (uint32, error) { return v.Outbox, nil }()
	if err != nil {
		return r, err
	}
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.request, err = dpa.DecodeCheckpointPCCCreate(g, v.Request)
	if err != nil {
		return r, err
	}
	r.resources, err = decodepccResources(g, v.Resources)
	if err != nil {
		return r, err
	}
	r.slots, err = dpa.DecodeCheckpointPCCSlots(g, v.Slots)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savepccConfigResource(g *checkpointEncoder, v *pccConfigResource) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "pccConfigResource"})
	data, err := encodepccConfigResource(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadpccConfigResource(g *checkpointDecoder, id int) (*pccConfigResource, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "pccConfigResource" {
		return nil, fmt.Errorf("invalid pccConfigResource checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*pccConfigResource)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(pccConfigResource)
	g.values[id] = v
	var data checkpointpccConfigResource
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodepccConfigResource(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointpccRateBinding struct {
	Dependencies     int  `json:"dependencies"`
	TableProvisioned bool `json:"tableProvisioned"`
	PriorityEnabled  bool `json:"priorityEnabled"`
	Processes        int  `json:"processes"`
	Priorities       []struct {
		Key   uint32
		Value byte
	} `json:"priorities"`
	Closed    bool       `json:"closed"`
	Owner     uint16     `json:"owner"`
	Process   dpa.Handle `json:"process"`
	Events    int        `json:"events"`
	Probes    int        `json:"probes"`
	ProbeWire int        `json:"probeWire"`
	Tags      int        `json:"tags"`
	FlowTags  []struct {
		Key   uint32
		Value uint32
	} `json:"flowTags"`
	Flows []struct {
		Key   uint32
		Value int
	} `json:"flows"`
	Pacers []struct {
		Key   uint32
		Value int
	} `json:"pacers"`
}

func encodepccRateBinding(g *checkpointEncoder, v pccRateBinding) (checkpointpccRateBinding, error) {
	var r checkpointpccRateBinding
	var err error
	r.Dependencies, err = savepccResources(g, v.dependencies)
	if err != nil {
		return r, err
	}
	r.TableProvisioned, err = func() (bool, error) { return v.tableProvisioned, nil }()
	if err != nil {
		return r, err
	}
	r.PriorityEnabled, err = func() (bool, error) { return v.priorityEnabled, nil }()
	if err != nil {
		return r, err
	}
	r.Processes, err = dpa.SaveCheckpointProcesses(g, v.processes)
	if err != nil {
		return r, err
	}
	r.Priorities, err = func(v219 map[uint32]byte) ([]struct {
		Key   uint32
		Value byte
	}, error) {
		if v219 == nil {
			return nil, nil
		}
		r219 := make([]struct {
			Key   uint32
			Value byte
		}, 0, len(v219))
		for key, value := range v219 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (byte, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r219 = append(r219, struct {
				Key   uint32
				Value byte
			}{k, val})
		}
		return r219, nil
	}(v.priorities)
	if err != nil {
		return r, err
	}
	r.Closed, err = func() (bool, error) { return v.closed, nil }()
	if err != nil {
		return r, err
	}
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Process, err = func() (dpa.Handle, error) { return v.process, nil }()
	if err != nil {
		return r, err
	}
	r.Events, err = dpa.SaveCheckpointPCCEvents(g, v.events)
	if err != nil {
		return r, err
	}
	r.Probes, err = dpa.SaveCheckpointPCCProbes(g, v.probes)
	if err != nil {
		return r, err
	}
	r.ProbeWire, err = pcc.SaveCheckpointTransport(g, v.probeWire)
	if err != nil {
		return r, err
	}
	r.Tags, err = dpa.SaveCheckpointPCCFlowTags(g, v.tags)
	if err != nil {
		return r, err
	}
	r.FlowTags, err = func(v220 map[uint32]uint32) ([]struct {
		Key   uint32
		Value uint32
	}, error) {
		if v220 == nil {
			return nil, nil
		}
		r220 := make([]struct {
			Key   uint32
			Value uint32
		}, 0, len(v220))
		for key, value := range v220 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := func() (uint32, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r220 = append(r220, struct {
				Key   uint32
				Value uint32
			}{k, val})
		}
		return r220, nil
	}(v.flowTags)
	if err != nil {
		return r, err
	}
	r.Flows, err = func(v221 map[uint32]*rdmaQP) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v221 == nil {
			return nil, nil
		}
		r221 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v221))
		for key, value := range v221 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saverdmaQP(g, value)
			if err != nil {
				return nil, err
			}
			r221 = append(r221, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r221, nil
	}(v.flows)
	if err != nil {
		return r, err
	}
	r.Pacers, err = func(v222 map[uint32]*rc.Pacer) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v222 == nil {
			return nil, nil
		}
		r222 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v222))
		for key, value := range v222 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveCheckpointPacer(g, value)
			if err != nil {
				return nil, err
			}
			r222 = append(r222, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r222, nil
	}(v.pacers)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodepccRateBinding(g *checkpointDecoder, v checkpointpccRateBinding) (pccRateBinding, error) {
	var r pccRateBinding
	var err error
	r.dependencies, err = loadpccResources(g, v.Dependencies)
	if err != nil {
		return r, err
	}
	r.tableProvisioned, err = func() (bool, error) { return v.TableProvisioned, nil }()
	if err != nil {
		return r, err
	}
	r.priorityEnabled, err = func() (bool, error) { return v.PriorityEnabled, nil }()
	if err != nil {
		return r, err
	}
	r.processes, err = dpa.LoadCheckpointProcesses(g, v.Processes)
	if err != nil {
		return r, err
	}
	r.priorities, err = func(v223 []struct {
		Key   uint32
		Value byte
	}) (map[uint32]byte, error) {
		if v223 == nil {
			return nil, nil
		}
		r223 := make(map[uint32]byte, len(v223))
		for _, pair := range v223 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (byte, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r223[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r223[k] = value
		}
		return r223, nil
	}(v.Priorities)
	if err != nil {
		return r, err
	}
	r.closed, err = func() (bool, error) { return v.Closed, nil }()
	if err != nil {
		return r, err
	}
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.process, err = func() (dpa.Handle, error) { return v.Process, nil }()
	if err != nil {
		return r, err
	}
	r.events, err = dpa.LoadCheckpointPCCEvents(g, v.Events)
	if err != nil {
		return r, err
	}
	r.probes, err = dpa.LoadCheckpointPCCProbes(g, v.Probes)
	if err != nil {
		return r, err
	}
	r.probeWire, err = pcc.LoadCheckpointTransport(g, v.ProbeWire)
	if err != nil {
		return r, err
	}
	r.tags, err = dpa.LoadCheckpointPCCFlowTags(g, v.Tags)
	if err != nil {
		return r, err
	}
	r.flowTags, err = func(v224 []struct {
		Key   uint32
		Value uint32
	}) (map[uint32]uint32, error) {
		if v224 == nil {
			return nil, nil
		}
		r224 := make(map[uint32]uint32, len(v224))
		for _, pair := range v224 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := func() (uint32, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r224[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r224[k] = value
		}
		return r224, nil
	}(v.FlowTags)
	if err != nil {
		return r, err
	}
	r.flows, err = func(v225 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*rdmaQP, error) {
		if v225 == nil {
			return nil, nil
		}
		r225 := make(map[uint32]*rdmaQP, len(v225))
		for _, pair := range v225 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadrdmaQP(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r225[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r225[k] = value
		}
		return r225, nil
	}(v.Flows)
	if err != nil {
		return r, err
	}
	r.pacers, err = func(v226 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*rc.Pacer, error) {
		if v226 == nil {
			return nil, nil
		}
		r226 := make(map[uint32]*rc.Pacer, len(v226))
		for _, pair := range v226 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadCheckpointPacer(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r226[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r226[k] = value
		}
		return r226, nil
	}(v.Pacers)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savepccRateBinding(g *checkpointEncoder, v *pccRateBinding) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "pccRateBinding"})
	data, err := encodepccRateBinding(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadpccRateBinding(g *checkpointDecoder, id int) (*pccRateBinding, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "pccRateBinding" {
		return nil, fmt.Errorf("invalid pccRateBinding checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*pccRateBinding)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(pccRateBinding)
	g.values[id] = v
	var data checkpointpccRateBinding
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodepccRateBinding(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointpccResources struct {
	WorkerOrder []uint32   `json:"workerOrder"`
	Process     dpa.Handle `json:"process"`
	Host        int        `json:"host"`
	Device      int        `json:"device"`
	Workers     []struct {
		Key   uint32
		Value int
	} `json:"workers"`
	Queues []struct {
		Key   uint32
		Value int
	} `json:"queues"`
}

func encodepccResources(g *checkpointEncoder, v pccResources) (checkpointpccResources, error) {
	var r checkpointpccResources
	var err error
	r.WorkerOrder, err = func(v227 []uint32) ([]uint32, error) {
		if v227 == nil {
			return nil, nil
		}
		r227 := make([]uint32, len(v227))
		for i := range v227 {
			item, err := func() (uint32, error) { return v227[i], nil }()
			if err != nil {
				return r227, err
			}
			r227[i] = item
		}
		return r227, nil
	}(v.workerOrder)
	if err != nil {
		return r, err
	}
	r.Process, err = func() (dpa.Handle, error) { return v.process, nil }()
	if err != nil {
		return r, err
	}
	r.Host, err = saverdmaQP(g, v.host)
	if err != nil {
		return r, err
	}
	r.Device, err = saverdmaQP(g, v.device)
	if err != nil {
		return r, err
	}
	r.Workers, err = func(v228 map[uint32]*completionQueue) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v228 == nil {
			return nil, nil
		}
		r228 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v228))
		for key, value := range v228 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savecompletionQueue(g, value)
			if err != nil {
				return nil, err
			}
			r228 = append(r228, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r228, nil
	}(v.workers)
	if err != nil {
		return r, err
	}
	r.Queues, err = func(v229 map[uint32]*completionQueue) ([]struct {
		Key   uint32
		Value int
	}, error) {
		if v229 == nil {
			return nil, nil
		}
		r229 := make([]struct {
			Key   uint32
			Value int
		}, 0, len(v229))
		for key, value := range v229 {
			k, err := func() (uint32, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := savecompletionQueue(g, value)
			if err != nil {
				return nil, err
			}
			r229 = append(r229, struct {
				Key   uint32
				Value int
			}{k, val})
		}
		return r229, nil
	}(v.queues)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodepccResources(g *checkpointDecoder, v checkpointpccResources) (pccResources, error) {
	var r pccResources
	var err error
	r.workerOrder, err = func(v230 []uint32) ([]uint32, error) {
		if v230 == nil {
			return nil, nil
		}
		r230 := make([]uint32, len(v230))
		for i := range v230 {
			item, err := func() (uint32, error) { return v230[i], nil }()
			if err != nil {
				return r230, err
			}
			r230[i] = item
		}
		return r230, nil
	}(v.WorkerOrder)
	if err != nil {
		return r, err
	}
	r.process, err = func() (dpa.Handle, error) { return v.Process, nil }()
	if err != nil {
		return r, err
	}
	r.host, err = loadrdmaQP(g, v.Host)
	if err != nil {
		return r, err
	}
	r.device, err = loadrdmaQP(g, v.Device)
	if err != nil {
		return r, err
	}
	r.workers, err = func(v231 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*completionQueue, error) {
		if v231 == nil {
			return nil, nil
		}
		r231 := make(map[uint32]*completionQueue, len(v231))
		for _, pair := range v231 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadcompletionQueue(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r231[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r231[k] = value
		}
		return r231, nil
	}(v.Workers)
	if err != nil {
		return r, err
	}
	r.queues, err = func(v232 []struct {
		Key   uint32
		Value int
	}) (map[uint32]*completionQueue, error) {
		if v232 == nil {
			return nil, nil
		}
		r232 := make(map[uint32]*completionQueue, len(v232))
		for _, pair := range v232 {
			k, err := func() (uint32, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadcompletionQueue(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r232[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r232[k] = value
		}
		return r232, nil
	}(v.Queues)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savepccResources(g *checkpointEncoder, v *pccResources) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "pccResources"})
	data, err := encodepccResources(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadpccResources(g *checkpointDecoder, id int) (*pccResources, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "pccResources" {
		return nil, fmt.Errorf("invalid pccResources checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*pccResources)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(pccResources)
	g.values[id] = v
	var data checkpointpccResources
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodepccResources(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointpccTXRoute struct {
	Binding       int                      `json:"binding"`
	Configuration uint32                   `json:"configuration"`
	Cqn           uint32                   `json:"cqn"`
	Qpn           uint32                   `json:"qpn"`
	FlowTag       uint32                   `json:"flowTag"`
	Sequence      uint32                   `json:"sequence"`
	Cq            int                      `json:"cq"`
	Vhca          uint16                   `json:"vhca"`
	Port          byte                     `json:"port"`
	Plane         byte                     `json:"plane"`
	Pending       int                      `json:"pending"`
	Backlog       []dpa.CheckpointPCCEvent `json:"backlog"`
}

func encodepccTXRoute(g *checkpointEncoder, v pccTXRoute) (checkpointpccTXRoute, error) {
	var r checkpointpccTXRoute
	var err error
	if g.configurationOnly {
		v = configurationpccTXRoute(v)
	}
	r.Binding, err = savepccRateBinding(g, v.binding)
	if err != nil {
		return r, err
	}
	r.Configuration, err = func() (uint32, error) { return v.configuration, nil }()
	if err != nil {
		return r, err
	}
	r.Cqn, err = func() (uint32, error) { return v.cqn, nil }()
	if err != nil {
		return r, err
	}
	r.Qpn, err = func() (uint32, error) { return v.qpn, nil }()
	if err != nil {
		return r, err
	}
	r.FlowTag, err = func() (uint32, error) { return v.flowTag, nil }()
	if err != nil {
		return r, err
	}
	r.Sequence, err = func() (uint32, error) { return v.sequence, nil }()
	if err != nil {
		return r, err
	}
	r.Cq, err = savecompletionQueue(g, v.cq)
	if err != nil {
		return r, err
	}
	r.Vhca, err = func() (uint16, error) { return v.vhca, nil }()
	if err != nil {
		return r, err
	}
	r.Port, err = func() (byte, error) { return v.port, nil }()
	if err != nil {
		return r, err
	}
	r.Plane, err = func() (byte, error) { return v.plane, nil }()
	if err != nil {
		return r, err
	}
	r.Pending, err = dpa.SaveCheckpointPCCEvent(g, v.pending)
	if err != nil {
		return r, err
	}
	r.Backlog, err = func(v233 []dpa.PCCEvent) ([]dpa.CheckpointPCCEvent, error) {
		if v233 == nil {
			return nil, nil
		}
		r233 := make([]dpa.CheckpointPCCEvent, len(v233))
		for i := range v233 {
			item, err := dpa.EncodeCheckpointPCCEvent(g, v233[i])
			if err != nil {
				return r233, err
			}
			r233[i] = item
		}
		return r233, nil
	}(v.backlog)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodepccTXRoute(g *checkpointDecoder, v checkpointpccTXRoute) (pccTXRoute, error) {
	var r pccTXRoute
	var err error
	r.binding, err = loadpccRateBinding(g, v.Binding)
	if err != nil {
		return r, err
	}
	r.configuration, err = func() (uint32, error) { return v.Configuration, nil }()
	if err != nil {
		return r, err
	}
	r.cqn, err = func() (uint32, error) { return v.Cqn, nil }()
	if err != nil {
		return r, err
	}
	r.qpn, err = func() (uint32, error) { return v.Qpn, nil }()
	if err != nil {
		return r, err
	}
	r.flowTag, err = func() (uint32, error) { return v.FlowTag, nil }()
	if err != nil {
		return r, err
	}
	r.sequence, err = func() (uint32, error) { return v.Sequence, nil }()
	if err != nil {
		return r, err
	}
	r.cq, err = loadcompletionQueue(g, v.Cq)
	if err != nil {
		return r, err
	}
	r.vhca, err = func() (uint16, error) { return v.Vhca, nil }()
	if err != nil {
		return r, err
	}
	r.port, err = func() (byte, error) { return v.Port, nil }()
	if err != nil {
		return r, err
	}
	r.plane, err = func() (byte, error) { return v.Plane, nil }()
	if err != nil {
		return r, err
	}
	r.pending, err = dpa.LoadCheckpointPCCEvent(g, v.Pending)
	if err != nil {
		return r, err
	}
	r.backlog, err = func(v234 []dpa.CheckpointPCCEvent) ([]dpa.PCCEvent, error) {
		if v234 == nil {
			return nil, nil
		}
		r234 := make([]dpa.PCCEvent, len(v234))
		for i := range v234 {
			item, err := dpa.DecodeCheckpointPCCEvent(g, v234[i])
			if err != nil {
				return r234, err
			}
			r234[i] = item
		}
		return r234, nil
	}(v.Backlog)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savepccTXRoute(g *checkpointEncoder, v *pccTXRoute) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "pccTXRoute"})
	data, err := encodepccTXRoute(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadpccTXRoute(g *checkpointDecoder, id int) (*pccTXRoute, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "pccTXRoute" {
		return nil, fmt.Errorf("invalid pccTXRoute checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*pccTXRoute)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(pccTXRoute)
	g.values[id] = v
	var data checkpointpccTXRoute
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodepccTXRoute(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointportChange struct {
	Eq   int  `json:"eq"`
	Down bool `json:"down"`
	Up   bool `json:"up"`
}

func encodeportChange(g *checkpointEncoder, v portChange) (checkpointportChange, error) {
	var r checkpointportChange
	var err error
	r.Eq, err = saveeventQueue(g, v.eq)
	if err != nil {
		return r, err
	}
	r.Down, err = func() (bool, error) { return v.down, nil }()
	if err != nil {
		return r, err
	}
	r.Up, err = func() (bool, error) { return v.up, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeportChange(g *checkpointDecoder, v checkpointportChange) (portChange, error) {
	var r portChange
	var err error
	r.eq, err = loadeventQueue(g, v.Eq)
	if err != nil {
		return r, err
	}
	r.down, err = func() (bool, error) { return v.Down, nil }()
	if err != nil {
		return r, err
	}
	r.up, err = func() (bool, error) { return v.Up, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveportChange(g *checkpointEncoder, v *portChange) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "portChange"})
	data, err := encodeportChange(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadportChange(g *checkpointDecoder, id int) (*portChange, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "portChange" {
		return nil, fmt.Errorf("invalid portChange checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*portChange)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(portChange)
	g.values[id] = v
	var data checkpointportChange
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeportChange(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointportState struct {
	Context     [256]byte `json:"context"`
	Lists       [3][]byte `json:"lists"`
	Admin       byte      `json:"admin"`
	VportAdmin  byte      `json:"vportAdmin"`
	EswAdmin    byte      `json:"eswAdmin"`
	UplinkAdmin byte      `json:"uplinkAdmin"`
	Mtu         uint16    `json:"mtu"`
	Mac         [6]byte   `json:"mac"`
}

func encodeportState(g *checkpointEncoder, v portState) (checkpointportState, error) {
	var r checkpointportState
	var err error
	r.Context, err = func(v235 [256]byte) ([256]byte, error) {
		var r235 [256]byte
		for i := range v235 {
			item, err := func() (byte, error) { return v235[i], nil }()
			if err != nil {
				return r235, err
			}
			r235[i] = item
		}
		return r235, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.Lists, err = func(v236 [3][]byte) ([3][]byte, error) {
		var r236 [3][]byte
		for i := range v236 {
			item, err := func(v237 []byte) ([]byte, error) {
				if v237 == nil {
					return nil, nil
				}
				r237 := make([]byte, len(v237))
				for i := range v237 {
					item, err := func() (byte, error) { return v237[i], nil }()
					if err != nil {
						return r237, err
					}
					r237[i] = item
				}
				return r237, nil
			}(v236[i])
			if err != nil {
				return r236, err
			}
			r236[i] = item
		}
		return r236, nil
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
	r.UplinkAdmin, err = func() (byte, error) { return v.uplinkAdmin, nil }()
	if err != nil {
		return r, err
	}
	r.Mtu, err = func() (uint16, error) { return v.mtu, nil }()
	if err != nil {
		return r, err
	}
	r.Mac, err = func(v238 [6]byte) ([6]byte, error) {
		var r238 [6]byte
		for i := range v238 {
			item, err := func() (byte, error) { return v238[i], nil }()
			if err != nil {
				return r238, err
			}
			r238[i] = item
		}
		return r238, nil
	}(v.mac)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeportState(g *checkpointDecoder, v checkpointportState) (portState, error) {
	var r portState
	var err error
	r.context, err = func(v239 [256]byte) ([256]byte, error) {
		var r239 [256]byte
		for i := range v239 {
			item, err := func() (byte, error) { return v239[i], nil }()
			if err != nil {
				return r239, err
			}
			r239[i] = item
		}
		return r239, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.lists, err = func(v240 [3][]byte) ([3][]byte, error) {
		var r240 [3][]byte
		for i := range v240 {
			item, err := func(v241 []byte) ([]byte, error) {
				if v241 == nil {
					return nil, nil
				}
				r241 := make([]byte, len(v241))
				for i := range v241 {
					item, err := func() (byte, error) { return v241[i], nil }()
					if err != nil {
						return r241, err
					}
					r241[i] = item
				}
				return r241, nil
			}(v240[i])
			if err != nil {
				return r240, err
			}
			r240[i] = item
		}
		return r240, nil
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
	r.uplinkAdmin, err = func() (byte, error) { return v.UplinkAdmin, nil }()
	if err != nil {
		return r, err
	}
	r.mtu, err = func() (uint16, error) { return v.Mtu, nil }()
	if err != nil {
		return r, err
	}
	r.mac, err = func(v242 [6]byte) ([6]byte, error) {
		var r242 [6]byte
		for i := range v242 {
			item, err := func() (byte, error) { return v242[i], nil }()
			if err != nil {
				return r242, err
			}
			r242[i] = item
		}
		return r242, nil
	}(v.Mac)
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeportState(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointrdmaQP struct {
	Ud                 int                              `json:"ud"`
	HostEndpoint       bool                             `json:"hostEndpoint"`
	Pacer              int                              `json:"pacer"`
	RetryPending       bool                             `json:"retryPending"`
	LocalProducer      uint16                           `json:"localProducer"`
	LocalPeer          uint32                           `json:"localPeer"`
	HostRingUMEM       uint32                           `json:"hostRingUMEM"`
	HostDoorbellUMEM   uint32                           `json:"hostDoorbellUMEM"`
	HostRingOffset     uint64                           `json:"hostRingOffset"`
	HostDoorbellOffset uint64                           `json:"hostDoorbellOffset"`
	DpaOwner           uint16                           `json:"dpaOwner"`
	DpaDUMEM           uint32                           `json:"dpaDUMEM"`
	DpaUAR             uint32                           `json:"dpaUAR"`
	DpaSendCQ          uint32                           `json:"dpaSendCQ"`
	DpaReceiveCQ       uint32                           `json:"dpaReceiveCQ"`
	DpaDoorbell        uint64                           `json:"dpaDoorbell"`
	Retired            bool                             `json:"retired"`
	Send               int                              `json:"send"`
	Issued             uint32                           `json:"issued"`
	Last               time.Time                        `json:"last"`
	Retries            int                              `json:"retries"`
	Adaptive           rc.RetryCheckpoint               `json:"adaptive"`
	TxWindow           rc.TransmitCheckpoint            `json:"txWindow"`
	Window             rc.WindowCheckpoint[roce.Packet] `json:"window"`
	Receive            checkpointrdmaReceive            `json:"receive"`
	Msn                uint32                           `json:"msn"`
	Context            [232]byte                        `json:"context"`
	Ring               dmaRing                          `json:"ring"`
	SendOffset         uint64                           `json:"sendOffset"`
	Consumer           uint32                           `json:"consumer"`
	State              byte                             `json:"state"`
	Control            int                              `json:"control"`
	LocalRQ            *dmaRing                         `json:"localRQ"`
	PccTX              int                              `json:"pccTX"`
	LocalOutbox        int                              `json:"localOutbox"`
	LocalCopy          int                              `json:"localCopy"`
	LocalSend          int                              `json:"localSend"`
	LocalReceive       int                              `json:"localReceive"`
}

func encoderdmaQP(g *checkpointEncoder, v rdmaQP) (checkpointrdmaQP, error) {
	var r checkpointrdmaQP
	var err error
	if g.configurationOnly {
		v = configurationrdmaQP(v)
	}
	r.Ud, err = saveudQP(g, v.ud)
	if err != nil {
		return r, err
	}
	r.HostEndpoint, err = func() (bool, error) { return v.hostEndpoint, nil }()
	if err != nil {
		return r, err
	}
	r.Pacer, err = saveCheckpointPacer(g, v.pacer)
	if err != nil {
		return r, err
	}
	r.RetryPending, err = func() (bool, error) { return v.retryPending, nil }()
	if err != nil {
		return r, err
	}
	r.LocalProducer, err = func() (uint16, error) { return v.localProducer, nil }()
	if err != nil {
		return r, err
	}
	r.LocalPeer, err = func() (uint32, error) { return v.localPeer, nil }()
	if err != nil {
		return r, err
	}
	r.HostRingUMEM, err = func() (uint32, error) { return v.hostRingUMEM, nil }()
	if err != nil {
		return r, err
	}
	r.HostDoorbellUMEM, err = func() (uint32, error) { return v.hostDoorbellUMEM, nil }()
	if err != nil {
		return r, err
	}
	r.HostRingOffset, err = func() (uint64, error) { return v.hostRingOffset, nil }()
	if err != nil {
		return r, err
	}
	r.HostDoorbellOffset, err = func() (uint64, error) { return v.hostDoorbellOffset, nil }()
	if err != nil {
		return r, err
	}
	r.DpaOwner, err = func() (uint16, error) { return v.dpaOwner, nil }()
	if err != nil {
		return r, err
	}
	r.DpaDUMEM, err = func() (uint32, error) { return v.dpaDUMEM, nil }()
	if err != nil {
		return r, err
	}
	r.DpaUAR, err = func() (uint32, error) { return v.dpaUAR, nil }()
	if err != nil {
		return r, err
	}
	r.DpaSendCQ, err = func() (uint32, error) { return v.dpaSendCQ, nil }()
	if err != nil {
		return r, err
	}
	r.DpaReceiveCQ, err = func() (uint32, error) { return v.dpaReceiveCQ, nil }()
	if err != nil {
		return r, err
	}
	r.DpaDoorbell, err = func() (uint64, error) { return v.dpaDoorbell, nil }()
	if err != nil {
		return r, err
	}
	r.Retired, err = func() (bool, error) { return v.retired, nil }()
	if err != nil {
		return r, err
	}
	r.Send, err = saverdmaSend(g, v.send)
	if err != nil {
		return r, err
	}
	r.Issued, err = func() (uint32, error) { return v.issued, nil }()
	if err != nil {
		return r, err
	}
	r.Last, err = func() (time.Time, error) { return checkpointTimestamp(v.last, g.now), nil }()
	if err != nil {
		return r, err
	}
	r.Retries, err = func() (int, error) { return v.retries, nil }()
	if err != nil {
		return r, err
	}
	r.Adaptive, err = func() (rc.RetryCheckpoint, error) { return v.adaptive.Checkpoint(g.now), nil }()
	if err != nil {
		return r, err
	}
	r.TxWindow, err = func() (rc.TransmitCheckpoint, error) { return v.txWindow.Checkpoint(), nil }()
	if err != nil {
		return r, err
	}
	r.Window, err = func() (rc.WindowCheckpoint[roce.Packet], error) {
		s := v.window.Checkpoint()
		if g.configurationOnly {
			s.Pending = nil
		}
		return s, nil
	}()
	if err != nil {
		return r, err
	}
	r.Receive, err = encoderdmaReceive(g, v.receive)
	if err != nil {
		return r, err
	}
	r.Msn, err = func() (uint32, error) { return v.msn, nil }()
	if err != nil {
		return r, err
	}
	r.Context, err = func(v243 [232]byte) ([232]byte, error) {
		var r243 [232]byte
		for i := range v243 {
			item, err := func() (byte, error) { return v243[i], nil }()
			if err != nil {
				return r243, err
			}
			r243[i] = item
		}
		return r243, nil
	}(v.context)
	if err != nil {
		return r, err
	}
	r.Ring, err = func() (dmaRing, error) { return v.ring, nil }()
	if err != nil {
		return r, err
	}
	r.SendOffset, err = func() (uint64, error) { return v.sendOffset, nil }()
	if err != nil {
		return r, err
	}
	r.Consumer, err = func() (uint32, error) { return v.consumer, nil }()
	if err != nil {
		return r, err
	}
	r.State, err = func() (byte, error) { return v.state, nil }()
	if err != nil {
		return r, err
	}
	r.Control, err = dpa.SaveCheckpointControlChannel(g, v.control)
	if err != nil {
		return r, err
	}
	r.LocalRQ, err = func(v244 *dmaRing) (*dmaRing, error) {
		if v244 == nil {
			return nil, nil
		}
		item, err := func() (dmaRing, error) { return *v244, nil }()
		if err != nil {
			return nil, err
		}
		return &item, nil
	}(v.localRQ)
	if err != nil {
		return r, err
	}
	r.PccTX, err = savepccTXRoute(g, v.pccTX)
	if err != nil {
		return r, err
	}
	r.LocalOutbox, err = savedpaSendOutbox(g, v.localOutbox)
	if err != nil {
		return r, err
	}
	r.LocalCopy, err = queue.SaveCheckpointCopyQueue(g, v.localCopy)
	if err != nil {
		return r, err
	}
	r.LocalSend, err = queue.SaveCheckpointSendQueue(g, v.localSend)
	if err != nil {
		return r, err
	}
	r.LocalReceive, err = queue.SaveCheckpointReceiveQueue(g, v.localReceive)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decoderdmaQP(g *checkpointDecoder, v checkpointrdmaQP) (rdmaQP, error) {
	var r rdmaQP
	var err error
	r.ud, err = loadudQP(g, v.Ud)
	if err != nil {
		return r, err
	}
	r.hostEndpoint, err = func() (bool, error) { return v.HostEndpoint, nil }()
	if err != nil {
		return r, err
	}
	r.pacer, err = loadCheckpointPacer(g, v.Pacer)
	if err != nil {
		return r, err
	}
	r.retryPending, err = func() (bool, error) { return v.RetryPending, nil }()
	if err != nil {
		return r, err
	}
	r.localProducer, err = func() (uint16, error) { return v.LocalProducer, nil }()
	if err != nil {
		return r, err
	}
	r.localPeer, err = func() (uint32, error) { return v.LocalPeer, nil }()
	if err != nil {
		return r, err
	}
	r.hostRingUMEM, err = func() (uint32, error) { return v.HostRingUMEM, nil }()
	if err != nil {
		return r, err
	}
	r.hostDoorbellUMEM, err = func() (uint32, error) { return v.HostDoorbellUMEM, nil }()
	if err != nil {
		return r, err
	}
	r.hostRingOffset, err = func() (uint64, error) { return v.HostRingOffset, nil }()
	if err != nil {
		return r, err
	}
	r.hostDoorbellOffset, err = func() (uint64, error) { return v.HostDoorbellOffset, nil }()
	if err != nil {
		return r, err
	}
	r.dpaOwner, err = func() (uint16, error) { return v.DpaOwner, nil }()
	if err != nil {
		return r, err
	}
	r.dpaDUMEM, err = func() (uint32, error) { return v.DpaDUMEM, nil }()
	if err != nil {
		return r, err
	}
	r.dpaUAR, err = func() (uint32, error) { return v.DpaUAR, nil }()
	if err != nil {
		return r, err
	}
	r.dpaSendCQ, err = func() (uint32, error) { return v.DpaSendCQ, nil }()
	if err != nil {
		return r, err
	}
	r.dpaReceiveCQ, err = func() (uint32, error) { return v.DpaReceiveCQ, nil }()
	if err != nil {
		return r, err
	}
	r.dpaDoorbell, err = func() (uint64, error) { return v.DpaDoorbell, nil }()
	if err != nil {
		return r, err
	}
	r.retired, err = func() (bool, error) { return v.Retired, nil }()
	if err != nil {
		return r, err
	}
	r.send, err = loadrdmaSend(g, v.Send)
	if err != nil {
		return r, err
	}
	r.issued, err = func() (uint32, error) { return v.Issued, nil }()
	if err != nil {
		return r, err
	}
	r.last, err = func() (time.Time, error) { return v.Last, nil }()
	if err != nil {
		return r, err
	}
	r.retries, err = func() (int, error) { return v.Retries, nil }()
	if err != nil {
		return r, err
	}
	r.adaptive, err = rc.RestoreRetry(v.Adaptive)
	if err != nil {
		return r, err
	}
	r.txWindow, err = rc.RestoreTransmit(v.TxWindow)
	if err != nil {
		return r, err
	}
	r.window, err = rc.RestoreWindow[roce.Packet](v.Window)
	if err != nil {
		return r, err
	}
	r.receive, err = decoderdmaReceive(g, v.Receive)
	if err != nil {
		return r, err
	}
	r.msn, err = func() (uint32, error) { return v.Msn, nil }()
	if err != nil {
		return r, err
	}
	r.context, err = func(v245 [232]byte) ([232]byte, error) {
		var r245 [232]byte
		for i := range v245 {
			item, err := func() (byte, error) { return v245[i], nil }()
			if err != nil {
				return r245, err
			}
			r245[i] = item
		}
		return r245, nil
	}(v.Context)
	if err != nil {
		return r, err
	}
	r.ring, err = func() (dmaRing, error) { return v.Ring, nil }()
	if err != nil {
		return r, err
	}
	r.sendOffset, err = func() (uint64, error) { return v.SendOffset, nil }()
	if err != nil {
		return r, err
	}
	r.consumer, err = func() (uint32, error) { return v.Consumer, nil }()
	if err != nil {
		return r, err
	}
	r.state, err = func() (byte, error) { return v.State, nil }()
	if err != nil {
		return r, err
	}
	r.control, err = dpa.LoadCheckpointControlChannel(g, v.Control)
	if err != nil {
		return r, err
	}
	r.localRQ, err = func(v246 *dmaRing) (*dmaRing, error) {
		if v246 == nil {
			return nil, nil
		}
		item, err := func() (dmaRing, error) { return *v246, nil }()
		if err != nil {
			return nil, err
		}
		return &item, nil
	}(v.LocalRQ)
	if err != nil {
		return r, err
	}
	r.pccTX, err = loadpccTXRoute(g, v.PccTX)
	if err != nil {
		return r, err
	}
	r.localOutbox, err = loaddpaSendOutbox(g, v.LocalOutbox)
	if err != nil {
		return r, err
	}
	r.localCopy, err = queue.LoadCheckpointCopyQueue(g, v.LocalCopy)
	if err != nil {
		return r, err
	}
	r.localSend, err = queue.LoadCheckpointSendQueue(g, v.LocalSend)
	if err != nil {
		return r, err
	}
	r.localReceive, err = queue.LoadCheckpointReceiveQueue(g, v.LocalReceive)
	if err != nil {
		return r, err
	}
	return r, nil
}
func saverdmaQP(g *checkpointEncoder, v *rdmaQP) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "rdmaQP"})
	data, err := encoderdmaQP(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadrdmaQP(g *checkpointDecoder, id int) (*rdmaQP, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "rdmaQP" {
		return nil, fmt.Errorf("invalid rdmaQP checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*rdmaQP)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(rdmaQP)
	g.values[id] = v
	var data checkpointrdmaQP
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decoderdmaQP(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointrdmaReceive struct {
	Address   uint64 `json:"address"`
	Key       uint32 `json:"key"`
	Remaining uint32 `json:"remaining"`
	Active    bool   `json:"active"`
}

func encoderdmaReceive(g *checkpointEncoder, v rdmaReceive) (checkpointrdmaReceive, error) {
	var r checkpointrdmaReceive
	var err error
	r.Address, err = func() (uint64, error) { return v.address, nil }()
	if err != nil {
		return r, err
	}
	r.Key, err = func() (uint32, error) { return v.key, nil }()
	if err != nil {
		return r, err
	}
	r.Remaining, err = func() (uint32, error) { return v.remaining, nil }()
	if err != nil {
		return r, err
	}
	r.Active, err = func() (bool, error) { return v.active, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decoderdmaReceive(g *checkpointDecoder, v checkpointrdmaReceive) (rdmaReceive, error) {
	var r rdmaReceive
	var err error
	r.address, err = func() (uint64, error) { return v.Address, nil }()
	if err != nil {
		return r, err
	}
	r.key, err = func() (uint32, error) { return v.Key, nil }()
	if err != nil {
		return r, err
	}
	r.remaining, err = func() (uint32, error) { return v.Remaining, nil }()
	if err != nil {
		return r, err
	}
	r.active, err = func() (bool, error) { return v.Active, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saverdmaReceive(g *checkpointEncoder, v *rdmaReceive) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "rdmaReceive"})
	data, err := encoderdmaReceive(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadrdmaReceive(g *checkpointDecoder, id int) (*rdmaReceive, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "rdmaReceive" {
		return nil, fmt.Errorf("invalid rdmaReceive checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*rdmaReceive)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(rdmaReceive)
	g.values[id] = v
	var data checkpointrdmaReceive
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decoderdmaReceive(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointrdmaSend struct {
	RetryNext    int      `json:"retryNext"`
	RetryEnd     int      `json:"retryEnd"`
	Next         int      `json:"next"`
	Sent         int      `json:"sent"`
	Counter      uint32   `json:"counter"`
	Frames       [][]byte `json:"frames"`
	Index        int      `json:"index"`
	Psn          uint32   `json:"psn"`
	Blocks       uint32   `json:"blocks"`
	Control      [16]byte `json:"control"`
	Acknowledged bool     `json:"acknowledged"`
	Failure      byte     `json:"failure"`
}

func encoderdmaSend(g *checkpointEncoder, v rdmaSend) (checkpointrdmaSend, error) {
	var r checkpointrdmaSend
	var err error
	if g.configurationOnly {
		v = configurationrdmaSend(v)
	}
	r.RetryNext, err = func() (int, error) { return v.retryNext, nil }()
	if err != nil {
		return r, err
	}
	r.RetryEnd, err = func() (int, error) { return v.retryEnd, nil }()
	if err != nil {
		return r, err
	}
	r.Next, err = saverdmaSend(g, v.next)
	if err != nil {
		return r, err
	}
	r.Sent, err = func() (int, error) { return v.sent, nil }()
	if err != nil {
		return r, err
	}
	r.Counter, err = func() (uint32, error) { return v.counter, nil }()
	if err != nil {
		return r, err
	}
	r.Frames, err = func(v247 [][]byte) ([][]byte, error) {
		if v247 == nil {
			return nil, nil
		}
		r247 := make([][]byte, len(v247))
		for i := range v247 {
			item, err := func(v248 []byte) ([]byte, error) {
				if v248 == nil {
					return nil, nil
				}
				r248 := make([]byte, len(v248))
				for i := range v248 {
					item, err := func() (byte, error) { return v248[i], nil }()
					if err != nil {
						return r248, err
					}
					r248[i] = item
				}
				return r248, nil
			}(v247[i])
			if err != nil {
				return r247, err
			}
			r247[i] = item
		}
		return r247, nil
	}(v.frames)
	if err != nil {
		return r, err
	}
	r.Index, err = func() (int, error) { return v.index, nil }()
	if err != nil {
		return r, err
	}
	r.Psn, err = func() (uint32, error) { return v.psn, nil }()
	if err != nil {
		return r, err
	}
	r.Blocks, err = func() (uint32, error) { return v.blocks, nil }()
	if err != nil {
		return r, err
	}
	r.Control, err = func(v249 [16]byte) ([16]byte, error) {
		var r249 [16]byte
		for i := range v249 {
			item, err := func() (byte, error) { return v249[i], nil }()
			if err != nil {
				return r249, err
			}
			r249[i] = item
		}
		return r249, nil
	}(v.control)
	if err != nil {
		return r, err
	}
	r.Acknowledged, err = func() (bool, error) { return v.acknowledged, nil }()
	if err != nil {
		return r, err
	}
	r.Failure, err = func() (byte, error) { return v.failure, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decoderdmaSend(g *checkpointDecoder, v checkpointrdmaSend) (rdmaSend, error) {
	var r rdmaSend
	var err error
	r.retryNext, err = func() (int, error) { return v.RetryNext, nil }()
	if err != nil {
		return r, err
	}
	r.retryEnd, err = func() (int, error) { return v.RetryEnd, nil }()
	if err != nil {
		return r, err
	}
	r.next, err = loadrdmaSend(g, v.Next)
	if err != nil {
		return r, err
	}
	r.sent, err = func() (int, error) { return v.Sent, nil }()
	if err != nil {
		return r, err
	}
	r.counter, err = func() (uint32, error) { return v.Counter, nil }()
	if err != nil {
		return r, err
	}
	r.frames, err = func(v250 [][]byte) ([][]byte, error) {
		if v250 == nil {
			return nil, nil
		}
		r250 := make([][]byte, len(v250))
		for i := range v250 {
			item, err := func(v251 []byte) ([]byte, error) {
				if v251 == nil {
					return nil, nil
				}
				r251 := make([]byte, len(v251))
				for i := range v251 {
					item, err := func() (byte, error) { return v251[i], nil }()
					if err != nil {
						return r251, err
					}
					r251[i] = item
				}
				return r251, nil
			}(v250[i])
			if err != nil {
				return r250, err
			}
			r250[i] = item
		}
		return r250, nil
	}(v.Frames)
	if err != nil {
		return r, err
	}
	r.index, err = func() (int, error) { return v.Index, nil }()
	if err != nil {
		return r, err
	}
	r.psn, err = func() (uint32, error) { return v.Psn, nil }()
	if err != nil {
		return r, err
	}
	r.blocks, err = func() (uint32, error) { return v.Blocks, nil }()
	if err != nil {
		return r, err
	}
	r.control, err = func(v252 [16]byte) ([16]byte, error) {
		var r252 [16]byte
		for i := range v252 {
			item, err := func() (byte, error) { return v252[i], nil }()
			if err != nil {
				return r252, err
			}
			r252[i] = item
		}
		return r252, nil
	}(v.Control)
	if err != nil {
		return r, err
	}
	r.acknowledged, err = func() (bool, error) { return v.Acknowledged, nil }()
	if err != nil {
		return r, err
	}
	r.failure, err = func() (byte, error) { return v.Failure, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saverdmaSend(g *checkpointEncoder, v *rdmaSend) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "rdmaSend"})
	data, err := encoderdmaSend(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadrdmaSend(g *checkpointDecoder, id int) (*rdmaSend, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "rdmaSend" {
		return nil, fmt.Errorf("invalid rdmaSend checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*rdmaSend)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(rdmaSend)
	g.values[id] = v
	var data checkpointrdmaSend
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decoderdmaSend(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointregisteredKey struct {
	Device bool   `json:"device"`
	Owner  uint16 `json:"owner"`
	Memory uint32 `json:"memory"`
	Offset uint64 `json:"offset"`
	Klm    []byte `json:"klm"`
}

func encoderegisteredKey(g *checkpointEncoder, v registeredKey) (checkpointregisteredKey, error) {
	var r checkpointregisteredKey
	var err error
	r.Device, err = func() (bool, error) { return v.device, nil }()
	if err != nil {
		return r, err
	}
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
	r.Klm, err = func(v253 []byte) ([]byte, error) {
		if v253 == nil {
			return nil, nil
		}
		r253 := make([]byte, len(v253))
		for i := range v253 {
			item, err := func() (byte, error) { return v253[i], nil }()
			if err != nil {
				return r253, err
			}
			r253[i] = item
		}
		return r253, nil
	}(v.klm)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decoderegisteredKey(g *checkpointDecoder, v checkpointregisteredKey) (registeredKey, error) {
	var r registeredKey
	var err error
	r.device, err = func() (bool, error) { return v.Device, nil }()
	if err != nil {
		return r, err
	}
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
	r.klm, err = func(v254 []byte) ([]byte, error) {
		if v254 == nil {
			return nil, nil
		}
		r254 := make([]byte, len(v254))
		for i := range v254 {
			item, err := func() (byte, error) { return v254[i], nil }()
			if err != nil {
				return r254, err
			}
			r254[i] = item
		}
		return r254, nil
	}(v.Klm)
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	r.Outgoing, err = func(v255 map[resourceKey]uint32) ([]struct {
		Key   checkpointresourceKey
		Value uint32
	}, error) {
		if v255 == nil {
			return nil, nil
		}
		r255 := make([]struct {
			Key   checkpointresourceKey
			Value uint32
		}, 0, len(v255))
		for key, value := range v255 {
			k, err := encoderesourceKey(g, key)
			if err != nil {
				return nil, err
			}
			val, err := func() (uint32, error) { return value, nil }()
			if err != nil {
				return nil, err
			}
			r255 = append(r255, struct {
				Key   checkpointresourceKey
				Value uint32
			}{k, val})
		}
		return r255, nil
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
	r.outgoing, err = func(v256 []struct {
		Key   checkpointresourceKey
		Value uint32
	}) (map[resourceKey]uint32, error) {
		if v256 == nil {
			return nil, nil
		}
		r256 := make(map[resourceKey]uint32, len(v256))
		for _, pair := range v256 {
			k, err := decoderesourceKey(g, pair.Key)
			if err != nil {
				return nil, err
			}
			value, err := func() (uint32, error) { return pair.Value, nil }()
			if err != nil {
				return nil, err
			}
			if _, exists := r256[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r256[k] = value
		}
		return r256, nil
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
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
	State sfstate.State `json:"State"`
	Model int           `json:"model"`
}

func encodesubfunction(g *checkpointEncoder, v subfunction) (checkpointsubfunction, error) {
	var r checkpointsubfunction
	var err error
	r.State, err = func() (sfstate.State, error) { return v.State, nil }()
	if err != nil {
		return r, err
	}
	r.Model, err = saveModel(g, v.model)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodesubfunction(g *checkpointDecoder, v checkpointsubfunction) (subfunction, error) {
	var r subfunction
	var err error
	r.State, err = func() (sfstate.State, error) { return v.State, nil }()
	if err != nil {
		return r, err
	}
	r.model, err = loadModel(g, v.Model)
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodesubfunction(g, data)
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodetrafficCount(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointudQP struct {
	Owner    uint16  `json:"owner"`
	Receive  dmaRing `json:"receive"`
	Consumer uint32  `json:"consumer"`
}

func encodeudQP(g *checkpointEncoder, v udQP) (checkpointudQP, error) {
	var r checkpointudQP
	var err error
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.Receive, err = func() (dmaRing, error) { return v.receive, nil }()
	if err != nil {
		return r, err
	}
	r.Consumer, err = func() (uint32, error) { return v.consumer, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodeudQP(g *checkpointDecoder, v checkpointudQP) (udQP, error) {
	var r udQP
	var err error
	r.owner, err = func() (uint16, error) { return v.Owner, nil }()
	if err != nil {
		return r, err
	}
	r.receive, err = func() (dmaRing, error) { return v.Receive, nil }()
	if err != nil {
		return r, err
	}
	r.consumer, err = func() (uint32, error) { return v.Consumer, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func saveudQP(g *checkpointEncoder, v *udQP) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "udQP"})
	data, err := encodeudQP(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadudQP(g *checkpointDecoder, id int) (*udQP, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "udQP" {
		return nil, fmt.Errorf("invalid udQP checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*udQP)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(udQP)
	g.values[id] = v
	var data checkpointudQP
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeudQP(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointuserMemory struct {
	Owner     uint16   `json:"owner"`
	PageShift uint     `json:"PageShift"`
	Offset    uint32   `json:"offset"`
	Pages     []uint64 `json:"Pages"`
}

func encodeuserMemory(g *checkpointEncoder, v userMemory) (checkpointuserMemory, error) {
	var r checkpointuserMemory
	var err error
	r.Owner, err = func() (uint16, error) { return v.owner, nil }()
	if err != nil {
		return r, err
	}
	r.PageShift, err = func() (uint, error) { return v.PageShift, nil }()
	if err != nil {
		return r, err
	}
	r.Offset, err = func() (uint32, error) { return v.offset, nil }()
	if err != nil {
		return r, err
	}
	r.Pages, err = func(v257 []uint64) ([]uint64, error) {
		if v257 == nil {
			return nil, nil
		}
		r257 := make([]uint64, len(v257))
		for i := range v257 {
			item, err := func() (uint64, error) { return v257[i], nil }()
			if err != nil {
				return r257, err
			}
			r257[i] = item
		}
		return r257, nil
	}(v.Pages)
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
	r.PageShift, err = func() (uint, error) { return v.PageShift, nil }()
	if err != nil {
		return r, err
	}
	r.offset, err = func() (uint32, error) { return v.Offset, nil }()
	if err != nil {
		return r, err
	}
	r.Pages, err = func(v258 []uint64) ([]uint64, error) {
		if v258 == nil {
			return nil, nil
		}
		r258 := make([]uint64, len(v258))
		for i := range v258 {
			item, err := func() (uint64, error) { return v258[i], nil }()
			if err != nil {
				return r258, err
			}
			r258[i] = item
		}
		return r258, nil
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
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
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
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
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
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodeuserMemory(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointvfVport struct {
	Snapshot     functioncontrol.VportSnapshot `json:"snapshot"`
	Present      bool                          `json:"present"`
	Admin        byte                          `json:"admin"`
	Mac          [6]byte                       `json:"mac"`
	Guid         functioncontrol.VFGUIDPolicy  `json:"guid"`
	Subscription [256]byte                     `json:"subscription"`
	Pending      []struct {
		Key   byte
		Value int
	} `json:"pending"`
}

func encodevfVport(g *checkpointEncoder, v vfVport) (checkpointvfVport, error) {
	var r checkpointvfVport
	var err error
	r.Snapshot, err = func() (functioncontrol.VportSnapshot, error) { return v.snapshot, nil }()
	if err != nil {
		return r, err
	}
	r.Present, err = func() (bool, error) { return v.present, nil }()
	if err != nil {
		return r, err
	}
	r.Admin, err = func() (byte, error) { return v.admin, nil }()
	if err != nil {
		return r, err
	}
	r.Mac, err = func(v259 [6]byte) ([6]byte, error) {
		var r259 [6]byte
		for i := range v259 {
			item, err := func() (byte, error) { return v259[i], nil }()
			if err != nil {
				return r259, err
			}
			r259[i] = item
		}
		return r259, nil
	}(v.mac)
	if err != nil {
		return r, err
	}
	r.Guid, err = func() (functioncontrol.VFGUIDPolicy, error) { return v.guid, nil }()
	if err != nil {
		return r, err
	}
	r.Subscription, err = func(v260 [256]byte) ([256]byte, error) {
		var r260 [256]byte
		for i := range v260 {
			item, err := func() (byte, error) { return v260[i], nil }()
			if err != nil {
				return r260, err
			}
			r260[i] = item
		}
		return r260, nil
	}(v.subscription)
	if err != nil {
		return r, err
	}
	r.Pending, err = func(v261 map[byte]*eventQueue) ([]struct {
		Key   byte
		Value int
	}, error) {
		if v261 == nil {
			return nil, nil
		}
		r261 := make([]struct {
			Key   byte
			Value int
		}, 0, len(v261))
		for key, value := range v261 {
			k, err := func() (byte, error) { return key, nil }()
			if err != nil {
				return nil, err
			}
			val, err := saveeventQueue(g, value)
			if err != nil {
				return nil, err
			}
			r261 = append(r261, struct {
				Key   byte
				Value int
			}{k, val})
		}
		return r261, nil
	}(v.pending)
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodevfVport(g *checkpointDecoder, v checkpointvfVport) (vfVport, error) {
	var r vfVport
	var err error
	r.snapshot, err = func() (functioncontrol.VportSnapshot, error) { return v.Snapshot, nil }()
	if err != nil {
		return r, err
	}
	r.present, err = func() (bool, error) { return v.Present, nil }()
	if err != nil {
		return r, err
	}
	r.admin, err = func() (byte, error) { return v.Admin, nil }()
	if err != nil {
		return r, err
	}
	r.mac, err = func(v262 [6]byte) ([6]byte, error) {
		var r262 [6]byte
		for i := range v262 {
			item, err := func() (byte, error) { return v262[i], nil }()
			if err != nil {
				return r262, err
			}
			r262[i] = item
		}
		return r262, nil
	}(v.Mac)
	if err != nil {
		return r, err
	}
	r.guid, err = func() (functioncontrol.VFGUIDPolicy, error) { return v.Guid, nil }()
	if err != nil {
		return r, err
	}
	r.subscription, err = func(v263 [256]byte) ([256]byte, error) {
		var r263 [256]byte
		for i := range v263 {
			item, err := func() (byte, error) { return v263[i], nil }()
			if err != nil {
				return r263, err
			}
			r263[i] = item
		}
		return r263, nil
	}(v.Subscription)
	if err != nil {
		return r, err
	}
	r.pending, err = func(v264 []struct {
		Key   byte
		Value int
	}) (map[byte]*eventQueue, error) {
		if v264 == nil {
			return nil, nil
		}
		r264 := make(map[byte]*eventQueue, len(v264))
		for _, pair := range v264 {
			k, err := func() (byte, error) { return pair.Key, nil }()
			if err != nil {
				return nil, err
			}
			value, err := loadeventQueue(g, pair.Value)
			if err != nil {
				return nil, err
			}
			if _, exists := r264[k]; exists {
				return nil, fmt.Errorf("duplicate checkpoint map key")
			}
			r264[k] = value
		}
		return r264, nil
	}(v.Pending)
	if err != nil {
		return r, err
	}
	return r, nil
}
func savevfVport(g *checkpointEncoder, v *vfVport) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "vfVport"})
	data, err := encodevfVport(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadvfVport(g *checkpointDecoder, id int) (*vfVport, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "vfVport" {
		return nil, fmt.Errorf("invalid vfVport checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*vfVport)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(vfVport)
	g.values[id] = v
	var data checkpointvfVport
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodevfVport(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointvlanPopEdit struct {
	Tags    byte `json:"tags"`
	Reparse bool `json:"reparse"`
}

func encodevlanPopEdit(g *checkpointEncoder, v vlanPopEdit) (checkpointvlanPopEdit, error) {
	var r checkpointvlanPopEdit
	var err error
	r.Tags, err = func() (byte, error) { return v.tags, nil }()
	if err != nil {
		return r, err
	}
	r.Reparse, err = func() (bool, error) { return v.reparse, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodevlanPopEdit(g *checkpointDecoder, v checkpointvlanPopEdit) (vlanPopEdit, error) {
	var r vlanPopEdit
	var err error
	r.tags, err = func() (byte, error) { return v.Tags, nil }()
	if err != nil {
		return r, err
	}
	r.reparse, err = func() (bool, error) { return v.Reparse, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savevlanPopEdit(g *checkpointEncoder, v *vlanPopEdit) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "vlanPopEdit"})
	data, err := encodevlanPopEdit(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadvlanPopEdit(g *checkpointDecoder, id int) (*vlanPopEdit, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "vlanPopEdit" {
		return nil, fmt.Errorf("invalid vlanPopEdit checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*vlanPopEdit)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(vlanPopEdit)
	g.values[id] = v
	var data checkpointvlanPopEdit
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodevlanPopEdit(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointvlanPushEdit struct {
	Header  uint32 `json:"header"`
	Reparse bool   `json:"reparse"`
}

func encodevlanPushEdit(g *checkpointEncoder, v vlanPushEdit) (checkpointvlanPushEdit, error) {
	var r checkpointvlanPushEdit
	var err error
	r.Header, err = func() (uint32, error) { return v.header, nil }()
	if err != nil {
		return r, err
	}
	r.Reparse, err = func() (bool, error) { return v.reparse, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodevlanPushEdit(g *checkpointDecoder, v checkpointvlanPushEdit) (vlanPushEdit, error) {
	var r vlanPushEdit
	var err error
	r.header, err = func() (uint32, error) { return v.Header, nil }()
	if err != nil {
		return r, err
	}
	r.reparse, err = func() (bool, error) { return v.Reparse, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savevlanPushEdit(g *checkpointEncoder, v *vlanPushEdit) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "vlanPushEdit"})
	data, err := encodevlanPushEdit(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadvlanPushEdit(g *checkpointDecoder, id int) (*vlanPushEdit, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "vlanPushEdit" {
		return nil, fmt.Errorf("invalid vlanPushEdit checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*vlanPushEdit)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(vlanPushEdit)
	g.values[id] = v
	var data checkpointvlanPushEdit
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodevlanPushEdit(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

type checkpointvxlanDecapEdit struct {
	Reparse bool `json:"reparse"`
}

func encodevxlanDecapEdit(g *checkpointEncoder, v vxlanDecapEdit) (checkpointvxlanDecapEdit, error) {
	var r checkpointvxlanDecapEdit
	var err error
	r.Reparse, err = func() (bool, error) { return v.reparse, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func decodevxlanDecapEdit(g *checkpointDecoder, v checkpointvxlanDecapEdit) (vxlanDecapEdit, error) {
	var r vxlanDecapEdit
	var err error
	r.reparse, err = func() (bool, error) { return v.Reparse, nil }()
	if err != nil {
		return r, err
	}
	return r, nil
}
func savevxlanDecapEdit(g *checkpointEncoder, v *vxlanDecapEdit) (int, error) {
	if v == nil {
		return 0, nil
	}
	if id, ok := g.ids[v]; ok {
		return id, nil
	}
	if len(g.nodes) >= checkpointGraphNodeLimit {
		return 0, fmt.Errorf("checkpoint graph exceeds %d nodes", checkpointGraphNodeLimit)
	}
	id := len(g.nodes) + 1
	g.ids[v] = id
	g.nodes = append(g.nodes, checkpointNode{Kind: "vxlanDecapEdit"})
	data, err := encodevxlanDecapEdit(g, *v)
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return 0, err
	}
	if err := g.recordNode(id, encoded); err != nil {
		return 0, err
	}
	return id, nil
}
func loadvxlanDecapEdit(g *checkpointDecoder, id int) (*vxlanDecapEdit, error) {
	if id == 0 {
		return nil, nil
	}
	if id < 1 || id > len(g.nodes) || g.nodes[id-1].Kind != "vxlanDecapEdit" {
		return nil, fmt.Errorf("invalid vxlanDecapEdit checkpoint reference %d", id)
	}
	if v, ok := g.values[id]; ok {
		typed, ok := v.(*vxlanDecapEdit)
		if !ok {
			return nil, fmt.Errorf("checkpoint reference type mismatch")
		}
		return typed, nil
	}
	v := new(vxlanDecapEdit)
	g.values[id] = v
	var data checkpointvxlanDecapEdit
	if err := decodeCheckpointJSON(g.nodes[id-1].Data, &data); err != nil {
		return nil, err
	}
	value, err := decodevxlanDecapEdit(g, data)
	if err != nil {
		return nil, err
	}
	*v = value
	return v, nil
}

func applyCheckpointModel(dst, src *Model) {
	dst.connectX9 = src.connectX9
	dst.nvSRIOV = src.nvSRIOV
	dst.hostVFMax = src.hostVFMax
	dst.remoteVFCount = src.remoteVFCount
	dst.vfDefaultMAC = src.vfDefaultMAC
	dst.vfDefaultGUID = src.vfDefaultGUID
	dst.vfCount = src.vfCount
	dst.vfLimit = src.vfLimit
	dst.vfEnabled = src.vfEnabled
	dst.vfVports = src.vfVports
	dst.pccReactionPoint = src.pccReactionPoint
	dst.givenPages = src.givenPages
	dst.counters = src.counters
	dst.vportCounterBase = src.vportCounterBase
	dst.function = src.function
	dst.sfSupported = src.sfSupported
	dst.sfCount = src.sfCount
	dst.sfLogSizeKiB = src.sfLogSizeKiB
	dst.sfs = src.sfs
	dst.sfEvents = src.sfEvents
	dst.sfC0Pass = src.sfC0Pass
	dst.pendingSFs = src.pendingSFs
	dst.hwsLeaves = src.hwsLeaves
	dst.resourceLife = src.resourceLife
	dst.retiredSlots = src.retiredSlots
	dst.flowCounters = src.flowCounters
	dst.meters = src.meters
	dst.tables = src.tables
	dst.modifyHeaders = src.modifyHeaders
	dst.ingressRoots = src.ingressRoots
	dst.egressRoots = src.egressRoots
	dst.managerC0Pass = src.managerC0Pass
	dst.rootTable = src.rootTable
	dst.txRoot = src.txRoot
	dst.fdbRoot = src.fdbRoot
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
	dst.userContexts = src.userContexts
	dst.toolsContexts = src.toolsContexts
	dst.userMemory = src.userMemory
	dst.portChangePending = src.portChangePending
	dst.linkRateMbps = src.linkRateMbps
	dst.port = src.port
	dst.embedded = src.embedded
	dst.plane = src.plane
	dst.eswitchManager = src.eswitchManager
	dst.managedHost = src.managedHost
	dst.hostEnabled = src.hostEnabled
	dst.hostAdmin = src.hostAdmin
	dst.remoteAdmin = src.remoteAdmin
	dst.hostCVLAN = src.hostCVLAN
	dst.deviceGUID = src.deviceGUID
	dst.hostFactoryMAC = src.hostFactoryMAC
	dst.remoteVport = src.remoteVport
	dst.remoteVportPresent = src.remoteVportPresent
	dst.remoteVportEvents = src.remoteVportEvents
	dst.remoteVportPending = src.remoteVportPending
	dst.functionChangePending = src.functionChangePending
	dst.wireUp = src.wireUp
	dst.managedWireQueue = src.managedWireQueue
	dst.roceAddresses = src.roceAddresses
	dst.nextRDMAQP = src.nextRDMAQP
	dst.nextPCCConfigID = src.nextPCCConfigID
	dst.nextDPAUARID = src.nextDPAUARID
	dst.nextDPAOutboxID = src.nextDPAOutboxID
	dst.nextDPAThreadID = src.nextDPAThreadID
	dst.nextDPAWindowID = src.nextDPAWindowID
	dst.nextDPAProcessID = src.nextDPAProcessID
	dst.preboot = src.preboot
	dst.multiportGeneration = src.multiportGeneration
	dst.remoteRootToken = src.remoteRootToken
	dst.remoteRootEpoch = src.remoteRootEpoch
	dst.remoteRoot = src.remoteRoot
	dst.remoteRootOwner = src.remoteRootOwner
	dst.multiportVportLag = src.multiportVportLag
	dst.multiportForward = src.multiportForward
	dst.rdmaQPs = src.rdmaQPs
	dst.pccResponder = src.pccResponder
	dst.dpaProcessEvents = src.dpaProcessEvents
	dst.dpaProcesses = src.dpaProcesses
	dst.dpaUARs = src.dpaUARs
	dst.dpaOutboxes = src.dpaOutboxes
	dst.dpaThreads = src.dpaThreads
	dst.dpaWindows = src.dpaWindows
	dst.dpaProcessIDs = src.dpaProcessIDs
	dst.pccConfigs = src.pccConfigs
	dst.resourceLimits = src.resourceLimits
}
