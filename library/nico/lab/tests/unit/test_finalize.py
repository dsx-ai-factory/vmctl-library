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
                              capture_output=True, text=True, timeout=10)

    def test_readiness_is_bounded(self):
        for ready, expected in ((3, 0), (26, 1)):
            with self.subTest(ready=ready):
                result = self.run_shell("""
sleep() { echo "sleep $1" >&2; }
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
                probes = min(ready, 25)
                self.assertEqual(result.returncode, expected, result.stderr)
                self.assertEqual(result.stderr.count("probe"), probes)
                self.assertEqual(result.stderr.count("sleep 5"), probes - 1)

    def test_unready_api_skips_deployment_probe(self):
        for ready, expected in ((20, 0), (26, 1)):
            with self.subTest(ready=ready):
                result = self.run_shell("""
sleep() { :; }
attempts=0
kube() {
  case "$*" in
    "get --raw=/readyz --request-timeout=5s")
      echo readyz >&2
      attempts=$((attempts+1))
      (( attempts >= %s )) ;;
    "get deployment/nico-pxe -n nico-system --request-timeout=5s")
      echo deployment >&2 ;;
    *) exit 2 ;;
  esac
}
wait_for_pxe_api kube
""" % ready)
                self.assertEqual(result.returncode, expected, result.stderr)
                self.assertEqual(result.stderr.count("readyz"), min(ready, 25))
                self.assertEqual(result.stderr.count("deployment"), 1 if expected == 0 else 0)
                if expected:
                    self.assertIn("Kubernetes API did not become ready", result.stderr)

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

    def test_snapshot_timeouts_preserve_exit_status_and_match_stage(self):
        for stage, count in (("pxe", 3), ("bfb", 2), ("", 0)):
            with self.subTest(stage=stage):
                result = self.run_shell("""
timeout() {
  if [[ "$*" == "--kill-after=5s 15s /snap/bin/microk8s kubectl --request-timeout=10s "* ]]; then
    echo "bounded snapshot" >&2
  fi
  return 124
}
pxe_artifact_image=test
dpu_bfb_name=selected
diagnostic_stage=%s
trap record_finalization_failure EXIT
exit 42
""" % stage)
                self.assertEqual(result.returncode, 42, result.stderr)
                self.assertEqual(result.stderr.count("bounded snapshot"), count)
                self.assertEqual("could not inspect PXE endpoints" in result.stderr, stage == "pxe")
                self.assertEqual("could not inspect BFB controller events" in result.stderr, stage == "bfb")
                self.assertIn("registration snapshot is incomplete", result.stderr)
