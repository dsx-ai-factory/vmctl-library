# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

import json
from pathlib import Path
import subprocess
import unittest


NICO = Path(__file__).resolve().parents[3]
FINALIZE = (NICO / "lab/build/finalize.sh").read_text()
HELPERS = FINALIZE[:FINALIZE.index("cloud-init status --wait")]


class FinalizeTest(unittest.TestCase):
    def run_shell(self, body):
        self.assertEqual(FINALIZE, (NICO / "lab-arm64/build/finalize.sh").read_text())
        return subprocess.run(["bash", "-c", HELPERS + "\ntrap - EXIT\n" + body],
                              capture_output=True, text=True)

    def test_readiness_is_bounded(self):
        for ready, expected in ((3, 0), (13, 1)):
            result = self.run_shell("""
sleep() { :; }
attempts=0
kube() {
  if [[ "$*" == "get --raw=/readyz --request-timeout=5s" ]]; then return 0; fi
  [[ "$*" == "get deployment/nico-pxe -n nico-system --request-timeout=5s" ]] || exit 2
  echo probe >&2
  attempts=$((attempts+1))
  (( attempts >= %s ))
}
wait_for_pxe_api kube
""" % ready)
            self.assertEqual(result.returncode, expected)
            self.assertEqual(result.stderr.count("probe"), min(ready, 12))

    def test_status_and_controller_warnings(self):
        result = self.run_shell("""
kube() {
  case "$*" in
    *"get deployment/nico-pxe"*) echo '{"metadata":{"name":"nico-pxe","generation":3}}' ;;
    *"get pods"*) echo '{"items":[{"metadata":{"name":"nico-pxe-old","deletionTimestamp":"now"},
      "status":{"conditions":[{"type":"Ready","status":"False","reason":"Unschedulable"}],
      "initContainerStatuses":[{"name":"artifacts","state":{"waiting":{"reason":"ImagePullBackOff"}}}]}},
      {"metadata":{"name":"unrelated"}}]}' ;;
    *"get endpointslices -l kubernetes.io/service-name=nico-pxe-external"*) echo '{"items":[]}' ;;
    *"get bfb selected"*) echo '{"metadata":{"name":"selected"},"spec":{"secret":"private"},
      "status":{"conditions":[{"type":"Ready","status":"False","reason":"DownloadFailed"}]}}' ;;
    *"involvedObject.kind=BFB,involvedObject.name=selected,type=Warning"*)
      echo '{"items":[{"reason":"Failed","message":"connection refused"}]}' ;;
    *) exit 2 ;;
  esac
}
report_pxe_state kube
report_bfb_state selected kube
""")
        self.assertEqual(result.returncode, 0, result.stderr)
        deployment, pod, endpoints, bfb, event = map(json.loads, result.stderr.splitlines())
        self.assertEqual(deployment["generation"], 3)
        self.assertEqual(pod["deleting"], "now")
        self.assertEqual(pod["containers"][0]["reason"], "ImagePullBackOff")
        self.assertEqual(pod["conditions"][0]["reason"], "Unschedulable")
        self.assertEqual(endpoints["pxeEndpoints"], [])
        self.assertEqual(bfb["conditions"][0]["reason"], "DownloadFailed")
        self.assertEqual(event["message"], "connection refused")
        self.assertNotIn("private", result.stderr)

    def test_snapshot_failure_preserves_exit_status(self):
        result = self.run_shell("""
timeout() { return 1; }
function /snap/bin/microk8s { return 1; }
pxe_artifact_image=test
dpu_bfb_name=selected
trap record_finalization_failure EXIT
exit 42
""")
        self.assertEqual(result.returncode, 42)
        self.assertIn("could not inspect PXE endpoints", result.stderr)
        self.assertIn("could not inspect BFB controller events", result.stderr)
