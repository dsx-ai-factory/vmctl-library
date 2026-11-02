// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package main

import (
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
	if err := native.RegisterSetup("connectx9", []string{"host"}, setup); err != nil {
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
	m.SetMAC([6]byte(mac))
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
		if network != nil {
			select {
			case err := <-network.Errors():
				return err
			default:
			}
		}
		err := m.HandleEvents()
		if faults != nil && (faults.Stats.Data+faults.Stats.ACK)%64 == 0 && faults.Stats.Data+faults.Stats.ACK > 0 {
			log.Printf("RDMA_TEST_FAULTS %+v", faults.Stats)
		}
		return err
	})
	if err != nil {
		return err
	}
	m.SetNotifier(notifier)
	if err := s.MSIXWords(model.MSIXVectors, m.MSIXPendingWord); err != nil {
		return err
	}
	if err := s.OnReset(func() {
		m.Reset()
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
		if faults != nil {
			log.Printf("RDMA_TEST_FAULTS %+v", faults.Stats)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := s.OnAttach(func() error {
		provider, ok := s.VMD().(device.NetworkProvider)
		if !ok {
			return &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "ConnectX-9 requires a managed Ethernet network"}
		}
		var err error
		network, err = provider.Network(notifier)
		if err != nil {
			return err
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
