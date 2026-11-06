//go:build connectx9

// SPDX-License-Identifier: Apache-2.0
package functionpeer

import (
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/pcccontrol"
	"github.com/nvidia-dev/vmctl/pkg/device"
	"testing"
)

func TestPCCSiblingMembership(t *testing.T) {
	a := &bus{self: "a", members: []device.PeerInfo{{ID: "b", Port: "ecpf1", Connected: true}}}
	b := &bus{self: "b", members: []device.PeerInfo{{ID: "a", Port: "ecpf", Connected: true}}}
	a.target = b
	b.target = a
	primary, _ := newProfilePeerPlane(a, true, 0)
	secondary, _ := newProfilePeerPlane(b, true, 1)
	calls := 0
	primary.EnablePCC(func(_ bool, p []byte) byte { calls++; p[8] = 23; return 0 })
	secondary.EnablePCC(nil)
	pump := func() {
		for range 4 {
			if err := primary.Poll(); err != nil {
				t.Fatal(err)
			}
			if err := secondary.Poll(); err != nil {
				t.Fatal(err)
			}
		}
	}
	pump()
	p := make([]byte, 252)
	if secondary.AccessPCC(true, p) != pcccontrol.Pending {
		t.Fatal("early completion")
	}
	pump()
	if secondary.AccessPCC(true, p) != 0 || p[8] != 23 || calls != 1 {
		t.Fatal("missing real reply", calls)
	}
	b.members = append(b.members, device.PeerInfo{ID: "other", Port: "ecpf", Connected: true})
	pump()
	if secondary.AccessPCC(true, p) != 8 {
		t.Fatal("ambiguous owner accepted")
	}
	b.members = b.members[:1]
	b.members[0].Port = "host"
	pump()
	if secondary.AccessPCC(true, p) != 8 {
		t.Fatal("host granted PCC authority")
	}
}
