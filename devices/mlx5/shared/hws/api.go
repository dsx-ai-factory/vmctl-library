// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package hws implements mlx5 hardware-steering descriptor, selector, hash and
// packet-action mechanisms. It owns no firmware resources, capability policy,
// topology, DMA mappings or device SDK objects. Callers validate ownership and
// bind live resource bytes before invoking the interpreter on their event thread.
package hws

import "fmt"

// Packet is a caller-owned execution view. Parsed/EtherTypeAt preserve the
// parser's field location until an explicit reparse. A borrowed Frame is never
// edited in place. MaxFrame is the device's validated structural-edit bound
// (1..65535). AcquirePacket optionally supplies a packet allocator that returns
// the requested length; nil uses make. The caller retains/recycles owned frames.
type Packet struct {
	Frame         []byte
	Owned, Parsed bool
	EtherTypeAt   int
	MaxFrame      int
	AcquirePacket func(int) []byte
}

type EtherTypeEdit struct {
	Value   uint16
	Reparse bool
}

// PatternEdit references immutable, validated operations and the caller's
// currently bound ARG bytes. Operations are validated once at programming time
// with ValidPatternOp and ValidPatternSequence; operands are snapshotted before
// execution. Offset is a byte offset, already resolved from the ARG allocation.
type PatternEdit struct {
	Operations [][8]byte
	Arguments  []byte
	Offset     uint32
}
type HeaderInsert struct {
	Arguments []byte
	Offset    uint32
	Size      uint32 // Zero infers the bounded Ethernet or VLAN/Ethernet template.
}

const GREHeaderInsertSize = 42
const GRETaggedHeaderInsertSize = GREHeaderInsertSize + 4
const HeaderInsertSize = 50
const headerInsertSize = HeaderInsertSize
const TaggedHeaderInsertSize = HeaderInsertSize + 4
const GeneveTLVHeaderInsertSize = HeaderInsertSize + 8
const IPv6VXLANHeaderInsertSize = HeaderInsertSize + 20
const IPv6GeneveHeaderInsertSize = IPv6VXLANHeaderInsertSize
const MaxHeaderInsertSize = IPv6VXLANHeaderInsertSize

func ValidHeaderInsertSize(size uint32) bool {
	return size == GREHeaderInsertSize || size == GRETaggedHeaderInsertSize || size == HeaderInsertSize || size == TaggedHeaderInsertSize || size == GeneveTLVHeaderInsertSize || size == IPv6VXLANHeaderInsertSize
}

func (p *Packet) acquire(n int) []byte {
	if p.AcquirePacket != nil {
		return p.AcquirePacket(n)
	}
	return make([]byte, n)
}

func ValidPatternOp(op [8]byte) bool          { return validPatternOp(op) }
func ValidPatternSequence(ops [][8]byte) bool { return validPatternSequence(ops) }
func PatternFieldWidth(field uint16) uint32   { return patternFieldWidth(field) }
func PatternRegister(field uint16) int        { return patternRegister(field) }
func ChecksumDelta(checksum uint16, old, next uint32) uint16 {
	return checksumDelta(checksum, old, next)
}
func EncapEntropy(frame []byte) (uint16, bool)       { return encapEntropy(frame) }
func SelectorMask(offset int) byte                   { return selectorMask(offset) }
func HeaderTypes(header []byte) (byte, byte, byte)   { return selectHeaderTypes(header) }
func TagHash(tag [44]byte, format byte) uint32       { return hwsTagHashFormat(tag, format) }
func TagHashBytes(tag *[44]byte, format byte) uint32 { return hwsTagHashBytes(tag, format) }

// SourceGVMI resolves a source vport in the caller's authenticated topology.
// No identity mapping is guessed when the caller cannot resolve a port.
type SourceGVMI func(uint16) (uint16, bool)
type TagCache [2]*TagPlan

// CompileTagPlan compiles a validated regular (4) or jumbo (5) definer. The
// immutable plan may be retained by that resource; SelectTag checks its context
// snapshot before reuse. Cache ownership and serialization belong to the caller.
func CompileTagPlan(context [128]byte, format byte) *TagPlan { return compileTagPlan(context, format) }

// SelectTag constructs a regular/jumbo key without retaining packet bytes or
// the source resolver. A nil context produces a typed missing-definer error.
func SelectTag(context *[128]byte, match [512]byte, format byte, source SourceGVMI, cache *TagCache) ([44]byte, error) {
	if source == nil {
		source = func(uint16) (uint16, bool) { return 0, false }
	}
	var local TagCache
	if cache == nil {
		cache = &local
	}
	return selectTagFormat(context, match, format, source, cache)
}

// SelectorError carries protocol diagnostics without coupling the shared
// mechanism to any frontend's error classifier or rendering policy.
type Field struct{ Label, Value string }
type SelectorError struct {
	Condition string
	Fields    []Field
}

func (e *SelectorError) Error() string {
	return fmt.Sprintf("mlx5 selector validation failed: %s", e.Condition)
}
func selectorError(_ *[128]byte, condition string, fields ...Field) error {
	return &SelectorError{condition, fields}
}
