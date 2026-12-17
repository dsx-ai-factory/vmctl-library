// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package tmfifo

import "encoding/json"

type decoderCheckpoint struct {
	Frame *Frame
	Used  int
}

func (d Decoder) MarshalJSON() ([]byte, error) {
	if d.failed != nil {
		return nil, d.failed
	}
	return json.Marshal(decoderCheckpoint{d.frame, d.used})
}
func (d *Decoder) UnmarshalJSON(data []byte) error {
	var s decoderCheckpoint
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s.Frame == nil {
		if s.Used != 0 {
			return invalid(0, s.Used, "decoder has an offset without a frame")
		}
	} else {
		if err := valid(s.Frame.Type, len(s.Frame.Payload)); err != nil {
			return err
		}
		if len(s.Frame.Payload) == 0 || s.Used < 0 || s.Used >= len(s.Frame.Payload) || s.Used%8 != 0 {
			return invalid(s.Frame.Type, s.Used, "invalid partial-frame offset")
		}
	}
	d.frame, d.used, d.failed = s.Frame, s.Used, nil
	return nil
}
