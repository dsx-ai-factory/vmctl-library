// SPDX-License-Identifier: Apache-2.0
package functionpeer

import (
	"github.com/nvidia-dev/vmctl/pkg/device"
	"github.com/nvidia-dev/vmctl/shared/mlx5/pcccontrol"
)

// EnablePCC admits only the unique other ECPF on this native card. Host,
// VF and unrelated native device attachments never gain register authority.
func (e *Endpoint) EnablePCC(handler func(bool, []byte) byte) {
	if !e.manager {
		return
	}
	e.pcc = pcccontrol.New(e.plane == 0, handler)
}
func (e *Endpoint) pccMembership() {
	if e.pcc == nil {
		return
	}
	role := "ecpf"
	if e.plane == 0 {
		role = "ecpf1"
	}
	id := ""
	count := 0
	for _, p := range e.members {
		if p.Port == role {
			count++
			if p.Connected {
				id = string(p.ID)
			}
		}
	}
	if count != 1 {
		id = ""
	}
	e.pcc.Connect(id)
}
func (e *Endpoint) pollPCC() {
	if e.pcc == nil {
		return
	}
	e.pcc.Poll(func(id string, p []byte) bool {
		return e.peers.TrySend(device.PeerID(id), p) == device.SendQueued
	})
}
func (e *Endpoint) AccessPCC(write bool, payload []byte) byte {
	if e.pcc == nil || !e.manager || e.plane != 1 {
		return 8
	}
	status := e.pcc.Exchange(write, payload)
	if status == pcccontrol.Pending {
		e.notify()
	}
	return status
}
