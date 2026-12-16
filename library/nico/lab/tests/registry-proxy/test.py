#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: MIT
"""Check the NICo chart endpoint before building either lab image."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

import yaml

NICO = Path(__file__).resolve().parents[3]


class RegistryProxyTest(unittest.TestCase):
    def test_certificate_identity(self):
        for name in ('lab', 'lab-arm64'):
            helper = NICO / name / 'build/prepare-registry-tls.sh'
            for host, flag in [('192.168.49.250', '-verify_ip'),
                               ('192.0.2.25', '-verify_ip'),
                               ('charts.example.test', '-verify_hostname')]:
                with self.subTest(name=name, host=host), tempfile.TemporaryDirectory() as tmp:
                    cert = Path(tmp) / 'registry.crt'
                    subprocess.run(['sh', helper, host, tmp], check=True, capture_output=True)
                    subprocess.run(['openssl', 'verify', '-CAfile', cert, flag, host, cert],
                                   check=True, capture_output=True)
                    self.assertEqual((Path(tmp) / 'registry.key').stat().st_mode & 0o777, 0o600)

    def test_renewal_retries_failed_rollout_without_reenrollment(self):
        for name in ('lab', 'lab-arm64'):
            with self.subTest(name=name), tempfile.TemporaryDirectory() as tmp:
                work = Path(tmp)
                root = NICO / name / 'build'
                marker = work / 'enrolled'
                marker.touch()
                env_file = work / 'environment'
                env_file.write_text('NICO_DPF_HELM_REPOSITORY=oci://charts.example.test:32443/nico\n')
                tls = work / 'tls'
                tls.mkdir()
                cert = tls / 'registry.crt'
                subprocess.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes',
                                '-days', '1', '-subj', '/CN=old', '-out', cert,
                                '-keyout', work / 'old.key'], check=True, capture_output=True)
                original = cert.read_bytes()
                kube = work / 'kubectl'
                kube.write_text("""#!/bin/sh
set -eu
echo "$*" >> "$LOG"
case " $* " in
  *" get service registry "*) echo 10.0.0.42 ;;
  *" get deployment nico-dhcp "*) echo example.test/dhcp:local ;;
  *" apply -f - "*|*" apply --server-side -f - "*) cat >/dev/null ;;
  *" rollout status deployment dpuservice-controller-manager "*) exit "$FAIL" ;;
  *" apply -f "*|*" create secret tls "*|*" create configmap "*|*" rollout status "*|*" patch deployment "*) ;;
  *) exit 42 ;;
esac
""")
                kube.chmod(0o755)
                curl = work / 'curl'
                curl.write_text("""#!/bin/sh
set -eu
while [ "$1" != --cacert ]; do shift; done
test "$3" = https://charts.example.test:32443/v2/
openssl verify -CAfile "$2" -verify_hostname charts.example.test "$2"
""")
                curl.chmod(0o755)
                log = work / 'log'
                env = dict(os.environ, PATH=tmp + os.pathsep + os.environ['PATH'],
                           NICO_LOCAL_KUBECTL_BIN=str(kube), NICO_LOCAL_ASSETS=str(root),
                           NICO_LOCAL_REGISTRY_TLS_DIR=str(tls), LOG=str(log),
                           NICO_LOCAL_PROVISIONED_MARKER=str(marker),
                           VM_NICO_ENVIRONMENT_FILE=str(env_file),
                           NICO_LOCAL_PREPARE_TLS_COMMAND=str(root / 'prepare-registry-tls.sh'),
                           NICO_LOCAL_RENDER_COMMAND=str(root / 'render-template.py'))
                cmd = ['bash', root / 'provision-lab.sh', '--renew-registry-tls']
                failed = subprocess.run(cmd, env=dict(env, FAIL='9'), capture_output=True, timeout=15)
                self.assertEqual(failed.returncode, 9, failed.stderr)
                self.assertEqual(cert.read_bytes(), original)
                self.assertEqual(list(tls.iterdir()), [cert])
                subprocess.run(cmd, env=dict(env, FAIL='0'), check=True, capture_output=True, timeout=15)
                self.assertNotEqual(cert.read_bytes(), original)
                self.assertEqual(list(tls.iterdir()), [cert])
                calls = log.read_text()
                self.assertIn('create secret tls', calls)
                self.assertIn('create configmap', calls)
                self.assertNotIn('dpuservicetemplate', calls)
                subprocess.run(cmd, env=dict(env, FAIL='9'), check=True, capture_output=True, timeout=15)
                self.assertEqual(log.read_text(), calls)

    def test_management_service_and_workload(self):
        for name in ('lab', 'lab-arm64'):
            with self.subTest(name=name):
                root = NICO / name / 'build'
                service = yaml.safe_load((root / 'k8s/registry-service.yaml').read_text())
                self.assertEqual(service['spec']['type'], 'NodePort')
                port, = service['spec']['ports']
                self.assertEqual(port['nodePort'], 32443)
                image = 'localhost:32000/nico/fixture:local'
                digest = 'a' * 64
                rendered = subprocess.check_output(
                    ['python3', root / 'render-template.py', root / 'k8s/registry-proxy.yaml'],
                    env=dict(os.environ, NICO_DHCP_IMAGE=image, TLS_SHA256=digest, REGISTRY_IP="10.0.0.42"))
                deployment = yaml.safe_load(rendered)
                self.assertEqual(service['metadata']['namespace'], deployment['metadata']['namespace'])
                template = deployment['spec']['template']
                self.assertEqual(service['spec']['selector'], template['metadata']['labels'])
                self.assertEqual(template['metadata']['annotations']['nico-local.nvidia.com/tls-sha256'], digest)
                pod = template['spec']
                self.assertFalse(pod.get('hostNetwork', False))
                proxy, = pod['containers']
                self.assertEqual(proxy['image'], image)
                self.assertEqual(proxy['args'][1], 'http://10.0.0.42:5000')
                self.assertTrue({'cpu', 'memory'} <= proxy['resources']['requests'].keys())
                self.assertEqual(proxy['ports'][0]['name'], port['targetPort'])
                self.assertEqual(proxy['args'][0], ':' + str(proxy['ports'][0]['containerPort']))
                self.assertEqual(proxy['readinessProbe']['httpGet']['scheme'], 'HTTPS')
                self.assertEqual(proxy['readinessProbe']['httpGet']['path'], '/v2/')
                self.assertEqual(next(v['secret']['secretName'] for v in pod['volumes']
                                      if 'secret' in v), service['metadata']['name'])
                build = (root / 'provision.sh').read_text()
                self.assertIn('kubectl apply -f /usr/share/nico-local/k8s/registry-service.yaml', build)
                self.assertNotIn('nico-local-dpf-registry-proxy.service', build)
                self.assertIn('systemctl enable nico-registry-renew.timer', build)
                self.assertIn('ExecStart=/usr/share/nico-local/provision-lab.sh --renew-registry-tls', build)
                launch = (root / 'provision-lab.sh').read_text()
                self.assertLess(launch.index('registry-service.yaml'), launch.index('create secret tls'))
                self.assertLess(launch.index('kube rollout status'), launch.index('--cacert'))
                self.assertLess(launch.index('--cacert'), launch.index('configure-dpf-endpoints'))


if __name__ == '__main__':
    unittest.main()
