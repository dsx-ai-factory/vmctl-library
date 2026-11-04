#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
import importlib.util
from pathlib import Path
import unittest
import sys
import io
import contextlib
import subprocess
sys.dont_write_bytecode = True
from unittest.mock import patch, MagicMock
from types import SimpleNamespace

sys.path.insert(0, str(Path(__file__).parents[1] / "build"))
import mlx5_lab

spec = importlib.util.spec_from_file_location("eswitch", Path(__file__).parents[1] / "build/mlx5-ovs.py")
eswitch = importlib.util.module_from_spec(spec)
spec.loader.exec_module(eswitch)

class OffloadEvidence(unittest.TestCase):
    line = "ufid:abc, in_port(2),eth(),ipv4(src=198.18.0.1,dst=198.18.0.2,proto=1,tos=0,ttl=64,frag=no), packets:23, bytes:1932, offloaded:yes, dp:doca, actions:wire"

    def test_native_flow_counts(self):
        self.assertEqual(eswitch.offloaded_packets(self.line, "198.18.0.1", "198.18.0.2"), 23)

    def test_rejects_software_and_unrelated_evidence(self):
        for line in (self.line.replace("dp:doca", "dp:ovs"),
                     self.line.replace("offloaded:yes", "offloaded:no"),
                     self.line.replace("proto=1,", "proto=17,"),
                     self.line.replace("src=198.18.0.1,", "src=198.18.0.10,"),
                     self.line.replace("dst=198.18.0.2,", "dst=198.18.0.20,"),
                     self.line.replace("packets:23", "packets:0"),
                     self.line.replace("packets:23", "packets:unknown")):
            with self.subTest(line=line):
                self.assertEqual(eswitch.offloaded_packets(line, "198.18.0.1", "198.18.0.2"), 0)

    def test_checks_forward_and_drop_actions_independently(self):
        drop = self.line.replace("actions:wire", "actions:drop")
        self.assertEqual(eswitch.offloaded_packets(drop, "198.18.0.1", "198.18.0.2"), 0)
        self.assertEqual(eswitch.offloaded_packets(drop, "198.18.0.1", "198.18.0.2", "drop"), 23)
        self.assertEqual(eswitch.offloaded_packets(self.line, "198.18.0.1", "198.18.0.2", "drop"), 0)

    def test_does_not_combine_evidence_across_lines(self):
        dump = self.line.replace("dp:doca", "dp:ovs") + "\n" + "offloaded:yes, dp:doca"
        self.assertEqual(eswitch.offloaded_packets(dump, "198.18.0.1", "198.18.0.2"), 0)

    def test_sums_only_matching_entries(self):
        dump = self.line + "\n" + self.line.replace("packets:23", "packets:4")
        self.assertEqual(eswitch.offloaded_packets(dump, "198.18.0.1", "198.18.0.2"), 27)

class NativeSetup(unittest.TestCase):
    def test_switchdev_rename_finishes_before_interface_snapshot(self):
        settled = False
        def command(*args):
            nonlocal settled
            if args[:2] == ("udevadm", "settle"):
                settled = True
            if args[:2] == ("ip", "link"):
                if args[4] == "eth0":
                    raise OSError("Cannot find device eth0: renamed by udev")
        fake = MagicMock()
        fake.__truediv__.return_value = fake
        fake.iterdir.side_effect = lambda: iter([SimpleNamespace(name="ens18nc1pf0" if settled else "eth0")])
        with patch.object(mlx5_lab, "Path", return_value=fake), patch.object(mlx5_lab, "run", side_effect=command):
            mlx5_lab.activate_ports("0000:01:00.0")
        self.assertTrue(settled)

    def test_icmp_counter_rules_do_not_share_dhcp_megaflows(self):
        with patch.object(eswitch, "ports_ready"), patch.object(eswitch, "flow") as flow:
            eswitch.forward()
        exact = [c.args[2] for c in flow.call_args_list if c.args[0] == "add-flow" and "priority=150," in c.args[2]]
        self.assertEqual(len(exact), 2)
        self.assertTrue(any("in_port=2,icmp,nw_src=198.18.0.1,nw_dst=198.18.0.2,actions=output:1" in rule for rule in exact))
        self.assertTrue(any("in_port=1,icmp,nw_src=198.18.0.2,nw_dst=198.18.0.1,actions=output:2" in rule for rule in exact))

class Diagnostics(unittest.TestCase):
    def render(self, error):
        output=io.StringIO()
        with patch.object(eswitch, "main", side_effect=error), contextlib.redirect_stderr(output):
            code=eswitch.entrypoint()
        self.assertEqual(code,1)
        return output.getvalue()

    def test_validation_output(self):
        self.assertEqual(self.render(ValueError("expected one DPU PF (15b3:a2dc); found []")),
                         "DCA check failed\n  problem: expected one DPU PF (15b3:a2dc); found []\n")

    def test_subprocess_output(self):
        error=subprocess.CalledProcessError(1,["ip","link","set","dev","eth0","up"],stderr="Cannot find device eth0\n")
        self.assertEqual(self.render(error),
                         "DCA command failed\n  command: ip link set dev eth0 up\n  exit status: 1\n  system error: Cannot find device eth0\n")

if __name__ == "__main__":
    unittest.main()
