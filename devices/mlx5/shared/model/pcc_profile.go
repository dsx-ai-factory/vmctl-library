// SPDX-License-Identifier: Apache-2.0
package model

import "github.com/nvidia-dev/vmctl/devices/mlx5/shared/dpa"

// ConfigurePCCReactionPoint opts the attachment into the implemented default
// RP event/rate path. Libraries must be explicitly provisioned first. Runtime
// process/configuration creation still validates images, resources and workers.
func (m *Model) ConfigurePCCReactionPoint(enabled bool) error {
	if m.initialized || len(m.dpaProcessIDs) != 0 {
		return dpa.ErrBusy
	}
	if enabled && len(m.dpaLibraries["libflexio-al-cp.so"]) == 0 {
		return dpa.ErrPermission
	}
	m.pccReactionPoint = enabled
	return nil
}
