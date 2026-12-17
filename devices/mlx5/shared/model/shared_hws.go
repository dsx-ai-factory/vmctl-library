// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"errors"
	"math/rand/v2"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/hws"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/limits"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
)

var compileTagPlan = hws.CompileTagPlan
var validHWSLeaf = hws.ValidLeaf
var hwsLeafType = hws.IsObjectType
var validPatternOp = hws.ValidPatternOp
var validPatternSequence = hws.ValidPatternSequence
var hwsTagHashBytes = hws.TagHashBytes

type vxlanDecapEdit struct{ reparse bool }

func (p *flowPacket) decapVXLAN(edit vxlanDecapEdit, match *[512]byte) bool {
	view := p.sharedPacket()
	ok := view.DecapVXLAN(edit.reparse, match)
	p.updateSharedPacket(view)
	return ok
}

type vlanPushEdit struct {
	header  uint32
	reparse bool
}

func (p *flowPacket) pushVLAN(edit vlanPushEdit, match *[512]byte) bool {
	view := p.sharedPacket()
	ok := view.PushVLAN(edit.header, edit.reparse, match)
	p.updateSharedPacket(view)
	return ok
}

type vlanPopEdit struct {
	tags    byte
	reparse bool
}

func (p *flowPacket) popVLAN(edit vlanPopEdit, match *[512]byte) bool {
	view := p.sharedPacket()
	ok := view.PopVLAN(edit.tags, edit.reparse, match)
	p.updateSharedPacket(view)
	return ok
}

func (p *flowPacket) sharedPacket() hws.Packet {
	return hws.Packet{Frame: p.frame, Owned: p.owned, Parsed: p.parsed, EtherTypeAt: p.etherTypeAt, MaxFrame: limits.MaxFrame}
}
func (p *flowPacket) updateSharedPacket(view hws.Packet) {
	p.frame, p.owned, p.parsed, p.etherTypeAt = view.Frame, view.Owned, view.Parsed, view.EtherTypeAt
}
func (p *flowPacket) setEtherType(edit etherTypeEdit, match *[512]byte) bool {
	view := p.sharedPacket()
	ok := view.SetEtherType(hws.EtherTypeEdit{Value: edit.value, Reparse: edit.reparse}, match)
	p.updateSharedPacket(view)
	return ok
}
func (p *flowPacket) refresh(match *[512]byte) bool {
	view := p.sharedPacket()
	ok := view.Refresh(match)
	p.updateSharedPacket(view)
	return ok
}
func (p *flowPacket) applyPattern(edit *patternEdit, match *[512]byte) bool {
	view := p.sharedPacket()
	ok := view.ApplyPattern(&hws.PatternEdit{Operations: edit.pattern.pattern, Arguments: edit.argument.argData, Offset: edit.offset}, match)
	p.updateSharedPacket(view)
	return ok
}
func (p *flowPacket) insertHeader(edit *headerInsertEdit) bool {
	view := p.sharedPacket()
	ok := view.InsertHeader(&hws.HeaderInsert{Arguments: edit.argument.argData, Offset: edit.offset, Size: edit.size})
	p.updateSharedPacket(view)
	return ok
}

func (m *Model) selectTagFormat(def *hwsLeaf, match [512]byte, format byte) ([44]byte, error) {
	var context *[128]byte
	var cache *hws.TagCache
	if def != nil {
		context = &def.context
		cache = &def.tagPlans
	}
	tag, err := hws.SelectTag(context, match, format, m.sourceGVMI, cache)
	if err == nil {
		return tag, nil
	}
	var fault *hws.SelectorError
	if !errors.As(err, &fault) {
		return tag, &diagnostic.Error{Code: diagnostic.CodeInternal, Summary: "mlx5 selector failed", Cause: err}
	}
	fields := make([]diagnostic.Field, len(fault.Fields))
	for i, f := range fault.Fields {
		fields[i] = diagnostic.Field{Label: f.Label, Value: f.Value}
	}
	converted := selectorError(def, fault.Condition, fields...)
	// Preserve the established device diagnostic and the typed mechanism error.
	var classified *diagnostic.Error
	if errors.As(converted, &classified) {
		classified.Related = append(classified.Related, err)
	}
	return tag, converted
}

// Parser random metadata is independent of packet bytes. Initialize once per
// packet context so chained lookups and replicated paths see the same value.
func (p *flowPacket) prepareRandomNumber(match *[512]byte) {
	if p == nil {
		return
	}
	if !p.randomReady {
		p.randomNumber = uint16(rand.Uint32())
		p.randomReady = true
	}
	hws.SetRandomNumber(match, p.randomNumber)
}
