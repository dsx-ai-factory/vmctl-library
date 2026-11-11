// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package virsh

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"
)

func TestRequireHostPrivilegeCommand(t *testing.T) {
	for _, args := range [][]string{{"require-host-privilege", PowerTargetDomain, "Privileged"}, {"require-host-privilege", "other", "Restricted"}, {"require-host-privilege", PowerTargetDomain}} {
		if _, err := parseCommand(args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	for _, denial := range []string{"", "policy is not restricted"} {
		t.Run(denial, func(t *testing.T) {
			clientConn, serverConn := net.Pipe()
			completed := make(chan error, 1)
			go func() {
				var result error
				defer func() { completed <- errors.Join(result, serverConn.Close()) }()
				var request mediaRequest
				if result = json.NewDecoder(serverConn).Decode(&request); result != nil {
					return
				}
				if request.Operation != "require-host-privilege" || request.Version != 1 || request.MediaID != "" || request.Manifest != nil {
					result = fmt.Errorf("unexpected policy request: %+v", request)
					return
				}
				result = json.NewEncoder(serverConn).Encode(mediaResponse{Version: 1, Error: denial})
			}()
			output, err := (Client{Dialer: pipeDialer{connection: clientConn}, Deadline: time.Second}).Run(t.Context(), []string{"require-host-privilege", PowerTargetDomain, "Restricted"})
			want := "Restricted\n"
			if denial != "" {
				want = ""
			}
			if (err != nil) != (denial != "") || output != want {
				t.Fatalf("output=%q error=%v", output, err)
			}
			if err := <-completed; err != nil {
				t.Fatal(err)
			}
		})
	}
}
