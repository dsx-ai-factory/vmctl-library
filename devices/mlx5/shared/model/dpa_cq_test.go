// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func TestDPACQMailboxAndPublication(t *testing.T) {
	for _, transport := range []byte{0, 1} {
		t.Run(string(rune('0'+transport)), func(t *testing.T) { testDPACQMailboxAndPublication(t, transport) })
	}
}

func testDPACQMailboxAndPublication(t *testing.T, transport byte) {
	m, mem, uid, hostUAR, hostSQ, key, _, hostMID := counterASOFixture(t)
	raw := mailboxDPAImage()
	// Preserve the argument, select local device extension zero, ring the
	// descriptor-provided SEND doorbell, then reschedule.
	code := []uint32{0x00050613, 0x00500893, 0x00000513, 0x00000073, 0x00063583, 0x00863603, 0x00b63023, 0x00000513, 0x00000893, 0x00000073}
	binary.LittleEndian.PutUint64(raw[96:], uint64(len(code)*4))
	binary.LittleEndian.PutUint64(raw[104:], uint64(len(code)*4))
	for i, ins := range code {
		binary.LittleEndian.PutUint32(raw[128+i*4:], ins)
	}
	if err := mem.Write(0x60000, raw); err != nil {
		t.Fatal(err)
	}
	process := hwsRequest(uid, dpa.ProcessObject, 0, 272)
	binary.BigEndian.PutUint32(process[32:], key)
	binary.BigEndian.PutUint32(process[36:], uint32(len(raw)))
	binary.BigEndian.PutUint64(process[40:], 0x100000000)
	pid := mustCommand(t, m, dpa.CreateObject, process)
	allocation := hwsRequest(uid, dpa.MemoryObject, 0, 80)
	binary.BigEndian.PutUint32(allocation[32:], pid)
	allocation[39] = 2 // four real heap pages
	mustCommand(t, m, dpa.CreateObject, allocation)
	dumem, base, _, err := m.dpaProcesses.DUMEM(uid, m.dpaProcessIDs[pid])
	if err != nil {
		t.Fatal(err)
	}
	thread := hwsRequest(uid, dpa.ThreadObject, 0, 144)
	binary.BigEndian.PutUint32(thread[32:], pid)
	binary.BigEndian.PutUint64(thread[40:], 0x40000000)
	binary.BigEndian.PutUint64(thread[72:], base)
	tid := mustCommand(t, m, dpa.CreateObject, thread)
	uar := hwsRequest(uid, dpa.UARObject, 0, 80)
	binary.BigEndian.PutUint32(uar[36:], pid)
	// A low allocator cursor must not alias an existing or future host UAR.
	m.nextDPAUARID = hostUAR - 1
	uarID := mustCommand(t, m, dpa.CreateObject, uar)
	if uarID < BARSize>>12 || uarID == hostUAR {
		t.Fatal("DPA UAR overlaps host BAR pages")
	}
	hostCreateCQ := steeringRequest(uid, 272)
	hostContext := hostCreateCQ[16:80]
	set(hostContext, "cqc", "uar_page", uint64(hostUAR))
	set(hostContext, "cqc", "dbr_umem_valid", 1)
	set(hostContext, "cqc", "dbr_umem_id", uint64(hostMID))
	set(hostContext, "cqc", "dbr_addr", 4096)
	set(hostContext, "cqc", "log_cq_size", 2)
	existingCQ := m.cqs[get32(m.objects[resourceKey{0x904, hostSQ}].context, "sqc", "cqn")]
	set(hostContext, "cqc", "c_eqn_or_apu_element", get(existingCQ.context[:], "cqc", "c_eqn_or_apu_element"))
	set(hostCreateCQ, "create_cq_in", "cq_umem_valid", 1)
	set(hostCreateCQ, "create_cq_in", "cq_umem_id", uint64(hostMID))
	hostCQID := mustCommand(t, m, 0x400, hostCreateCQ)
	if cq := m.cqs[hostCQID]; cq.dumem != 0 || cq.umem != hostMID || cq.owner != uid {
		t.Fatal("host CQ misclassified by colliding DPA UAR")
	}
	foreignCQ := bytes.Clone(hostCreateCQ)
	binary.BigEndian.PutUint16(foreignCQ[2:], steeringUID(t, m))
	ownerStatus(t, m, 0x400, foreignCQ, 16, 3)
	// Public flexio_prm_create_cq: apu=1, no_arm=1, DPA ring ID zero,
	// DUMEM in DBR ID, ring and DBR expressed as offsets from the process heap.
	create := steeringRequest(uid, 272)
	create[16] = 3
	binary.BigEndian.PutUint32(create[20:], dumem)
	create[28] = 2
	binary.BigEndian.PutUint32(create[36:], tid)
	set(create[16:80], "cqc", "uar_page", uint64(uarID))
	binary.BigEndian.PutUint64(create[72:], 0x2000)
	binary.BigEndian.PutUint64(create[80:], 0x1000)
	create[92] = 0x80
	cqn := mustCommand(t, m, 0x400, create)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.UARObject, uarID, 16), 16, 6)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ThreadObject, tid, 16), 16, 6)
	if ok, err := m.cqAvailable(cqn); err != nil || !ok {
		t.Fatal(ok, err)
	}
	event := [64]byte{}
	event[0] = 0x51
	event[63] = 0x20
	for i := 0; i < 4; i++ {
		if err := m.completePacket(cqn, event); err != nil {
			t.Fatal(err)
		}
	}
	if ok, err := m.cqAvailable(cqn); err != nil || ok {
		t.Fatal("CQ full", ok, err)
	}
	got := make([]byte, 64)
	if err := m.dpaProcesses.Read(uid, m.dpaProcessIDs[pid], base+0x1000, got); err != nil || !bytes.Equal(got, event[:]) {
		t.Fatal(got, err)
	}
	db := []byte{0, 0, 0, 4}
	if err := m.dpaProcesses.Write(uid, m.dpaProcessIDs[pid], base+0x2000, db); err != nil {
		t.Fatal(err)
	}
	if ok, err := m.cqAvailable(cqn); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err := m.completePacket(cqn, event); err != nil {
		t.Fatal(err)
	}
	if err := m.dpaProcesses.Read(uid, m.dpaProcessIDs[pid], base+0x1000, got); err != nil || got[63] != 0x21 {
		t.Fatal(got, err)
	}
	// PCC queues request OI: producer may overwrite unread slots while
	// ownership still toggles at each wrap. Ordinary CQs above remain bounded.
	overrun := append([]byte(nil), create...)
	overrun[17] |= 2
	binary.BigEndian.PutUint64(overrun[72:], 0x2300)
	binary.BigEndian.PutUint64(overrun[80:], 0x2100)
	oiCQ := mustCommand(t, m, 0x400, overrun)
	for i := 0; i < 9; i++ {
		if available, err := m.cqAvailable(oiCQ); err != nil || !available {
			t.Fatal("overrun queue blocked", i, err)
		}
		event[0] = byte(i)
		if err := m.completePacket(oiCQ, event); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.dpaProcesses.Read(uid, m.dpaProcessIDs[pid], base+0x2100, got); err != nil || got[0] != 8 || got[63] != 0x20 {
		t.Fatal("overrun wrap", got, err)
	}
	if m.cqs[oiCQ].producer != 9 {
		t.Fatal("overrun producer")
	}
	deleteOI := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(deleteOI[8:], oiCQ)
	ownerStatus(t, m, 0x401, deleteOI, 16, 0)
	// Public logger RC QP: zero RQ, DUMEM SQ and DBR, same owned CQ.
	qpCreate := steeringRequest(uid, 272)
	qpCreate[25] = transport
	pd := get32(m.mkeys[key>>8], "mkc", "pd")
	binary.BigEndian.PutUint32(qpCreate[28:], pd)
	binary.BigEndian.PutUint32(qpCreate[36:], uarID)
	qpCreate[34] = 2 << 3
	qpCreate[40] = 2 << 6 // Internal SEND producer comes from the DPA outbox.
	binary.BigEndian.PutUint32(qpCreate[148:], cqn)
	// A zero-RQ logger does not need a receive CQ.
	// Internal zero-RQ SEND has no DBR allocation.
	qpCreate[196] = 3
	qpCreate[232] = 0x10
	qpCreate[268] = 0x80
	// No doorbell memory ID in the public internal-DBR form.
	binary.BigEndian.PutUint64(qpCreate[256:], 0x2400)
	binary.BigEndian.PutUint32(qpCreate[264:], dumem)
	qpn := mustCommand(t, m, 0x500, qpCreate)
	qp := m.rdmaQPs[qpn]
	if qp.state != 0 || qp.dpaOwner != uid || qp.dpaDUMEM != dumem {
		t.Fatal("QP not owned/reset")
	}
	marker := []byte{1, 3, 5, 7}
	if err := m.dpaProcesses.Write(uid, m.dpaProcessIDs[pid], base+0x2400, marker); err != nil {
		t.Fatal(err)
	}
	fetched := make([]byte, 4)
	if err := qp.ring.Transfer(dpaQueueMemory{m.dpaProcesses, uid, dumem}, 0, fetched, false); err != nil || !bytes.Equal(fetched, marker) {
		t.Fatal(fetched, err)
	}
	cqDelete := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(cqDelete[8:], cqn)
	ownerStatus(t, m, 0x401, cqDelete, 16, 6)
	qpOp := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(qpOp[8:], qpn)
	query := ownerStatus(t, m, 0x50d, qpOp, 272, 0)
	if qpGet(query[16:], 0, 4) != 0 {
		t.Fatal("QP fabricated running state")
	}
	foreign := bytes.Clone(qpOp)
	binary.BigEndian.PutUint16(foreign[2:], steeringUID(t, m))
	ownerStatus(t, m, 0x501, foreign, 16, 5)
	ownerStatus(t, m, 0x502, qpOp, 16, 0x50)
	invalidQP := bytes.Clone(qpCreate)
	binary.BigEndian.PutUint32(invalidQP[264:], dumem+1)
	ownerStatus(t, m, 0x500, invalidQP, 16, 5)
	// Connect the real DPA SQ to a host UMEM RQ and transfer a SEND payload.
	hostCQ := get32(m.objects[resourceKey{0x904, hostSQ}].context, "sqc", "cqn")
	hostCreate := steeringRequest(uid, 272)
	hostCreate[25] = transport
	binary.BigEndian.PutUint32(hostCreate[28:], pd)
	binary.BigEndian.PutUint32(hostCreate[36:], hostUAR)
	hostCreate[33] = 2 << 3
	hostCreate[34] = 0x80
	hostCreate[232] = 0x10
	hostCreate[268] = 0x80
	binary.BigEndian.PutUint32(hostCreate[148:], hostCQ)
	binary.BigEndian.PutUint32(hostCreate[180:], hostCQ)
	binary.BigEndian.PutUint32(hostCreate[252:], hostMID)
	binary.BigEndian.PutUint32(hostCreate[264:], hostMID)
	binary.BigEndian.PutUint64(hostCreate[184:], 4096)
	hostQP := mustCommand(t, m, 0x500, hostCreate)
	for _, pair := range [][2]uint32{{hostQP, qpn}, {qpn, hostQP}} {
		for op := uint16(0x502); op <= 0x504; op++ {
			in := steeringRequest(uid, 464)
			binary.BigEndian.PutUint32(in[8:], pair[0])
			switch op {
			case 0x502:
				in[26] = 0x18
				in[85] = 1
			case 0x503:
				in[32] = 0x7e
				in[48] = 0x80
				binary.BigEndian.PutUint32(in[44:], pair[1])
			case 0x504:
				in[56] = 0xa0
				in[138] = 0xe0
			}
			if op == 0x503 {
				peer := m.rdmaQPs[pair[1]]
				peer.context[1] ^= 1
				ownerStatus(t, m, op, in, 16, 5)
				peer.context[1] ^= 1
			}
			ownerStatus(t, m, op, in, 16, 0)
		}
	}
	keyCreate := steeringRequest(uid, 272)
	keyCreate[12] = 0x40
	ctx := keyCreate[16:80]
	set(ctx, "mkc", "access_mode_4_2", 2)
	set(ctx, "mkc", "lr", 1)
	set(ctx, "mkc", "lw", 1)
	set(ctx, "mkc", "qpn", 0xffffff)
	set(ctx, "mkc", "pd", uint64(pd))
	set(ctx, "mkc", "mkey_7_0", 0x5a)
	set(ctx, "mkc", "start_addr", base)
	set(ctx, "mkc", "len", 16384)
	binary.BigEndian.PutUint32(keyCreate[100:], dumem)
	deviceKey := mustCommand(t, m, 0x200, keyCreate)<<8 | 0x5a
	if work, err := m.prepareRDMA(qpn, qp); err != nil || work != nil {
		t.Fatal("local QP entered network DMA", work, err)
	}
	payload := []byte("real local DPA SEND\n")
	if err := m.dpaProcesses.Write(uid, m.dpaProcessIDs[pid], base+0x2900, payload); err != nil {
		t.Fatal(err)
	}
	wqe := make([]byte, 64)
	wqe[3] = 0xa
	binary.BigEndian.PutUint32(wqe[4:], qpn<<8|2)
	wqe[11] = 8
	binary.BigEndian.PutUint32(wqe[16:], uint32(len(payload)))
	binary.BigEndian.PutUint32(wqe[20:], deviceKey)
	binary.BigEndian.PutUint64(wqe[24:], base+0x2900)
	if err := m.dpaProcesses.Write(uid, m.dpaProcessIDs[pid], base+0x2400, wqe); err != nil {
		t.Fatal(err)
	}
	rq := make([]byte, 16)
	binary.BigEndian.PutUint32(rq, 512)
	binary.BigEndian.PutUint32(rq[4:], key)
	binary.BigEndian.PutUint64(rq[8:], 0x100000100)
	if err := mem.Write(0x60000, rq); err != nil {
		t.Fatal(err)
	}
	if err := mem.Write(0x64000, []byte{0, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	sendBefore, receiveBefore := m.cqs[cqn].producer, m.cqs[hostCQ].producer
	outboxCreate := hwsRequest(uid, dpa.OutboxObject, 0, 80)
	binary.BigEndian.PutUint32(outboxCreate[32:], pid)
	binary.BigEndian.PutUint32(outboxCreate[36:], uarID)
	binary.BigEndian.PutUint32(outboxCreate[40:], 3)
	outbox := mustCommand(t, m, dpa.CreateObject, outboxCreate)
	defaultOutbox := hwsRequest(uid, dpa.ProcessObject, pid, 272)
	binary.BigEndian.PutUint64(defaultOutbox[16:], 8)
	binary.BigEndian.PutUint32(defaultOutbox[104:], outbox)
	ownerStatus(t, m, 0xa01, defaultOutbox, 16, 0)
	descriptor := make([]byte, 16)
	binary.LittleEndian.PutUint64(descriptor, uint64(qpn)<<32|1)
	binary.LittleEndian.PutUint64(descriptor[8:], 0x2000001c0)
	if err := m.dpaProcesses.Write(uid, m.dpaProcessIDs[pid], base+0x2a00, descriptor); err != nil {
		t.Fatal(err)
	}
	start := hwsRequest(uid, dpa.ThreadObject, tid, 144)
	binary.BigEndian.PutUint64(start[16:], 3)
	binary.BigEndian.PutUint64(start[48:], base+0x2a00)
	binary.BigEndian.PutUint32(start[56:], 0x100)
	ownerStatus(t, m, 0xa01, start, 16, 0)
	if err := m.notifyDPAThread(uid, tid); err != nil {
		t.Fatal(err)
	}
	if m.cqs[hostCQ].producer != receiveBefore {
		t.Fatal("mailbox ran SEND inline")
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if qp.localOutbox == nil || m.cqs[hostCQ].producer != receiveBefore {
		t.Fatal("SEND did not wait for posted receive")
	}
	busy, err := qp.localOutbox.Busy()
	if err != nil || !busy {
		t.Fatal(busy, err)
	}
	if err := qp.localOutbox.SubmitSend(nil, hostQP, 1); err == nil {
		t.Fatal("outbox accepted host QP")
	}
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.OutboxObject, outbox, 16), 16, 6)
	if err := mem.Write(0x64000, []byte{0, 0, 0, 1}); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if qp.localOutbox != nil {
		t.Fatal("SEND left outbox busy")
	}
	if m.dpaThreads[tid].state.Retired != 10 {
		t.Fatal("SEND doorbell code did not execute")
	}
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.OutboxObject, outbox, 16), 16, 0)
	received := make([]byte, len(payload))
	if err := mem.Read(0x60100, received); err != nil || !bytes.Equal(received, payload) {
		t.Fatal(received, err)
	}
	if m.cqs[cqn].producer != sendBefore+1 || m.cqs[hostCQ].producer != receiveBefore+1 || qp.localSend.Consumer() != 1 || m.rdmaQPs[hostQP].localReceive.Consumer() != 1 {
		t.Fatal("missing queue progress or completions")
	}
	if err := m.submitLocalSend(uid, qpn, 1); err != nil || m.cqs[hostCQ].producer != receiveBefore+1 {
		t.Fatal("duplicate SEND delivery", err)
	}
	hostDestroy := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(hostDestroy[8:], hostQP)
	ownerStatus(t, m, 0x501, hostDestroy, 16, 0)
	if err := m.submitLocalSend(uid, qpn, 2); err == nil {
		t.Fatal("destroyed peer accepted SEND")
	}
	keyDestroy := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(keyDestroy[8:], deviceKey>>8)
	ownerStatus(t, m, 0x202, keyDestroy, 16, 0)
	ownerStatus(t, m, 0x501, qpOp, 16, 0)
	ownerStatus(t, m, 0x50d, qpOp, 272, 5)
	// Unsupported CQ state values must not silently lose notifications.
	invalid := bytes.Clone(create)
	invalid[18] = 8
	ownerStatus(t, m, 0x400, invalid, 16, 2)
	invalid = bytes.Clone(create)
	binary.BigEndian.PutUint32(invalid[20:], dumem+1)
	ownerStatus(t, m, 0x400, invalid, 16, 5)
	// The public PCC logger uses element_type EQ (8), default initial arm.
	eqCreate := bytes.Clone(create)
	eqCreate[16] = 2
	eqCreate[18] = 9
	var eqID byte
	for id := range m.eqs {
		eqID = id
		break
	}
	if eqID == 0 {
		t.Fatal("fixture lacks EQ")
	}
	binary.BigEndian.PutUint32(eqCreate[36:], uint32(eqID))
	// Use another DPA ring to keep the existing polled CQ intact.
	binary.BigEndian.PutUint64(eqCreate[80:], 0x3000)
	// Actual public logger supplies the explicit DUMEM ring ID, unlike
	// the implicit-zero thread CQ capture above.
	binary.BigEndian.PutUint32(eqCreate[88:], dumem+1)
	ownerStatus(t, m, 0x400, eqCreate, 16, 5)
	binary.BigEndian.PutUint32(eqCreate[88:], dumem)
	eqCQ := mustCommand(t, m, 0x400, eqCreate)
	eq := m.eqs[eqID]
	before := eq.producer
	if err := m.completePacket(eqCQ, event); err != nil {
		t.Fatal(err)
	}
	if eq.producer != before+1 || m.cqs[eqCQ].armed {
		t.Fatal("initial completion did not emit EQ event")
	}
	eqe := make([]byte, 64)
	eqRing := dmaRing{Pages: eq.Pages, PageShift: eq.PageShift, LogSize: eq.LogSize, LogStride: 6}
	if err := eqRing.Transfer(mem, uint64(before)*64, eqe, false); err != nil || binary.BigEndian.Uint32(eqe[56:60]) != eqCQ {
		t.Fatal(eqe, err)
	}
	if err := m.completePacket(eqCQ, event); err != nil || eq.producer != before+1 {
		t.Fatal("one-shot EQ notification", err)
	}
	// Rearm the host-EQ DPA CQ through actual interpreted outbox MMIO.
	outbox = mustCommand(t, m, dpa.CreateObject, outboxCreate)
	binary.BigEndian.PutUint32(defaultOutbox[104:], outbox)
	ownerStatus(t, m, 0xa01, defaultOutbox, 16, 0)
	binary.LittleEndian.PutUint64(descriptor, uint64(2)<<32|uint64(eqCQ))
	binary.LittleEndian.PutUint64(descriptor[8:], 0x200000100)
	if err := m.dpaProcesses.Write(uid, m.dpaProcessIDs[pid], base+0x2a00, descriptor); err != nil {
		t.Fatal(err)
	}
	ownerStatus(t, m, 0xa01, start, 16, 0)
	if err := m.notifyDPAThread(uid, tid); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if !m.cqs[eqCQ].armed || m.cqs[eqCQ].armConsumer != 2 || eq.producer != before+1 {
		t.Fatal("CQ rearm did not preserve pending count")
	}
	if err := m.completePacket(eqCQ, event); err != nil {
		t.Fatal(err)
	}
	if m.cqs[eqCQ].armed || eq.producer != before+2 {
		t.Fatal("rearmed CQ failed to notify")
	}
	// Arming with a completed but unconsumed CQE emits the event immediately.
	ownerStatus(t, m, 0xa01, start, 16, 0)
	if err := m.notifyDPAThread(uid, tid); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleEvents(); err != nil || eq.producer != before+3 {
		t.Fatal("missed pending completion while arming", err)
	}
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.OutboxObject, outbox, 16), 16, 0)
	// Exhaust real EQ credit before another initially armed DPA CQ completes.
	blockedCQ := mustCommand(t, m, 0x400, eqCreate)
	for eq.producer-eq.consumer < uint32(1)<<eq.LogSize {
		if err := m.emitEvent(eq, 0, 0, [32]byte{}); err != nil {
			t.Fatal(err)
		}
	}
	fullProducer := eq.producer
	if err := m.completePacket(blockedCQ, event); err != nil {
		t.Fatal(err)
	}
	if m.cqs[blockedCQ].producer != 1 || !m.cqs[blockedCQ].armed || eq.producer != fullProducer {
		t.Fatal("completion must commit while EQ waits")
	}
	m.armEQ(eq.uar, uint32(eqID)<<24|((eq.consumer+1)&0xffffff), false)
	if m.cqs[blockedCQ].producer != 1 || m.cqs[blockedCQ].armed || eq.producer != fullProducer+1 {
		t.Fatal("EQ retry duplicated CQ or lost event")
	}
	blockedDestroy := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(blockedDestroy[8:], blockedCQ)
	ownerStatus(t, m, 0x401, blockedDestroy, 16, 0)
	outbox = mustCommand(t, m, dpa.CreateObject, outboxCreate)
	backend := &dpaSendOutbox{model: m, owner: uid, process: m.dpaProcessIDs[pid], configuration: outbox, uar: uarID}
	if err := backend.ArmCQ(eqCQ, 3); err != nil {
		t.Fatal(err)
	}
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.OutboxObject, outbox, 16), 16, 6)
	eqDestroy := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(eqDestroy[8:], eqCQ)
	ownerStatus(t, m, 0x401, eqDestroy, 16, 0)
	if busy, err := backend.Busy(); err != nil || busy {
		t.Fatal("destroy left arm busy", busy, err)
	}
	replacement := bytes.Clone(eqCreate)
	replacement[18] = 0
	replacementID := mustCommand(t, m, 0x400, replacement)
	if replacementID != eqCQ {
		t.Fatal("fixture did not reuse CQ number")
	}
	if err := m.HandleEvents(); err != nil || m.cqs[replacementID].armed {
		t.Fatal("stale arm reached replacement CQ", err)
	}
	ownerStatus(t, m, 0x401, eqDestroy, 16, 0)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.OutboxObject, outbox, 16), 16, 0)

	// Public RPC completion CQ: DUMEM/thread target with a host UAR for arming.
	rpcCreate := bytes.Clone(create)
	rpcCreate[17] |= 2
	set(rpcCreate[16:80], "cqc", "uar_page", uint64(hostUAR))
	binary.BigEndian.PutUint32(rpcCreate[88:], dumem)
	binary.BigEndian.PutUint64(rpcCreate[80:], 0x3800)
	rpcCQ := mustCommand(t, m, 0x400, rpcCreate)
	if m.cqs[rpcCQ].dpaUAR != 0 || m.cqs[rpcCQ].dpaThread != tid || m.cqs[rpcCQ].dumem != dumem {
		t.Fatal("RPC CQ domains")
	}
	var hostArm [8]byte
	binary.BigEndian.PutUint32(hostArm[4:], rpcCQ)
	if err := m.armCQ(hostUAR+100, hostArm); err != nil || m.cqs[rpcCQ].armed {
		t.Fatal("foreign RPC arm", err)
	}
	if err := m.armCQ(hostUAR, hostArm); err != nil || !m.cqs[rpcCQ].armed {
		t.Fatal("host RPC arm", err)
	}
	for i := 0; i < 9; i++ {
		if err := m.completePacket(rpcCQ, event); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.armCQ(hostUAR, hostArm); err != nil || m.cqs[rpcCQ].armed || m.cqs[rpcCQ].producer != 9 {
		t.Fatal("overrun rearm lost notification", err)
	}
	rpcDestroy := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(rpcDestroy[8:], rpcCQ)
	ownerStatus(t, m, 0x401, rpcDestroy, 16, 0)

	destroy := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(destroy[8:], cqn)
	ownerStatus(t, m, 0x401, destroy, 16, 0)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ThreadObject, tid, 16), 16, 0)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.UARObject, uarID, 16), 16, 0)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ProcessObject, pid, 16), 16, 0)
}
