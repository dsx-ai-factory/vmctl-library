// SPDX-License-Identifier: Apache-2.0
package functionpeer

// Port names are part of each frontend's attachment contract.
func (e *Endpoint) peerPort(host bool, plane uint8) string {
	role := "dpu"
	suffix := "-b"
	if e.connectX9 {
		role, suffix = "ecpf", "1"
	}
	if host {
		role = "host"
	}
	if plane == 1 {
		role += suffix
	}
	return role
}
