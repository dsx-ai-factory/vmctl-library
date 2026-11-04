// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package transport models bounded RC and UD operations on a virtual IB cable.
// All methods, including Memory callbacks, run on the caller's frontend thread.
// The peer adapter owns authentication and connection-generation validation;
// callers must Disconnect before delivering packets from a new peer generation.
package transport

import (
	"errors"
	"fmt"
	"time"

	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

const PSNMask uint32 = 0xffffff

var (
	ErrLocalLength = errors.New("InfiniBand local buffer length is insufficient")
	// ErrLocalProtection classifies rejected local keys/ranges and local DMA
	// failures while preserving the memory provider's diagnostic as a cause.
	ErrLocalProtection = errors.New("InfiniBand local memory protection failure")
	// ErrCapacity means the caller can retry after draining work. No work
	// request is accepted when PostSend/PostReceive return this sentinel.
	ErrCapacity = errors.New("InfiniBand transport capacity is exhausted")
)

type Access uint8

const (
	LocalRead Access = iota
	LocalWrite
	RemoteRead
	RemoteWrite
	RemoteAtomic
)

// Memory validates an entire range before accessing it. Implementations must
// enforce key generation, QP protection-domain ownership, access flags and DMA
// bounds. A failed Write may have written a prefix; it must never report success.
type Memory interface {
	Validate(pd, key uint32, address uint64, length uint32, access Access) error
	Read(pd, key uint32, address uint64, dst []byte, remote bool) error
	Write(pd, key uint32, address uint64, src []byte, remote bool) error
}

type QPType uint8

const (
	RC QPType = iota
	UD
	UC
)

type State uint8

const (
	Reset State = iota
	Init
	RTR
	RTS
	Error
)

type Operation uint8

const (
	Send Operation = iota
	Write
	Read
	CompareSwap
	FetchAdd
)

// Status values follow ib_wc_status for the implemented completion subset.
type Status uint8

const (
	Success              Status = 0
	LocalLengthError     Status = 1
	LocalQPError         Status = 2
	LocalProtectionError Status = 4
	Flushed              Status = 5
	RemoteInvalidRequest Status = 9
	RemoteAccessError    Status = 10
	RemoteOperationError Status = 11
	RetryExceeded        Status = 12
	RNRRetryExceeded     Status = 13
)

type SGE struct {
	Address uint64
	Length  uint32
	Key     uint32
}

type SendRequest struct {
	WorkID           uint64
	Operation        Operation
	SGEs             []SGE
	Inline           []byte // Non-nil selects inline SEND/WRITE data, including an empty payload.
	RemoteAddress    uint64
	RemoteKey        uint32
	Compare, SwapAdd uint64      // Standard eight-byte atomic operands.
	DestinationQPN   uint32      // UD only; RC uses QPConfig.
	DestinationLID   uint16      // UD only.
	SourceGIDIndex   uint16      // UD address-vector SGID table selector.
	Route            GlobalRoute // UD only; connected QPs use QPConfig.
	QKey             uint32      // UD only; high bit selects the local QP Q_Key.
	Signaled         bool
	Solicited        bool
	// Opaque adapter-owned lifecycle tokens. They are never rewritten on retry.
	SourceGeneration      uint64
	DestinationGeneration uint64
	Local                 bool // Adapter-selected local-port loopback, never encoded on the IB wire.
}

type ReceiveRequest struct {
	WorkID uint64
	SGEs   []SGE
	// ReserveGRH selects the verbs UD receive layout: a 40-byte GRH area
	// precedes the payload, even when the received packet has no GRH.
	ReserveGRH bool
}

type Completion struct {
	QPN          uint32
	WorkID       uint64
	Operation    Operation
	Receive      bool
	Length       uint32
	SourceQPN    uint32
	SourceLID    uint16
	Solicited    bool
	GRH          bool
	ServiceLevel uint8
	Status       Status
	Err          error // Preserved cause; caller owns rendering at the completion boundary.
}

type QPConfig struct {
	QPN            uint32
	Type           QPType
	State          State
	PD             uint32
	PKey           uint16
	QKey           uint32
	DestinationQPN uint32
	DestinationLID uint16
	Route          GlobalRoute
	SendPSN        uint32
	ReceivePSN     uint32
	MTU            int           // 256, 512, 1024, 2048 or 4096.
	Retry          uint8         // 0..7 retransmissions; finite in this functional profile.
	RNRRetry       uint8         // 0..6 retransmissions; 7 retries until cancellation/reset.
	Timeout        time.Duration // Zero disables the ACK timer; RNR/sequence NAKs still retry.
	RemoteRead     bool
	RemoteWrite    bool
	RemoteAtomic   bool
	RNRTimeout     uint8 // AETH timer encoding, 0..31.
}

type Config struct {
	LID             uint16
	GIDs            [][16]byte
	MaxQPs          int
	QueueDepth      int
	MaxSGEs         int
	MaxMessage      int
	PacketQueue     int
	CompletionQueue int
	MaxQueuedBytes  int
}

func failure(qpn uint32, summary string, cause error) error {
	return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: summary,
		Fields: []diagnostic.Field{{Label: "queue pair", Value: fmt.Sprintf("%#x", qpn)}}, Cause: cause}
}

func partitionMatches(a, b uint16) bool {
	return a&0x7fff != 0 && a&0x7fff == b&0x7fff && (a|b)&0x8000 != 0
}

func nextPSN(psn uint32) uint32 { return (psn + 1) & PSNMask }

func beforePSN(a, b uint32) bool { return int32((a-b)<<8) < 0 }

func validMTU(mtu int) bool {
	return mtu >= 256 && mtu <= 4096 && mtu&(mtu-1) == 0
}
