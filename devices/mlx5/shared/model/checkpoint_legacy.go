// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/json"
	"fmt"
)

func upgradeLegacyDPAFields(graph *checkpointGraph) error {
	count := len(graph.Nodes)
	for i := 0; i < count; i++ {
		n := &graph.Nodes[i]
		var fields map[string]json.RawMessage
		if err := decodeCheckpointJSON(n.Data, &fields); err != nil {
			return err
		}
		var defaults map[string]json.RawMessage
		switch n.Kind {
		case "Model":
			defaults = map[string]json.RawMessage{"dpaProcessEvents": json.RawMessage(`null`), "dpaProcesses": json.RawMessage(`0`), "dpaUARs": json.RawMessage(`null`), "dpaOutboxes": json.RawMessage(`null`), "dpaThreads": json.RawMessage(`null`), "dpaWindows": json.RawMessage(`null`), "dpaProcessIDs": json.RawMessage(`null`), "pccConfigs": json.RawMessage(`null`)}
		case "completionQueue":
			defaults = map[string]json.RawMessage{"armOutbox": json.RawMessage(`0`)}
		case "rdmaQP":
			defaults = map[string]json.RawMessage{"control": json.RawMessage(`0`), "localRQ": json.RawMessage(`null`), "pccTX": json.RawMessage(`0`), "localOutbox": json.RawMessage(`0`), "localCopy": json.RawMessage(`0`), "localSend": json.RawMessage(`0`), "localReceive": json.RawMessage(`0`)}
			if raw, ok := fields["pacer"]; ok {
				if string(raw) == "null" {
					fields["pacer"] = json.RawMessage(`0`)
				} else {
					// Legacy pacers were embedded. New graph nodes retain PCC/QP aliases.
					var state map[string]json.RawMessage
					if err := decodeCheckpointJSON(raw, &state); err != nil {
						return fmt.Errorf("invalid legacy pacer: %w", err)
					}
					graph.Nodes = append(graph.Nodes, checkpointNode{Kind: "rc.Pacer", Data: raw})
					ref, err := json.Marshal(len(graph.Nodes))
					if err != nil {
						return err
					}
					fields["pacer"] = ref
				}
			}
		}
		for name, value := range defaults {
			if _, exists := fields[name]; !exists {
				fields[name] = value
			}
		}
		data, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		graph.Nodes[i].Data = data
	}
	return nil
}
