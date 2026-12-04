#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Exercise allocation payloads and refusal of mismatched existing attachments."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SOURCE = Path(__file__).with_name("configure-vpc.sh").read_text()
ALLOCATE = "allocate_host() {" + SOURCE.split("allocate_host() {", 1)[1].split("\n# Initial provisioning", 1)[0]
ATTACHMENTS = [{"spectrumXPartitionId": "partition", "device": "CX9", "deviceInstance": i,
                "attachmentType": "Physical"} for i in range(8)]


class AllocationTests(unittest.TestCase):
    def test_partition_resolution_uses_current_site(self):
        block = "spectrum_x_attachments='[]'" + SOURCE.split("spectrum_x_attachments='[]'", 1)[1].split('\ninstances_for_machine()', 1)[0]
        for partitions, should_create in [([], True), ([{'id': 'current-partition', 'name': 'astra'}], False)]:
            with self.subTest(partitions=partitions), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                (root / 'partitions').write_text(json.dumps(partitions))
                script = '''set -eu
site_id=current-site
SPECTRUM_X_PARTITION_NAME=astra
SPECTRUM_X_DEVICE=CX9
SPECTRUM_X_COUNT=8
rest() {
  if [ "$1" = GET ]; then
    [ "$2" = '/spectrumx-partition?siteId=current-site&pageSize=100' ] || exit 91
    cat "$FIXTURE/partitions"
  else
    [ "$2" = '/spectrumx-partition' ] || exit 92
    printf '%s' "$3" > "$FIXTURE/create"
    printf '{"id":"current-partition"}'
  fi
}
wait_for_status() { [ "$1:$2" = spectrumx-partition:current-partition ]; }
''' + block + '\nprintf "%s" "$spectrum_x_attachments" > "$FIXTURE/attachments"\n'
                result = subprocess.run(['sh', '-c', script], capture_output=True, text=True,
                                        env={**os.environ, 'FIXTURE': directory})
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual((root / 'create').exists(), should_create)
                if should_create:
                    self.assertEqual(json.loads((root / 'create').read_text()), {'name': 'astra', 'siteId': 'current-site'})
                rows = json.loads((root / 'attachments').read_text())
                self.assertEqual(rows, [{**a, 'spectrumXPartitionId': 'current-partition'} for a in ATTACHMENTS])

    def run_allocate(self, attachments, current):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "current").write_text(json.dumps(current))
            script = """set -eu
MACHINE_PREFIX=lab
vpc_id=vpc
prefix_id=prefix
operating_system_id=os
tenant_id=tenant
management_user_data=${TEST_USER_DATA:-}
instances_for_machine() { cat "$FIXTURE/current"; }
refresh_allocation_token() { :; }
wait_for_status() { :; }
wait_for_allocatable_machine() { :; }
rest() { printf '%s' "$3" > "$FIXTURE/payload"; printf '{"id":"instance"}'; }
""" + ALLOCATE + "\nallocate_host 1 machine\n"
            result = subprocess.run(["sh", "-c", script], env={**os.environ,
                "FIXTURE": directory, "spectrum_x_attachments": json.dumps(attachments)},
                text=True, capture_output=True)
            payload = root / "payload"
            return result, json.loads(payload.read_text()) if payload.exists() else None

    def test_generic_payload_unchanged(self):
        result, payload = self.run_allocate([], [])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertNotIn("spectrumXAttachments", payload)
        self.assertNotIn("userData", payload)
        self.assertEqual(payload["interfaces"], [{"vpcPrefixId": "prefix", "isPhysical": True}])

    def test_management_user_data_is_forwarded_exactly(self):
        from unittest.mock import patch
        data = '#cloud-config\n{"users":["default",{"name":"vm"}]}\n'
        with patch.dict(os.environ, {'TEST_USER_DATA': data}):
            result, payload = self.run_allocate([], [])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(payload['userData'], data)

    def test_eight_physical_attachments(self):
        result, payload = self.run_allocate(ATTACHMENTS, [])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(payload["spectrumXAttachments"], ATTACHMENTS)

    def test_existing_attachment_validation(self):
        base = {"id": "instance", "vpcId": "vpc", "operatingSystemId": "os",
                "interfaces": [{"vpcPrefixId": "prefix"}]}
        for actual, success in [(list(reversed(ATTACHMENTS)), True), ([], False),
                                (ATTACHMENTS[:-1], False),
                                ([{**a, "spectrumXPartitionId": "wrong"} for a in ATTACHMENTS], False)]:
            with self.subTest(actual=actual):
                rows = [{**a, "status": "Ready", "id": str(i)} for i, a in enumerate(actual)]
                result, payload = self.run_allocate(ATTACHMENTS, [{**base, "spectrumXAttachments": rows}])
                self.assertEqual(result.returncode == 0, success, result.stderr)
                self.assertIsNone(payload, "existing instances must never be recreated")


if __name__ == "__main__":
    unittest.main()
