//go:build connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// TestCX9TransferProxyPreservesUplinkPlane replays the destination-resolution
// hypothesis from the Spark4 A5p0/A5p3 captures. Linux exposes each independent
// RDMA context's uplink at IB port 66, with vport 0xffff and owners 2/8. Public
// DPDK flow_hw_create_vport_actions resolves same-switch destinations through
// one proxy context and the destination's context-local IB port index.
//
// This deliberately models that userspace proxy choice; it does not run Linux,
// DPDK, or DOCA, and is not a replay of an extracted live STC. The actual STC,
// GTA installation, flow lookup, and output delivery below use the device model.
// Do not fix the test by teaching its proxy lookup the requested plane: that
// information is precisely what the shared-domain/local-index boundary loses.
func TestCX9TransferProxyPreservesUplinkPlane(t *testing.T) {
	for _, targetPlane := range []uint8{0, 3} {
		name := "local_plane0"
		if targetPlane == 3 {
			name = "sibling_plane3"
		}
		t.Run(name, func(t *testing.T) {
			type endpoint struct {
				model          *Model
				memory         *memory
				wire           *testLink
				sq, rtc, table uint32
				domain         uint64
				owner          uint16
			}
			var endpoints [4]*endpoint
			proxies := make(map[uint64]*endpoint)
			for _, plane := range []uint8{0, 3} {
				m, mem := newTestModel(t)
				if err := m.ConfigurePlane(plane); err != nil {
					t.Fatal(err)
				}
				m.ConfigureFunction(true, true, 0x020000095001, nil)
				m.ConfigureESwitchManager(true)
				m.remoteAdmin = 2
				m.enabled, m.initialized = true, true
				m.setHostGate(true)
				_, _, wire, sq, rtc, table := gtaFixtureModel(t, m, mem)
				port := firmware(t, m, 0x754, make([]byte, 16), 272)
				caps := firmware(t, m, 0x100, make([]byte, 16), 4112)
				if port[0] != 0 || caps[0] != 0 {
					t.Fatal("topology discovery failed")
				}
				e := &endpoint{m, mem, wire, sq, rtc, table,
					get(port[16:], "nic_vport_context", "system_image_guid"),
					uint16(get(caps[16:], "cmd_hca_cap", "vhca_id"))}
				endpoints[plane] = e
				if proxies[e.domain] == nil {
					proxies[e.domain] = e
				}
			}
			target := endpoints[targetPlane]
			proxy := proxies[target.domain]
			// The repeated context-local uplink index resolves to the proxy's
			// owner. Make that owner explicit in the real HWS destination STC.
			stc := binary.BigEndian.Uint32(proxy.model.hwsLeaves[resourceKey{hwsRTC, proxy.rtc}].context[32:36])
			modify := stcModify(0, stc, 1, 0x86, 3, 0)
			binary.BigEndian.PutUint16(modify[48:50], proxy.owner)
			modify[52] = 0x80 // eswitch_owner_vhca_id_valid
			mustCommand(t, proxy.model, 0xa01, modify)
			gtaRoot(t, proxy.model, proxy.table)
			frame := ethernetFrame()
			postGTA(t, proxy.model, proxy.memory, proxy.sq, gtaWQE(proxy.sq, proxy.rtc, 0, false, frame))
			if proxy.memory.data[0x4003f] != 0 {
				t.Fatalf("GTA programming failed: CQE=%x", proxy.memory.data[0x40000:0x40040])
			}
			proxy.model.forwardManaged(hostVport, 0, frame)
			if len(target.wire.tx) != 1 || !bytes.Equal(target.wire.tx[0], frame) {
				t.Fatalf("uplink destination alias: requested plane=%d owner=%d, proxy plane=%d owner=%d, switch=%#x; wire packets plane0=%d plane3=%d",
					targetPlane, target.owner, proxy.model.plane, proxy.owner, target.domain,
					len(endpoints[0].wire.tx), len(endpoints[3].wire.tx))
			}
			for plane, e := range endpoints {
				if e != nil && plane != int(targetPlane) && len(e.wire.tx) != 0 {
					t.Fatalf("packet also escaped onto plane %d", plane)
				}
			}
		})
	}
}
