// SPDX-License-Identifier: Apache-2.0
package model

func (m *Model) deviceName() string {
	if m.connectX9 {
		return "ConnectX-9"
	}
	return "BF4"
}
func (m *Model) inventoryName() string {
	if m.connectX9 {
		return "ConnectX-9"
	}
	return "BlueField-4"
}
