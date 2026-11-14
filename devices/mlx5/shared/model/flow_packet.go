// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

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
	randomReady   bool
	randomNumber  uint16
	trace         *PacketSteeringTrace
	egressHandled bool // Manager ACL has already run for this terminal delivery.
	tagSet        bool
	fdbRX         bool // Explicit RX continuation, including nonfinal firmware replicas.
	fdbTX         bool // Explicit TX continuation for the final firmware replica.
	budget        *int // Remaining hops on this path, including its common prefix.
	flowTag       uint32
	registerB     uint32
	registerA     uint32
	frame         []byte
	owned         bool
	parsed        bool
	etherTypeAt   int
	replication   *replicationBudget
}

// A flat hardware destination list has at most16 paths. Nested lists also
// share these work/branch bounds; they never reset the packet's path limit.
type replicationBudget struct {
	visitsLeft   int
	branchesLeft int
}
