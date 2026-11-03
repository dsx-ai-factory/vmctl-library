// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/binary"
	"github.com/nvidia-dev/vmctl/devices/connectx9/internal/functionpeer"
	"github.com/nvidia-dev/vmctl/devices/connectx9/internal/rdmafault"
	"github.com/nvidia-dev/vmctl/devices/connectx9/model"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
	"github.com/nvidia-dev/vmctl/pkg/device"
	"github.com/nvidia-dev/vmctl/pkg/device/native"
	"log"
	"net"
	"os"
)

func init() {
	if err := native.RegisterSetup("connectx9", []string{"host", "ecpf", "host1", "ecpf1"}, setup); err != nil {
		log.Fatal(err)
	}
}
func main() {
	if err := native.WriteDescriptor(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
func setup(s *native.Setup) error {
	if err := s.EnableDMA(); err != nil {
		return err
	}
	planes, _ := s.Parameter("planes")
	// Metadata generation visits every declared port without parameters.
	// Validate whether a configured device enables this port at attach time.
	plane, manager, _ := functionPlane(s.Port(), "2")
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
	if planes == "2" && management != "ecpf" {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "two planes require management=ecpf"}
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
	if err := m.ConfigurePlane(plane); err != nil {
		return err
	}
	var control *functionpeer.Endpoint
	var wake device.Notifier
	if managed {
		control, err = functionpeer.NewPlane(s.Peers(), manager, plane)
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
			hostMAC[5] ^= plane << 6
			if err := m.ConfigureHostMAC(hostMAC); err != nil {
				return err
			}
		}
		m.SetHostAdminPublisher(control.SetAdmin)
	}
	m.ConfigureESwitchManager(eswitch == "true")
	m.Trace = func(op, mod uint16, in []byte, outSize int, status byte) {
		if status != 0 || op >= 0x500 && op <= 0x50e || op == 0x200 || op == 0x761 {
			log.Printf("cx9 command op=%x mod=%x in=%d out=%d status=%x request=%x", op, mod, len(in), outSize, status, in[:min(len(in), 384)])
		}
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
	faultMode, _ := s.Parameter("rdma-test-faults")
	if faultMode != "" && faultMode != "reorder-loss-duplicate" {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "unknown RDMA test fault mode"}
	}
	var faults *rdmafault.Injector
	var network device.PacketNetwork
	notifier, err := s.OnEvent(func() error {
		if control != nil {
			if err := control.Poll(); err != nil {
				return err
			}
			if manager {
				m.SetRemoteVport(control.RemoteVport())
			}
			if !manager {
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
		control.SetNotifier(notifier)
	}
	m.SetNotifier(notifier)
	if err := s.MSIXWords(model.MSIXVectors, m.MSIXPendingWord); err != nil {
		return err
	}
	if err := s.OnReset(func() {
		m.Reset()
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
		m.Close()
		if control != nil {
			control.Reset()
		}
		if faults != nil {
			log.Printf("RDMA_TEST_FAULTS %+v", faults.Stats)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := s.OnAttach(func() error {
		if planeConfigErr != nil {
			return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid ConnectX-9 plane attachment", Cause: planeConfigErr}
		}
		if control != nil {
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
			m.SetManagedLinks(control, network)
			return nil
		}
		if faultMode != "" {
			faults = &rdmafault.Injector{Link: network}
			m.SetPacketLink(faults)
		} else {
			m.SetPacketLink(network)
		}
		return nil
	}); err != nil {
		return err
	}

	return s.Attach()
}
