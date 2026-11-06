//go:build connectx9

package functionpeer

import "github.com/nvidia-dev/vmctl/pkg/device"

func newProfilePeerPlane(p device.Peers, m bool, plane uint8) (*Endpoint, error) {
	return NewConnectX9Plane(p, m, plane)
}
func newProfilePeer(p device.Peers, m bool) (*Endpoint, error) { return newProfilePeerPlane(p, m, 0) }
