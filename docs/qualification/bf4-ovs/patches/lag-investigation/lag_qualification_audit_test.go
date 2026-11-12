// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package model
import "testing"
func TestLAGQualificationAudit(t *testing.T) {
 m,_:=bf4HWSManager(t)
 out:=firmware(t,m,0x100,make([]byte,16),4112)
 t.Logf("manager=%d lag_master=%d num_lag_ports=%d local_num_ports=%d",get(out[16:],"cmd_hca_cap","vport_group_manager"),get(out[16:],"cmd_hca_cap","lag_master"),get(out[16:],"cmd_hca_cap","num_lag_ports"),get(out[16:],"cmd_hca_cap","num_ports"))
 for _,op:=range []uint16{0x840,0x841,0x842,0x843} {r:=firmware(t,m,op,make([]byte,64),256);t.Logf("LAG opcode=%#x status=%#x",op,r[0])}
}
