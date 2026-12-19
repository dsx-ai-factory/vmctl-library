// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

// Plans are owned by the model event thread, like the definer itself. The
// context snapshot also handles synthetic/test definers edited in place.
type TagPlan struct {
	context                 [128]byte
	ops                     []tagExtract
	hashBucket, outerHeader bool
}
type tagExtract struct {
	src, dst, size int
	kind           byte
	mask           byte
}

const (
	tagCopy byte = iota
	tagIPv4
	tagIPv6
	tagPorts
	tagDerived
	tagLegacy
	tagInnerIPv4
	tagInnerIPv6
	tagInnerPorts
)

// Translate the definer's virtual header offsets into match-buffer offsets.
// Unsupported selections retain the legacy diagnostic path; creation does not
// reject opaque selectors any earlier than it did before.
func compileTagPlan(ctx [128]byte, format byte) *TagPlan {
	p := &TagPlan{context: ctx}
	var selectors [44]int
	for i, at := range []int{35, 34, 33, 32, 39, 38} {
		for j := 0; j < 4; j++ {
			selectors[(5-i)*4+j] = int(ctx[at])*4 + j
		}
	}
	for i, at := range []int{51, 50, 49, 48, 55, 54, 53, 52} {
		selectors[31-i] = int(ctx[at])
	}
	for i, at := range []int{43, 36, 37} {
		for j := 0; j < 4; j++ {
			selectors[32+i*4+j] = int(ctx[at])*4 + j
		}
	}
	for dst, src := range selectors {
		at := 96 + dst
		if dst >= 32 {
			if format == 4 {
				break
			}
			at = 84 + dst - 32
		}
		mask := ctx[at]
		if mask == 0 {
			continue
		}
		// Use original selector offsets before translating them into match
		// buffer offsets. C1 bits 4..11 hold the copied hash bucket.
		if src == 598 && mask&0x0f != 0 || src == 599 && mask&0xf0 != 0 {
			p.hashBucket = true
		}
		if src < 16 || src >= 32 && src < 40 {
			p.outerHeader = true
		}
		op := tagExtract{src: src, dst: dst, size: 1, kind: tagDerived, mask: mask}
		switch {
		case mask & ^selectorMask(src) != 0:
			op.kind = tagLegacy
		case src < 6:
			op.kind = tagCopy
			op.src = 8 + src
		case src < 8:
			op.kind = tagCopy // EtherType is at byte 6 in both layouts.
		case src >= 32 && src < 38:
			op.kind = tagCopy
			op.src = src - 32
		case src >= 16 && src < 22:
			op.kind, op.src = tagCopy, 136+src-16
		case src >= 22 && src < 24:
			op.kind, op.src = tagCopy, 134+src-22
		case src >= 40 && src < 46:
			op.kind, op.src = tagCopy, 128+src-40
		case src >= 264 && src < 268:
			op.kind, op.src = tagInnerIPv4, 172+src-264
		case src >= 268 && src < 272:
			op.kind, op.src = tagInnerIPv4, 188+src-268
		case src >= 288 && src < 304:
			op.kind, op.src = tagInnerIPv6, 176+src-288
		case src >= 320 && src < 336:
			op.kind, op.src = tagInnerIPv6, 160+src-320
		case src >= 256 && src < 260:
			op.kind = tagIPv4
			op.src = 44 + src - 256
		case src >= 260 && src < 264:
			op.kind = tagIPv4
			op.src = 60 + src - 260
		case src >= 272 && src < 288:
			op.kind = tagIPv6
			op.src = 48 + src - 272
		case src >= 304 && src < 320:
			op.kind = tagIPv6
			op.src = 32 + src - 304
		case src >= 96 && src < 100:
			op.kind = tagPorts
			op.src = 20 + src - 96
		case src >= 104 && src < 108:
			op.kind, op.src = tagInnerPorts, 148+src-104
		case src >= 117 && src < 120:
			op.kind = tagCopy
			op.src = 65 + src - 117
		case src >= 388 && src < 400:
			op.kind, op.src = tagCopy, 400+src-388
		case src >= 476 && src < 478:
			op.kind, op.src = tagCopy, randomNumberOffset+src-476
		case src >= 624 && src < 627:
			op.kind = tagCopy
			op.src = 504 + src - 624
		case src >= 568 && src < 600:
			offsets := [8]int{212, 208, 220, 216, 228, 224, 236, 232}
			op.kind = tagCopy
			op.src = offsets[(src-568)/4] + (src-568)%4
		}
		if n := len(p.ops); n > 0 && op.kind <= tagPorts && mask == 0xff {
			last := &p.ops[n-1]
			if last.kind == op.kind && last.mask == 0xff && last.src+last.size == op.src && last.dst+last.size == dst {
				last.size++
				continue
			}
		}
		p.ops = append(p.ops, op)
	}
	return p
}

var tagFields = struct{ family, proto, frag, dscp, ecn, ttl, svlan, cvlan, source, icmpType, icmpCode, icmp6Type, icmp6Code wireField }{
	field("fte_match_set_lyr_2_4", "ip_version"), field("fte_match_set_lyr_2_4", "ip_protocol"),
	field("fte_match_set_lyr_2_4", "frag"), field("fte_match_set_lyr_2_4", "ip_dscp"),
	field("fte_match_set_lyr_2_4", "ip_ecn"), field("fte_match_set_lyr_2_4", "ttl_hoplimit"),
	field("fte_match_set_lyr_2_4", "svlan_tag"), field("fte_match_set_lyr_2_4", "cvlan_tag"),
	field("fte_match_set_misc", "source_port"), field("fte_match_set_misc3", "icmp_type"),
	field("fte_match_set_misc3", "icmp_code"), field("fte_match_set_misc3", "icmpv6_type"), field("fte_match_set_misc3", "icmpv6_code"),
}

func selectTagFormat(context *[128]byte, match [512]byte, format byte, sourceGVMI SourceGVMI, cache *TagCache) ([44]byte, error) {
	if context == nil || (format != 4 && format != 5) || format == 4 && !allZero(context[84:96]) {
		return selectTagFormatLegacy(context, match, format, sourceGVMI)
	}
	// Firmware ID0 uses a fresh trivial definer on each lookup. An empty
	// mask needs no extraction plan (or packet fields), even for opaque selectors.
	if allZero(context[96:128]) && (format == 4 || allZero(context[84:96])) {
		return [44]byte{}, nil
	}
	p := cache[format-4]
	if p == nil || p.context != *context {
		p = compileTagPlan(*context, format)
		cache[format-4] = p
	}
	var tag [44]byte
	family := getField(match[:], tagFields.family)
	proto := getField(match[:], tagFields.proto)
	var gvmi uint16
	var gvmiReady bool
	for _, op := range p.ops {
		src := op.src
		switch op.kind {
		case tagLegacy:
			return selectTagFormatLegacy(context, match, format, sourceGVMI)
		case tagInnerIPv4:
			if getField(match[128:], tagFields.family) != 4 {
				continue
			}
		case tagInnerIPv6:
			if getField(match[128:], tagFields.family) != 6 {
				continue
			}
		case tagInnerPorts:
			inner := match[128:192]
			if f := getField(inner, tagFields.family); f != 4 && f != 6 {
				continue
			}
			switch getField(inner, tagFields.proto) {
			case 17:
				src += 8
			case 6:
			default:
				continue
			}
		case tagIPv4:
			if family != 4 {
				continue
			}
		case tagIPv6:
			if family != 6 {
				continue
			}
		case tagPorts:
			if proto == 17 {
				src += 8
			} else if proto != 6 {
				continue
			}
		case tagDerived:
			var v byte
			switch src {
			case 10, 11, 26, 27:
				at := 0
				if src >= 16 {
					at = 128
				}
				tci := vlanTCI(match[at:])
				if src%2 == 0 {
					v = byte(tci >> 8)
				} else {
					v = byte(tci)
				}
			case 77:
				inner := match[128:192]
				if f := getField(inner, tagFields.family); f == 4 || f == 6 {
					v = byte(getField(inner, tagFields.dscp)<<2 | getField(inner, tagFields.ecn))
				}
			case 78:
				inner := match[128:192]
				if f := getField(inner, tagFields.family); f == 4 || f == 6 {
					v = byte(getField(inner, parserL2TtlHoplimit))
				}
			case 79:
				inner := match[128:192]
				if f := getField(inner, tagFields.family); f == 4 || f == 6 {
					v = byte(getField(inner, tagFields.proto))
				}
			case 8, 24:
				at := 0
				if src == 24 {
					at = 128
				}
				v = byte(getField(match[at:], tagFields.frag)&1) << 4
			case 100:
				v = byte(getField(match[:], tagFields.frag)&1) << 1
			case 101:
				if (family == 4 || family == 6) && proto == 6 {
					v = byte(getField(match[:], parserL2TcpFlags))
				}
			case 9, 12, 25, 28:
				at := 0
				if src >= 16 {
					at = 128
				}
				header := match[at : at+64]
				l3, bwc, ext := tagHeaderTypes(header)
				if src == 12 || src == 28 {
					v = ext << 4
				} else {
					v = l3<<4 | bwc<<2
				}
				if src == 9 || src == 25 {
					if getField(header, tagFields.svlan) != 0 {
						v |= 1
					} else if getField(header, tagFields.cvlan) != 0 {
						v |= 2
					}
				}
			case 56:
				if family == 4 || family == 6 {
					v = byte(family) << 4
				}
			case 57:
				if family == 4 || family == 6 {
					v = byte((getField(match[:], tagFields.dscp)<<2 | getField(match[:], tagFields.ecn)) & 0xff)
				}
			case 58:
				if family == 4 || family == 6 {
					v = byte(getField(match[:], tagFields.ttl) & 0xff)
				}
			case 59:
				if family == 4 || family == 6 {
					v = byte(proto & 0xff)
				}
			case 114, 115:
				if !gvmiReady {
					var known bool
					gvmi, known = sourceGVMI(uint16(getField(match[64:], tagFields.source) & 0xffff))
					if !known {
						return selectTagFormatLegacy(context, match, format, sourceGVMI)
					}
					gvmiReady = true
				}
				if src == 114 {
					v = byte(gvmi >> 8)
				} else {
					v = byte(gvmi)
				}
			case 376, 377:
				switch {
				case (family == 4 || family == 6) && proto == 6:
					v = match[260+src-376] // #nosec G602 -- this case restricts src to 376 or 377, indexing bytes 260 or 261 of the 512-byte match.
				case family == 4 && proto == 1:
					f := tagFields.icmpType
					if src == 377 {
						f = tagFields.icmpCode
					}
					v = byte(getField(match[256:], f) & 0xff)
				case family == 6 && proto == 58:
					f := tagFields.icmp6Type
					if src == 377 {
						f = tagFields.icmp6Code
					}
					v = byte(getField(match[256:], f) & 0xff)
				}
			}
			tag[op.dst] = v & op.mask
			continue
		}
		if op.mask == 0xff {
			copy(tag[op.dst:op.dst+op.size], match[src:src+op.size])
		} else {
			tag[op.dst] = match[src] & op.mask
		}
	}
	return tag, nil
}

func tagHeaderTypes(header []byte) (l3, bwc, extended byte) {
	family := getField(header, tagFields.family)
	switch family {
	case 4:
		l3 = 1
	case 6:
		l3 = 2
	default:
		return
	}
	if getField(header, tagFields.frag) != 0 {
		return
	}
	switch getField(header, tagFields.proto) {
	case 6:
		bwc, extended = 1, 1
	case 17:
		bwc, extended = 2, 2
	case 50:
		bwc = 3
	case 1:
		if family == 4 {
			extended = 3
		}
	case 58:
		if family == 6 {
			extended = 3
		}
	}
	return
}

// MatchesOuterBucket reports a combined outer-header and C1 bucket match.
func (p *TagPlan) MatchesOuterBucket() bool { return p.hashBucket && p.outerHeader }
