// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

// RegisteredRead validates a live MR's owner, key, PD, local-read permission and
// full range before copying. The adapter serializes it with MR invalidation.
// UID in a wire request is not sufficient authorization for this callback.
type RegisteredRead func(owner uint16, key uint32, address uint64, dst []byte) error

// ReadProcessImage snapshots the registered image referenced by a structurally
// decoded public FlexIO process-create request. All other process attributes
// still require adapter validation; this function does not create a wire object
// or report an ACTIVE state. The returned bytes never alias guest memory.
func ReadProcessImage(owner uint16, r Request, read RegisteredRead) ([]byte, error) {
	if r.UID != owner {
		return nil, ErrPermission
	}
	if r.Kind != ProcessObject || r.Opcode != CreateObject || r.ContextSize != 256 || r.ID != 0 || read == nil {
		return nil, ErrRange
	}
	// Public builder fields at absolute request bytes32,36,40; Context starts16.
	key := binary.BigEndian.Uint32(r.Context[16:])
	size := uint64(binary.BigEndian.Uint32(r.Context[20:]))
	address := binary.BigEndian.Uint64(r.Context[24:])
	if size < 64 || size > maxImageFile || address > ^uint64(0)-size {
		return nil, ErrRange
	}
	raw := make([]byte, size)
	if err := read(owner, key, address, raw); err != nil {
		clear(raw)
		return nil, err
	}
	return raw, nil
}

// BaselineProcessContext accepts an image and optional detached signature source.
// Signature bytes are opaque metadata for this non-secure user-code emulator.
// Thread, recovery, debug,
// and other resource attributes require their own implementations before use.
func BaselineProcessContext(r Request) bool {
	if r.Kind != ProcessObject || r.Opcode != CreateObject || r.ContextSize != 256 || r.ID != 0 {
		return false
	}
	context := r.Context
	clear(context[16:32])
	clear(context[72:88]) // Public signature address/size/key (wire88..103).
	if _, _, _, err := processSignatureSource(r); err != nil {
		return false
	}
	for _, value := range context {
		if value != 0 {
			return false
		}
	}
	return true
}

// The public flexio_app_attr sig_ptr/sig_bsize region is registered separately
// by process_create and encoded at wire88/96/100 by flexio_prm_create_process.
// This software user-code loader does not implement secure boot or authenticate
// vendor signatures. It validates the entire optional registered source, but
// never treats those bytes as executable, a trust decision, or a DMA authority.
func ValidateProcessSignatureReference(owner uint16, r Request, read RegisteredRead) error {
	if r.UID != owner {
		return ErrPermission
	}
	if !BaselineProcessContext(r) || read == nil {
		return ErrRange
	}
	key, address, size, err := processSignatureSource(r)
	if err != nil || size == 0 {
		return err
	}
	data := make([]byte, size)
	defer clear(data)
	return read(owner, key, address, data)
}
func processSignatureSource(r Request) (key uint32, address uint64, size uint32, err error) {
	address = binary.BigEndian.Uint64(r.Context[72:80])
	size = binary.BigEndian.Uint32(r.Context[80:84])
	key = binary.BigEndian.Uint32(r.Context[84:88])
	if address == 0 && size == 0 && key == 0 {
		return
	}
	if address == 0 || key == 0 || size == 0 || size > 1<<20 || address > ^uint64(0)-uint64(size) {
		err = ErrRange
	}
	return
}
