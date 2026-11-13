// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

// EtherType edits do not change IP or transport bytes/checksums. OFED
// pat_arg.c marks this structural field as requiring reparse; action.c puts
// its SET argument in WQE DW7 and requests STC_REPARSE_ALWAYS when needed.
type etherTypeEdit struct {
	value   uint16
	reparse bool
}

// Each packet evaluation owns its first edited copy. Caller buffers and
// other packets sharing a programmed rule are never changed in place.
type flowPacket struct {
	trace         *PacketSteeringTrace
	egressHandled bool // Manager ACL has already run for this terminal delivery.
	tagSet        bool
	fdbRX         bool // Current FDB lookup direction after explicit RX jump; copied by fanout.
	budget        *int // Shared table-visit bound for FDB replication.
	flowTag       uint32
	registerB     uint32
	registerA     uint32
	frame         []byte
	owned         bool
	parsed        bool
	etherTypeAt   int
}
