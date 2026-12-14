// SPDX-License-Identifier: MIT
// Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const manager = "xyz.openbmc_project.BIOSConfig.Manager"

var attrs = []struct {
	name   string
	values [2]string
}{
	{"HostPrivilegeLevel", [2]string{"Restricted", "Privileged"}},
	{"InternalCPUModel", [2]string{"Embedded", "Separated"}},
}
var property = []string{"xyz.openbmc_project.BIOSConfigManager", "/xyz/openbmc_project/bios_config/manager", manager}

func bus(op string, rest ...string) ([]byte, error) {
	argv := append([]string{op}, property...)
	argv = append(argv, rest...)
	return exec.Command("busctl", argv...).Output()
}
func selections(bits byte) map[string]string {
	out := map[string]string{}
	for i, a := range attrs {
		out[a.name] = a.values[(bits>>i)&1]
	}
	return out
}
func bitsFor(values map[string]string, base byte) (byte, error) {
	for key, value := range values {
		found := false
		for i, a := range attrs {
			if a.name != key {
				continue
			}
			found = true
			switch value {
			case a.values[0]:
				base &^= 1 << i
			case a.values[1]:
				base |= 1 << i
			default:
				return 0, fmt.Errorf("invalid %s value %q", key, value)
			}
		}
		if !found {
			return 0, fmt.Errorf("unmanaged BIOS attribute %q", key)
		}
	}
	return base, nil
}
func publish(bits byte) error {
	argv := []string{"BaseBIOSTable", "a{s(sbsssvva(svs))}", "2"}
	for i, a := range attrs {
		argv = append(argv, a.name, manager+".AttributeType.Enumeration", "false", a.name, "", "BlueField", "s", a.values[(bits>>i)&1], "s", a.values[0], "2")
		for j, v := range a.values {
			argv = append(argv, manager+".BoundType.OneOf", "s", v, "enum"+strconv.Itoa(j))
		}
	}
	_, err := bus("set-property", argv...)
	return err
}
func values(prop string, index int) (map[string]string, error) {
	argv := append([]string{"--json=short", "get-property"}, property...)
	argv = append(argv, prop)
	raw, err := exec.Command("busctl", argv...).Output()
	if err != nil {
		return nil, err
	}
	var rows struct{ Data map[string][]json.RawMessage }
	if err = json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	result := map[string]string{}
	for name, fields := range rows.Data {
		if len(fields) <= index {
			return nil, fmt.Errorf("invalid %s entry", prop)
		}
		var v struct {
			Type string
			Data string
		}
		if err := json.Unmarshal(fields[index], &v); err != nil || v.Type != "s" {
			return nil, fmt.Errorf("invalid %s variant", name)
		}
		result[name] = v.Data
	}
	return result, nil
}
func readDevice() (byte, byte, error) {
	output, err := exec.Command("i2ctransfer", "-y", "9", "r4@0x52").Output()
	if err != nil {
		return 0, 0, err
	}
	fields := strings.Fields(string(output))
	if len(fields) != 4 {
		return 0, 0, fmt.Errorf("invalid settings register")
	}
	var v [4]byte
	for i, f := range fields {
		n, err := strconv.ParseUint(f, 0, 8)
		if err != nil {
			return 0, 0, err
		}
		v[i] = byte(n)
	}
	if v[0] != 1 || v[1] > 3 || v[2] > 3 || v[3] != 1 {
		return 0, 0, fmt.Errorf("settings device unavailable")
	}
	return v[1], v[2], nil
}
func publishPending(bits byte) error {
	argv := []string{"PendingAttributes", "a{s(sv)}", strconv.Itoa(len(attrs))}
	for i, a := range attrs {
		argv = append(argv, a.name, manager+".AttributeType.Enumeration", "s", a.values[(bits>>i)&1])
	}
	_, err := bus("set-property", argv...)
	return err
}

type adapter struct {
	initialized bool
	current     byte
}

func (a *adapter) reconcile() error {
	current, staged, err := readDevice()
	if err != nil {
		return fmt.Errorf("read device: %w", err)
	}
	base, err := values("BaseBIOSTable", 5)
	if err != nil {
		return err
	}
	shown, err := bitsFor(base, 0)
	if err != nil {
		return err
	}
	if len(base) != len(attrs) || shown != current {
		if err := publish(current); err != nil {
			return err
		}
		a.initialized = false
	}
	pending, err := values("PendingAttributes", 1)
	if err != nil {
		return err
	}
	desired, err := bitsFor(pending, current)
	if err != nil {
		return err
	}
	if !a.initialized || a.current != current {
		if desired != staged {
			if err := publishPending(staged); err != nil {
				return err
			}
		}
		a.current, a.initialized = current, true
		return nil
	}
	if desired != staged {
		if _, err = exec.Command("i2ctransfer", "-y", "9", "w2@0x52", "1", strconv.Itoa(int(desired))).Output(); err != nil {
			return fmt.Errorf("stage device: %w", err)
		}
	}
	return nil
}

// fw_printenv selects its writer mode from argv[0] in the stock image.
func forwardEnv(args []string) error {
	const stock = "/usr/sbin/fw_printenv"
	if len(args) < 2 || args[1] != "emmc_secure_erase" || len(args) > 3 {
		return syscall.Exec(stock, args, os.Environ())
	}
	value := ""
	if len(args) == 3 {
		value = args[2]
	}
	if len(value) > 32 {
		return fmt.Errorf("eMMC environment value exceeds register capacity")
	}
	cmd := exec.Command(stock)
	cmd.Args = args
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	return mirrorErase(value)
}

func mirrorErase(value string) error {
	payload := []string{"-y", "9", fmt.Sprintf("w%d@0x52", 2+len(value)), "2", strconv.Itoa(len(value))}
	for _, b := range []byte(value) {
		payload = append(payload, strconv.Itoa(int(b)))
	}
	for attempt := 0; attempt < 10; attempt++ {
		if err := exec.Command("i2ctransfer", payload...).Run(); err != nil {
			return fmt.Errorf("forward eMMC environment write: %w", err)
		}
		time.Sleep(100 * time.Millisecond)
		raw, err := exec.Command("i2ctransfer", "-y", "9", fmt.Sprintf("r%d@0x52", 6+len(value))).Output()
		if err != nil {
			return err
		}
		fields := strings.Fields(string(raw))
		if len(fields) != 6+len(value) {
			continue
		}
		bytes := make([]byte, len(fields))
		for i, field := range fields {
			v, err := strconv.ParseUint(field, 0, 8)
			if err != nil {
				return err
			}
			bytes[i] = byte(v)
		}
		if bytes[0] == 1 && bytes[3] == 1 && bytes[4] == 0xe1 && int(bytes[5]) == len(value) && string(bytes[6:]) == value {
			log.Print("board device acknowledged emmc_secure_erase setting; disk erasure is unimplemented")
			return nil
		}
	}
	return fmt.Errorf("device did not acknowledge eMMC environment write")
}

func main() {
	if filepath.Base(os.Args[0]) == "fw_setenv" {
		if err := forwardEnv(os.Args); err != nil {
			log.Fatal(err)
		}
		return
	}
	var last string
	var a adapter
	for {
		err := a.reconcile()
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		if msg != last && msg != "" {
			log.Print(msg)
		}
		last = msg
		time.Sleep(time.Second)
	}
}
