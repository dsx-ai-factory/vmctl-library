// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/connectx9/model"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpoint"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	sharedfirmware "github.com/NVIDIA/vmctl/devices/mlx5/shared/firmware"
	firmwareworker "github.com/NVIDIA/vmctl/devices/mlx5/shared/firmwareworker"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functionpeer"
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
	if err := native.RegisterSetup("connectx9", []string{"host", "ecpf", "host1", "ecpf1", "host2", "ecpf2", "host3", "ecpf3"}, setup); err != nil {
		log.Fatal(err)
	}
}
func main() {
	if err := native.WriteDescriptor(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
func setup(s *native.Setup) error {
	if err := s.UseFilesystem(); err != nil {
		return err
	}
	psid, _ := s.Parameter("firmware_psid")
	catalogText, _ := s.Parameter("firmware_catalog")
	catalog, catalogErr := firmwareworker.ParseCatalog(catalogText, psid)
	if catalogErr != nil {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid ConnectX-9 firmware catalog", Cause: catalogErr}
	}
	firmwareOptions := firmwareworker.Options{Catalog: catalog, ReportError: func(err error) { log.Printf("connectx9 firmware update: %v", err) }}
	var firmwareReady atomic.Bool
	firmwareReady.Store(psid == "")
	if err := s.OnReady(firmwareReady.Load); err != nil {
		return err
	}
	firmwareRefresh := make(chan struct{}, 1)
	var checkpointFirmware *sharedfirmware.Controller
	var firmwareCancel context.CancelFunc
	var firmwareDone <-chan struct{}

	if err := s.EnableDMA(); err != nil {
		return err
	}
	planes, _ := s.Parameter("planes")
	// Metadata generation visits every declared port without parameters.
	// Validate whether a configured device enables this port at attach time.
	plane, manager, _ := functionPlane(s.Port(), "4")
	_, _, planeConfigErr := functionPlane(s.Port(), planes)
	management, _ := s.Parameter("management")
	if management != "" && management != "ecpf" {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "ConnectX-9 management must be ecpf or empty"}
	}
	eswitch, _ := s.Parameter("eswitch_manager")
	if eswitch != "" && eswitch != "true" && eswitch != "false" {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "ConnectX-9 eswitch_manager must be true, false or empty"}
	}
	if eswitch == "true" && !manager && management != "ecpf" {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "ConnectX-9 eswitch_manager requires ECPF management"}
	}
	managed := manager || management == "ecpf"
	if (planes == "2" || planes == "4") && management != "ecpf" {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "multiple planes require management=ecpf"}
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
		macText = "02:00:00:09:00:01"
	}
	mac, err := net.ParseMAC(macText)
	if err != nil || len(mac) != 6 {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "ConnectX-9 requires a six-byte MAC address", Cause: err}
	}
	ecpfMAC, _ := s.Parameter("ecpf_mac")
	localMAC, err := functionMAC([6]byte(mac), ecpfMAC, manager)
	if err != nil {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid ConnectX-9 function MAC", Cause: err}
	}
	if err := validatePlaneMACs([6]byte(mac), ecpfMAC, planes); err != nil {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid ConnectX-9 plane MAC addresses", Cause: err}
	}
	localMAC = planeMAC(localMAC, plane)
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
	var control *functionpeer.Endpoint
	var wake device.Notifier
	if managed {
		control, err = functionpeer.NewConnectX9Plane(s.Peers(), manager, plane)
		if err != nil {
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
			hostMAC = planeMAC(hostMAC, plane)
			if err := m.ConfigureHostMAC(hostMAC); err != nil {
				return err
			}
		}
		m.SetHostAdminPublisher(control.SetAdmin)
	}
	m.ConfigureESwitchManager(eswitch == "true")
	if len(catalog) != 0 && m.CanManageFirmware() {
		sizes := make([]uint32, 0, len(catalog))
		for _, image := range catalog {
			sizes = append(sizes, uint32(image.Size))
		}
		controller, err := sharedfirmware.NewController(sizes)
		if err != nil {
			return err
		}
		if err := m.ConfigureFirmwareControl(controller); err != nil {
			return err
		}
		checkpointFirmware = controller
		firmwareOptions.Requests, firmwareOptions.Replies = controller.Requests, controller.Replies
	}

	m.ResourceTrace = func(format string, args ...any) {
		log.Printf("connectx9 "+format, args...)
	}
	m.Trace = func(op, mod uint16, in []byte, outSize int, status byte) {
		if status != 0 || op >= 0x500 && op <= 0x50e || op == 0x200 || op == 0x761 {
			log.Printf("cx9 command op=%x mod=%x in=%d out=%d status=%x request=%x", op, mod, len(in), outSize, status, in[:min(len(in), 384)])
		}
	}
	gateway := vsc.New(0x224)
	if !manager {
		gateway.PrebootRead, gateway.PrebootWrite = m.ReadPreboot, m.WritePreboot
	}
	// ConnectX-9 hardware ID, distinct from PCI device ID 0x1025.
	if control != nil && manager && (planes == "2" || planes == "4") {
		control.EnablePCC(m.AccessSiblingPCC)
	}
	if control != nil && manager && planes == "4" {
		if eswitch == "true" {
			for sibling := uint8(0); sibling < 4; sibling++ {
				if sibling == plane {
					continue
				}
				link, err := control.EnableMultiportPeer(sibling, func(frame []byte) { m.ReceiveMultiportUplinkFrom(2+2*uint16(sibling), frame) })
				if err != nil {
					return err
				}
				if err := m.ConfigureMultiportUplink(2+2*uint16(sibling), link); err != nil {
					return err
				}
			}
		}
	}
	gateway.AccessRegister = func(id uint16, write bool, payload []byte) byte {
		if id == dpa.PPCCRegister && plane != 0 && control != nil && m.CanForwardPCC() {
			return control.AccessPCC(write, payload)
		}
		return m.AccessManagementRegister(id, write, payload)
	}
	if err := s.PCIVendorCapability(24, gateway.Read, gateway.Write); err != nil {
		return err
	}
	if err := s.PCI(device.PCIIdentity{VendorID: 0x15b3, DeviceID: 0x1025, ClassID: 0x0200}); err != nil {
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
		// Keep multi-card SF windows out of the limited 32-bit PCI MMIO aperture.
		if err := s.BAR64(model.SFBARSize, m.ReadSF, func(o, v uint64, n uint32) {
			if err := m.WriteSF(o, v, n); err != nil {
				log.Printf("warning: %v", err)
			}
		}); err != nil {
			return err
		}
		// SF reads use ReadSF above. Per-SF RAM overlays exhaust QEMU memory
		// sections when eight four-plane cards are attached to one guest.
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
			if err := control.Poll(); err != nil {
				return err
			}
			if manager {
				m.SetRemoteVport(control.RemoteVport())
			}
			if !manager {
				m.SetRemoteAdaptiveRetransmission(control.AdaptiveRetry())
				m.SetRemoteTxWindow(control.TxWindow())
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
	// Bind immutable loader dependencies before restoring live DPA processes.
	if err := configureDPALibraries(s, m); err != nil {
		return err
	}

	cp := &checkpoint.NIC{Model: m, Gateway: gateway, Control: control, Firmware: checkpointFirmware}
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
			options := firmwareOptions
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
			log.Printf("connectx9 pprof pid=%d port=%s url=%s", os.Getpid(), s.Port(), profileLease.URL())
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
			return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid ConnectX-9 plane attachment", Cause: planeConfigErr}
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
			return &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "ConnectX-9 requires a managed Ethernet network"}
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
