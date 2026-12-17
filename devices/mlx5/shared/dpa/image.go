// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
)

const maxImageFile = 16 << 20

type imageSegment struct {
	base       uint64
	data       []byte
	permission Permission
}
type imageModule struct {
	file     *elf.File
	symbols  []elf.Symbol
	segments []imageSegment
}

// Image is a private loaded program. Entry is an ELF address, not a claim that
// startup has run. Only process creation consumes its memory; no pointers into
// caller-owned image bytes survive loading.
type Image struct {
	codeBase uint64
	memory   *Space
	entry    uint64
}

// LoadImage loads fixed-address RV64 little-endian ELF code/data and resolves
// supported dynamic relocations from explicitly supplied device libraries.
// It never reads host files, executes code, or substitutes unresolved imports.
// Current supported relocations are R_RISCV_64 and R_RISCV_CALL/CALL_PLT.
// Relative relocation/ASLR and TLS relocations require further implementation.
func LoadImage(program []byte, libraries map[string][]byte, maxBytes uint64, maxRegions int) (*Image, error) {
	if len(libraries) > 8 {
		return nil, ErrLimit
	}
	modules := make(map[string]*imageModule)
	total := uint64(0)
	count := 0
	parse := func(raw []byte) (*imageModule, error) {
		if err := validateELFTables(raw); err != nil {
			return nil, err
		}
		f, err := elf.NewFile(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		if f.Machine != elf.EM_RISCV || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB || (f.Type != elf.ET_EXEC && f.Type != elf.ET_DYN) {
			return nil, fmt.Errorf("unsupported DPA ELF identity")
		}
		m := &imageModule{file: f}
		for _, p := range f.Progs {
			if p.Type == elf.PT_INTERP || p.Type == elf.PT_TLS {
				return nil, fmt.Errorf("unsupported DPA program segment")
			}
			if p.Type != elf.PT_LOAD {
				continue
			}
			if p.Memsz == 0 || p.Filesz > p.Memsz || p.Off > uint64(len(raw)) || p.Filesz > uint64(len(raw))-p.Off || p.Memsz > ^uint64(0)-p.Vaddr {
				return nil, ErrRange
			}
			if p.Align > 1 && (p.Align&(p.Align-1) != 0 || p.Vaddr%p.Align != p.Off%p.Align) {
				return nil, fmt.Errorf("invalid DPA ELF alignment")
			}
			if p.Flags & ^(elf.PF_R|elf.PF_W|elf.PF_X) != 0 || p.Flags == 0 {
				return nil, ErrPermission
			}
			if total > maxBytes || p.Memsz > maxBytes-total || p.Memsz > uint64(^uint(0)>>1) || count >= maxRegions {
				return nil, ErrLimit
			}
			total += p.Memsz
			count++
			perm := Permission(0)
			if p.Flags&elf.PF_R != 0 {
				perm |= Readable
			}
			if p.Flags&elf.PF_W != 0 {
				perm |= Writable
			}
			if p.Flags&elf.PF_X != 0 {
				perm |= Executable
			}
			data := make([]byte, int(p.Memsz))
			copy(data, raw[p.Off:p.Off+p.Filesz])
			m.segments = append(m.segments, imageSegment{p.Vaddr, data, perm})
		}
		if len(m.segments) == 0 {
			return nil, ErrRange
		}
		m.symbols, err = f.DynamicSymbols()
		if err != nil && err != elf.ErrNoSymbols {
			return nil, err
		}
		return m, nil
	}
	root, err := parse(program)
	if err != nil {
		return nil, err
	}
	modules[""] = root
	// Load only the explicit transitive dependency set, with cycles bounded by map.
	pending := []*imageModule{root}
	order := []*imageModule{root}
	for len(pending) > 0 {
		m := pending[0]
		pending = pending[1:]
		names, err := m.file.ImportedLibraries()
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if name == "" {
				return nil, fmt.Errorf("empty DPA library name")
			}
			if modules[name] != nil {
				continue
			}
			raw, ok := libraries[name]
			if !ok {
				return nil, fmt.Errorf("missing DPA library %q", name)
			}
			dep, err := parse(raw)
			if err != nil {
				return nil, fmt.Errorf("DPA library %q: %w", name, err)
			}
			modules[name] = dep
			pending = append(pending, dep)
			order = append(order, dep)
		}
	}
	// Check global overlaps before relocations or publication.
	var segments []imageSegment
	for _, m := range order {
		for _, s := range m.segments {
			for _, old := range segments {
				if s.base < old.base+uint64(len(old.data)) && old.base < s.base+uint64(len(s.data)) {
					return nil, fmt.Errorf("overlapping DPA image segments")
				}
			}
			segments = append(segments, s)
		}
	}
	resolve := func(symbol elf.Symbol) (uint64, error) {
		if symbol.Section != elf.SHN_UNDEF {
			return symbol.Value, nil
		}
		var value uint64
		found := false
		for _, m := range order {
			for _, candidate := range m.symbols {
				bind := elf.ST_BIND(candidate.Info)
				if candidate.Name != symbol.Name || candidate.Section == elf.SHN_UNDEF || (bind != elf.STB_GLOBAL && bind != elf.STB_WEAK) || candidate.Other&3 == byte(elf.STV_HIDDEN) {
					continue
				}
				if symbol.Version != "" && candidate.Version != symbol.Version {
					continue
				}
				if found && value != candidate.Value {
					return 0, fmt.Errorf("ambiguous DPA symbol %q", symbol.Name)
				}
				found = true
				value = candidate.Value
			}
		}
		if !found {
			return 0, fmt.Errorf("unresolved DPA symbol %q", symbol.Name)
		}
		return value, nil
	}
	for _, m := range order {
		for _, section := range m.file.Sections {
			if section.Type == elf.SHT_REL && section.Size != 0 {
				return nil, fmt.Errorf("unsupported DPA REL relocation")
			}
			if section.Type != elf.SHT_RELA || section.Size == 0 {
				continue
			}
			if int(section.Link) >= len(m.file.Sections) || m.file.Sections[section.Link].Type != elf.SHT_DYNSYM {
				return nil, fmt.Errorf("DPA relocation does not reference dynamic symbols")
			}
			if section.Entsize != 24 || section.Size%24 != 0 {
				return nil, fmt.Errorf("invalid DPA relocation table")
			}
			raw, err := section.Data()
			if err != nil {
				return nil, err
			}
			for offset := 0; offset < len(raw); offset += 24 {
				address := binary.LittleEndian.Uint64(raw[offset:])
				info := binary.LittleEndian.Uint64(raw[offset+8:])
				addend := int64(binary.LittleEndian.Uint64(raw[offset+16:]))
				typ, index := uint32(info), info>>32
				if (typ != 2 && typ != 18 && typ != 19) || index == 0 || index > uint64(len(m.symbols)) {
					return nil, fmt.Errorf("unsupported DPA relocation type %d/symbol %d", typ, index)
				}
				value, err := resolve(m.symbols[index-1])
				if err != nil {
					return nil, err
				}
				if addend >= 0 {
					if uint64(addend) > ^uint64(0)-value {
						return nil, ErrRange
					}
					value += uint64(addend)
				} else {
					magnitude := uint64(-(addend + 1)) + 1
					if magnitude > value {
						return nil, ErrRange
					}
					value -= magnitude
				}
				var target []byte
				for _, s := range m.segments {
					if address >= s.base && address-s.base <= uint64(len(s.data)) && 8 <= uint64(len(s.data))-(address-s.base) {
						target = s.data[address-s.base : address-s.base+8]
						break
					}
				}
				if target == nil {
					return nil, ErrRange
				}
				if typ == 2 {
					binary.LittleEndian.PutUint64(target, value)
					continue
				}
				if err := relocateCall(target, address, value); err != nil {
					return nil, err
				}
			}
		}
	}
	executable := false
	for _, s := range root.segments {
		if root.file.Entry >= s.base && root.file.Entry-s.base < uint64(len(s.data)) && s.permission&Executable != 0 {
			executable = true
		}
	}
	if !executable || root.file.Entry&1 != 0 {
		return nil, fmt.Errorf("DPA entry is not executable")
	}
	space, err := NewSpace(maxBytes, maxRegions)
	if err != nil {
		return nil, err
	}
	for _, s := range segments {
		if err := space.Map(s.base, uint64(len(s.data)), s.permission, s.data); err != nil {
			space.Close()
			return nil, err
		}
	}
	codeBase := uint64(^uint64(0))
	for _, segment := range root.segments {
		if segment.permission&Executable != 0 && segment.base < codeBase {
			codeBase = segment.base
		}
	}
	return &Image{memory: space, entry: root.file.Entry, codeBase: codeBase}, nil
}

// validateELFTables bounds debug/elf's allocations before it parses section names.
func validateELFTables(raw []byte) error {
	if len(raw) < 64 || len(raw) > maxImageFile || !bytes.Equal(raw[:7], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1}) {
		return fmt.Errorf("invalid bounded DPA ELF header")
	}
	u16 := func(n int) uint16 { return binary.LittleEndian.Uint16(raw[n:]) }
	u64 := func(n int) uint64 { return binary.LittleEndian.Uint64(raw[n:]) }
	if u16(52) != 64 || u16(54) != 56 || u16(56) == 0 || u16(56) > 64 || u16(58) != 64 || u16(60) == 0 || u16(60) > 256 || u16(62) >= u16(60) {
		return fmt.Errorf("unsupported DPA ELF tables")
	}
	fits := func(off, size uint64) bool { return off <= uint64(len(raw)) && size <= uint64(len(raw))-off }
	if !fits(u64(32), uint64(u16(56))*56) || !fits(u64(40), uint64(u16(60))*64) {
		return ErrRange
	}
	for i := uint64(0); i < uint64(u16(60)); i++ {
		sh := raw[u64(40)+i*64:]
		typ := binary.LittleEndian.Uint32(sh[4:])
		flags := binary.LittleEndian.Uint64(sh[8:])
		off := binary.LittleEndian.Uint64(sh[24:])
		size := binary.LittleEndian.Uint64(sh[32:])
		if flags&uint64(elf.SHF_COMPRESSED) != 0 || (typ != uint32(elf.SHT_NOBITS) && !fits(off, size)) {
			return ErrRange
		}
	}
	return nil
}

func relocateCall(target []byte, address, value uint64) error {
	if address > 0x7fffffffffffffff || value > 0x7fffffffffffffff {
		return ErrRange
	}
	delta := int64(value) - int64(address)
	hi := (delta + 0x800) >> 12
	lo := delta - (hi << 12)
	if hi < -(1<<19) || hi >= (1<<19) || value&1 != 0 {
		return fmt.Errorf("DPA CALL relocation out of range")
	}
	a := binary.LittleEndian.Uint32(target)
	b := binary.LittleEndian.Uint32(target[4:])
	if a&0x7f != 0x17 || b&0x707f != 0x67 || (a>>7)&31 == 0 || (a>>7)&31 != (b>>15)&31 {
		return fmt.Errorf("DPA CALL relocation is not AUIPC/JALR")
	}
	binary.LittleEndian.PutUint32(target, (a&0xfff)|(uint32(hi)<<12))
	binary.LittleEndian.PutUint32(target[4:], (b&0xfffff)|((uint32(lo)&0xfff)<<20))
	return nil
}
