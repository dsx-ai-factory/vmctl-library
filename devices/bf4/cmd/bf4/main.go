// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/bf4/model"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpoint"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	firmwareworker "github.com/NVIDIA/vmctl/devices/mlx5/shared/firmwareworker"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functionpeer"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/optionrom"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/profiling"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rdmafault"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/vsc"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
	"github.com/NVIDIA/vmctl/pkg/device/native"
	"log"
	"net"
	"os"
	"sync/atomic"
)

func init() {
	if err := native.RegisterSetup("bf4", []string{"host", "dpu", "host-b", "dpu-b"}, setup); err != nil {
		log.Fatal(err)
	}
}
func main() {
	if err := native.WriteDescriptor(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
func setup(s *native.Setup) error {
	if err := optionrom.Attach(s, model.PCIDeviceID); err != nil {
		return err
	}
	if err := s.UseFilesystem(); err != nil {
		return err
	}
	hostIntrospection, err := hostIntrospectionParameter(s)
	if err != nil {
		return err
	}
	psid, _ := s.Parameter("firmware_psid")
	var firmwareReady atomic.Bool
	firmwareReady.Store(psid == "")
	if err := s.OnReady(firmwareReady.Load); err != nil {
		return err
	}
	firmwareRefresh := make(chan struct{}, 1)
	var firmwareCancel context.CancelFunc
	var firmwareDone <-chan struct{}
	mode, present := s.Parameter("privilege_mode")
	if present && mode != "zero-trust" {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BlueField-4 currently requires privilege_mode=zero-trust"}
	}
	if err := s.EnableDMA(); err != nil {
		return err
	}
	planes, _ := s.Parameter("planes")
	if planes == "" {
		planes = "2"
	}
	// Metadata generation visits every declared port without parameters.
	// Validate whether a configured device enables this port at attach time.
	plane, manager, _ := functionPlane(s.Port(), "2")
	_, _, planeConfigErr := functionPlane(s.Port(), planes)
	management, _ := s.Parameter("management")
	if management == "" {
		management = "dpu"
	}
	if management != "" && management != "dpu" {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BlueField-4 management must be dpu or empty"}
	}
	eswitch, _ := s.Parameter("eswitch_manager")
	if eswitch == "" {
		eswitch = "true"
	}
	if eswitch != "" && eswitch != "true" && eswitch != "false" {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BlueField-4 eswitch_manager must be true, false or empty"}
	}
	if eswitch == "true" && !manager && management != "dpu" {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BlueField-4 eswitch_manager requires DPU management"}
	}
	managed := manager || management == "dpu"
	if planes == "2" && management != "dpu" {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "two planes require management=dpu"}
	}
	ownsUplink := manager || !managed
	// Descriptor capabilities cannot depend on runtime parameters. Both roles
	// declare an optional uplink; only the standalone host or ECPF opens it.
	if err := s.UseNetwork(); err != nil {
		return err
	}
	memory, err := s.Host().Memory()
	if err != nil {
		return err
	}
	m, err := model.New(memory)
	if err != nil {
		return err
	}
	if err := m.ConfigureResourceLimits(s.Parameter); err != nil {
		return err
	}
	counters, err := profiling.StatisticsFor(s)
	if err != nil {
		return err
	}
	m.SetStatistics(counters)
	m.CaptureAttachment = s.Port()
	var profileLease *profiling.Lease
	if value, present := s.Parameter("firmware_inventory"); present {
		if err := m.ConfigureFirmwareInventory(value); err != nil {
			return fmt.Errorf("firmware_inventory: %w", err)
		}
	}
	macText, _ := s.Parameter("mac")
	if macText == "" {
		macText = "02:00:00:04:00:01"
	}
	mac, err := net.ParseMAC(macText)
	if err != nil || len(mac) != 6 {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BlueField-4 requires a six-byte MAC address", Cause: err}
	}
	ecpfMAC, _ := s.Parameter("ecpf_mac")
	localMAC, err := functionMAC([6]byte(mac), ecpfMAC, manager)
	if err != nil {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid BlueField-4 function MAC", Cause: err}
	}
	if planes == "2" {
		managerMAC, _ := functionMAC([6]byte(mac), ecpfMAC, true)
		otherHost := [6]byte(mac)
		otherHost[5] ^= 0x40
		if managerMAC == otherHost {
			return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "ecpf_mac collides with the other plane host MAC"}
		}
	}
	// Disjoint per-plane addresses, with one common device GUID below.
	localMAC[5] ^= plane << 6
	m.SetMAC(localMAC)
	boardIdentity, err := softwareVPD([6]byte(mac))
	if err != nil {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid software PCI VPD identity", Cause: err}
	}
	if err := s.PCIVPD(uint32(len(boardIdentity)), func(offset uint32) uint32 { return binary.LittleEndian.Uint32(boardIdentity[offset : offset+4]) }); err != nil {
		return err
	}
	if err := m.ConfigurePlane(plane); err != nil {
		return err
	}
	vfCount, sriov, err := vfCountParameter(s)
	if err != nil {
		return err
	}
	if err := configureSFParameters(s, m); err != nil {
		return err
	}
	m.ConfigurePCIInventory(sriov)
	if err := m.ConfigureVFCapacity(vfCount); err != nil {
		return err
	}
	var control *functionpeer.Endpoint
	var wake device.Notifier
	if managed {
		control, err = functionpeer.NewPlane(s.Peers(), manager, plane)
		if err != nil {
			return err
		}
		if err := control.SetVFCapacity(vfCount); err != nil {
			return err
		}
		var guid [8]byte
		copy(guid[2:], mac)
		m.ConfigureFunction(manager, true, binary.BigEndian.Uint64(guid[:]), func(enabled bool) {
			control.SetEnabled(enabled)
			if wake != nil {
				wake.Notify()
			}
		})
		if manager {
			hostMAC := [6]byte(mac)
			hostMAC[5] ^= plane << 6
			if err := m.ConfigureHostMAC(hostMAC); err != nil {
				return err
			}
		}
		m.SetHostAdminPublisher(control.SetAdmin)
	}
	if manager && control != nil {
		m.SetVFGUIDPublisher(func(number uint16, p functioncontrol.VFGUIDPolicy) error {
			return control.Function(number).SetGUIDPolicy(p)
		})
		m.SetVFMACPublisher(func(number uint16, mac [6]byte) error {
			f := control.Function(number)
			if f == nil {
				return fmt.Errorf("BF4 VF MAC function %d unavailable", number)
			}
			return f.SetMAC(mac)
		})
		m.SetVFAdminPublisher(func(number uint16, admin byte) {
			if f := control.Function(number); f != nil {
				f.SetAdmin(admin)
			}
		})
	}
	m.ConfigureESwitchManager(eswitch == "true")
	if control != nil && hostIntrospection {
		control.EnableIntrospection(m.ReadIntrospectionMemory)
		if manager {
			m.ConfigureIntrospection(control)
		}
	}
	gateway := vsc.New(model.ChipID)
	if !manager {
		gateway.PrebootRead, gateway.PrebootWrite = m.ReadPreboot, m.WritePreboot
	}

	if control != nil && manager && planes == "2" {
		control.EnablePCC(m.AccessSiblingPCC)
	}
	multiport := control != nil && manager && planes == "2" && eswitch == "true"
	if multiport {
		if err := control.EnableMultiportChannel(m.ReceiveMultiport); err != nil {
			return err
		}
		if err := m.ConfigureMultiportForwarding(control); err != nil {
			return err
		}
		mode, err := control.ConfigureMultiportMode(func(native bool) byte {
			if !native {
				return 3
			}
			return m.SetMultiportForwarding(true)
		}, func() { m.SetMultiportForwarding(false) })
		if err != nil {
			return err
		}
		vportMode, err := control.ConfigureMultiportVportMode(func(token uint64) byte { return m.SetMultiportVportLAG(true, token) }, func() { m.SetMultiportVportLAG(false, 0) })
		if err != nil {
			return err
		}
		if plane == 0 {
			if err := m.ConfigureMultiportControl(mpesw.NewSharedBackend(mode, vportMode)); err != nil {
				return err
			}
		}
		if err := m.ConfigureMultiportDriver(); err != nil {
			return err
		}
	}

	gateway.AccessRegister = func(id uint16, write bool, payload []byte) byte {
		if id == dpa.PPCCRegister && plane == 1 && control != nil && m.CanForwardPCC() {
			return control.AccessPCC(write, payload)
		}
		return m.AccessManagementRegister(id, write, payload)
	}
	if err := s.PCIVendorCapability(24, gateway.Read, gateway.Write); err != nil {
		return err
	}
	m.ResourceTrace = func(format string, args ...any) {
		log.Printf("bf4 "+format, args...)
	}
	m.Trace = func(op, mod uint16, in []byte, outSize int, status byte) {
		if status != 0 || op >= 0x500 && op <= 0x50e || op == 0x200 || op == 0x761 {
			log.Printf("bf4 command op=%x mod=%x in=%d out=%d status=%x request=%x", op, mod, len(in), outSize, status, in[:min(len(in), 384)])
			if op == 0x936 && len(in) >= 840 && status != 0 {
				log.Printf("bf4 rejected FTE destinations=%x", in[832:min(len(in), 960)])
			}
			if op == 0x755 && len(in) >= 508 && status != 0 {
				log.Printf("bf4 rejected vport identity selector=%x permanent_mac=%x", in[12:16], in[502:508])
			}
		}
	}
	if err := s.PCI(device.PCIIdentity{VendorID: 0x15b3, DeviceID: model.PCIDeviceID, ClassID: 0x0200}); err != nil {
		return err
	}
	if err := s.BAR(model.BARSize, m.Read, func(o, v uint64, n uint32) {
		if err := m.Write(o, v, n); err != nil {
			log.Printf("warning: %v", err)
		}
	}); err != nil {
		return err
	}
	if manager {

		if err := m.DeclareSFs(); err != nil {
			return err
		}
		// The stock SF driver maps BAR2. BAR1 is reserved for board management.
		if err := s.BAR(4096, func(uint64, uint32) uint64 { return 0 }, nil); err != nil {
			return err
		}
		if err := s.BAR64(model.SFBARSize, m.ReadSF, func(o, v uint64, n uint32) {
			if err := m.WriteSF(o, v, n); err != nil {
				log.Printf("warning: %v", err)
			}
		}); err != nil {
			return err
		}
		if err := declareSFReadMemory(s, m); err != nil {
			return err
		}
	}
	faultMode, _ := s.Parameter("rdma-test-faults")
	if faultMode != "" && faultMode != "reorder-loss-duplicate" {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "unknown RDMA test fault mode"}
	}
	var faults *rdmafault.Injector
	var network device.PacketNetwork
	value, configured := s.Parameter("state_dump")
	stateEnabled, err := profiling.StateEnabled(value, configured, counters != nil)
	if err != nil {
		return err
	}
	traceFilter, _ := s.Parameter("steering_trace")
	if traceFilter != "" && !stateEnabled {
		return fmt.Errorf("steering_trace requires state_dump and profiling")
	}
	if err := m.ConfigureSteeringTrace(traceFilter); err != nil {
		return err
	}
	ruleTrace, _ := s.Parameter("rule_trace")
	if err := m.ConfigureRuleTrace(ruleTrace, stateEnabled); err != nil {
		return err
	}
	var stateReader *profiling.StateReader
	if stateEnabled {
		stateReader = profiling.NewStateReader(func(limit int) any { return m.SteeringSnapshot(limit) })
	}
	notifier, err := s.OnEvent(func() error {
		stateReader.Poll()
		if control != nil {
			if manager {
				control.SetAdaptiveRetry(m.AdaptiveRetransmission())
				control.SetTxWindow(m.TxWindow())
			}
			if multiport {
				control.SetMultiportEnabled(m.MultiportAvailable())
				if !control.PublishMultiportTargets(m.MultiportTargets()) {
					return fmt.Errorf("BF4 multiport target inventory exceeds channel contract")
				}
			}
			if err := control.Poll(); err != nil {
				return err
			}
			if manager {
				m.SetRemoteVport(control.RemoteVport())
			}
			if manager {
				total, count := control.VFInventory()
				if err := m.SetRemoteVFInventory(total, count); err != nil {
					return err
				}
				for number := uint16(1); number <= total; number++ {
					f := control.Function(number)
					snapshot, present := f.RemoteVport()
					if err := m.SetRemoteVF(number, snapshot, present, f); err != nil {
						return err
					}
				}
			}

			if !manager {
				m.SetRemoteAdaptiveRetransmission(control.AdaptiveRetry())
				m.SetRemoteTxWindow(control.TxWindow())
				for number := uint16(1); number <= vfCount; number++ {
					if err := m.SetVFDefaultGUID(number, control.Function(number).DesiredGUID()); err != nil {
						return err
					}
					if err := m.SetVFDefaultMAC(number, control.Function(number).DesiredMAC()); err != nil {
						return err
					}
				}
				if err := m.SetHostControl(control.Enabled(), control.Admin()); err != nil {
					return err
				}
			}
		}
		if network != nil {
			select {
			case err := <-network.Errors():
				return err
			default:
			}
		}
		if manager && control != nil {
			if err := m.PollMultiportCommands(); err != nil {
				return err
			}
			m.ForwardManaged()
		}
		err := m.HandleEvents()
		if control != nil && !manager {
			control.SetLocalVport(m.LocalVport())
		}
		if faults != nil && (faults.Stats.Data+faults.Stats.ACK)%64 == 0 && faults.Stats.Data+faults.Stats.ACK > 0 {
			log.Printf("RDMA_TEST_FAULTS %+v", faults.Stats)
		}
		return err
	})
	if err != nil {
		return err
	}
	wake = notifier
	if control != nil {
		control.SetStatistics(counters)
		control.SetNotifier(notifier)
	}
	m.SetNotifier(notifier)
	stateReader.SetNotify(notifier.Notify)
	if err := s.MSIXWords(model.MSIXVectors, m.MSIXPendingWord); err != nil {
		return err
	}
	if !manager {
		if control == nil {
			return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BF4 VF support requires its managed host attachment"}
		}
		if err := declareVFs(s, m, control, vfCount); err != nil {
			return err
		}
	}

	// Bind immutable loader dependencies before restoring live DPA processes.
	if err := configureDPALibraries(s, m); err != nil {
		return err
	}

	cp := &checkpoint.NIC{Model: m, Gateway: gateway, Control: control}
	if manager && control != nil {
		m.RebindCheckpointVFLinks(func(number uint16) model.PacketLink { return control.Function(number) })
	}
	cp.StopWorker = func() {
		if firmwareCancel != nil {
			firmwareCancel()
			<-firmwareDone
			firmwareCancel = nil
			firmwareDone = nil
		}
	}
	cp.StartWorker = func(resume bool) {
		if psid != "" && firmwareCancel == nil {
			options := firmwareworker.Options{}
			options.Resume = resume && m.RunningFirmwareLoaded()
			firmwareCancel, firmwareDone = startFirmware(s.VMD(), m, psid, firmwareRefresh, &firmwareReady, notifier, options)
		}
	}
	if err := s.Checkpoint(cp); err != nil {
		return err
	}
	if err := s.OnReset(func() {
		if psid != "" {
			m.BeginFirmwareReset()
			select {
			case firmwareRefresh <- struct{}{}:
			default:
			}
		}
		m.Reset()
		gateway.Reset()
		if control != nil {
			control.Reset()
			if !manager {
				_ = m.SetHostEnabled(false)
			}
			notifier.Notify()
		}
		if faults != nil {
			faults.Reset()
		}
		if network != nil {
			network.Reset()
		}
	}); err != nil {
		return err
	}
	if err := s.OnClose(func() error {
		cp.StopWorker()
		m.Close()
		if control != nil {
			control.Reset()
		}
		if faults != nil {
			log.Printf("RDMA_TEST_FAULTS %+v", faults.Stats)
		}
		return profileLease.Close()
	}); err != nil {
		return err
	}
	if err := s.OnAttach(func() error {
		profileLease, err = profiling.Acquire(counters != nil)
		if err != nil {
			return err
		}
		if profileLease != nil {
			profileLease.Observe(s.Port(), counters)
			profileLease.ObserveState(stateReader)
			log.Printf("bf4 pprof pid=%d port=%s url=%s", os.Getpid(), s.Port(), profileLease.URL())
		}
		if !cp.Restored() {
			if err := configureLinkRate(s, m); err != nil {
				return err
			}
		}
		if !cp.Restored() {
			if err := configurePCCReactionPoint(s, m); err != nil {
				return err
			}
		}
		if planeConfigErr != nil {
			return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid BlueField-4 plane attachment", Cause: planeConfigErr}
		}
		if !cp.Restored() {
			cp.StartWorker(false)
		}
		if control != nil && !cp.Restored() {
			control.Reset()
			notifier.Notify()
		}
		if !ownsUplink {
			if faultMode != "" {
				faults = &rdmafault.Injector{Link: control}
				m.SetPacketLink(faults)
			} else {
				m.SetPacketLink(control)
			}
			return nil
		}
		provider, ok := s.VMD().(device.NetworkProvider)
		if !ok {
			return &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "BlueField-4 requires a managed Ethernet network"}
		}
		var err error
		network, err = provider.Network(notifier)
		if err != nil {
			return err
		}
		if manager {
			if cp.Restored() {
				m.RebindManagedLinks(control, m.PhysicalPacketLink(network))
			} else {
				m.SetManagedLinks(control, m.PhysicalPacketLink(network))
			}
			return nil
		}
		if faultMode != "" {
			faults = &rdmafault.Injector{Link: m.PhysicalPacketLink(network)}
			m.SetPacketLink(faults)
		} else {
			m.SetPacketLink(m.PhysicalPacketLink(network))
		}
		return nil
	}); err != nil {
		return err
	}

	return s.Attach()
}
