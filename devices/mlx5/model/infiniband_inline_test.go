// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestInfiniBandInlineSendAcrossSQWrap(t *testing.T) {
	// The pinned mlx5 provider's legacy RC QP sizing includes 192 bytes of
	// operation overhead, so Google's initial 64-byte probe needs >256-byte
	// descriptors. The larger advertised cap must also accept real inline
	// SEND descriptors, including the largest one and a cyclic SQ boundary.
	for _, size := range []int{64, 128, 256, 492} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a, am, b, bm, aq, _ := ibPair(t, 0)
			if get(a.caps[:], "cmd_hca_cap", "max_wqe_sz_sq") != 512 {
				t.Fatal("inline descriptor capability does not match the decoder")
			}
			payload := bytes.Repeat([]byte{0x5b}, size)
			ds := (16 + 4 + size + 15) / 16
			blocks := (ds + 3) / 4
			w := make([]byte, ds*16)
			w[3], w[11] = 0x0a, 8
			binary.BigEndian.PutUint16(w[1:], 7)
			binary.BigEndian.PutUint32(w[4:], aq<<8|uint32(ds))
			binary.BigEndian.PutUint32(w[16:], 0x80000000|uint32(size))
			copy(w[20:], payload)
			q := a.ib.qps[aq]
			q.sendConsumer = 7
			if err := a.ringTransfer(q.sq, 7*64, w, true); err != nil {
				t.Fatal(err)
			}
			ibSGE(bm.data[0x50000:], 0x70000, uint32(size))
			binary.BigEndian.PutUint32(bm.data[0x30010:], 1)
			binary.BigEndian.PutUint32(am.data[0x30014:], uint32(7+blocks))
			a.ringSQ(2, aq)
			ibPump(t, a, b)
			if !bytes.Equal(bm.data[0x70000:0x70000+size], payload) || q.sendConsumer != uint32(7+blocks) {
				t.Fatal("inline payload or SQ consumption changed across wrap")
			}
			if a.cqs[1].producer != 1 || b.cqs[2].producer != 1 || am.data[0x4003f] != 0 || bm.data[0x4103f] != 0x20 || binary.BigEndian.Uint16(am.data[0x4003c:]) != 7 {
				t.Fatal("inline SEND did not produce both successful completions")
			}
		})
	}
}
