// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package tmfifo

import "encoding/json"

// DecoderState owns partial-frame data, without a live decoder or error object.
type DecoderState struct {
	Frame *Frame
	Used  int
}

func (d Decoder) MarshalJSON() ([]byte, error) {
	state, err := d.Capture()
	if err != nil {
		return nil, err
	}
	return json.Marshal(state)
}

func (d Decoder) Capture() (DecoderState, error) {
	if d.failed != nil {
		return DecoderState{}, d.failed
	}
	state := DecoderState{Used: d.used}
	if d.frame != nil {
		frame := *d.frame
		frame.Payload = append([]byte(nil), d.frame.Payload...)
		state.Frame = &frame
	}
	return state, nil
}
func (d *Decoder) UnmarshalJSON(data []byte) error {
	var s DecoderState
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	return d.Restore(s)
}

func (d *Decoder) Restore(s DecoderState) error {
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
	var frame *Frame
	if s.Frame != nil {
		copy := *s.Frame
		copy.Payload = append([]byte(nil), s.Frame.Payload...)
		frame = &copy
	}
	d.frame, d.used, d.failed = frame, s.Used, nil
	return nil
}
