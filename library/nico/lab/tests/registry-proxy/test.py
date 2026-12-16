#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: MIT
"""Check the NICo chart endpoint before building either lab image."""
import os
from pathlib import Path
import subprocess
import unittest

import yaml

NICO = Path(__file__).resolve().parents[3]


class RegistryProxyTest(unittest.TestCase):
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
                    env=dict(os.environ, NICO_DHCP_IMAGE=image, TLS_SHA256=digest))
                deployment = yaml.safe_load(rendered)
                self.assertEqual(service['metadata']['namespace'], deployment['metadata']['namespace'])
                template = deployment['spec']['template']
                self.assertEqual(service['spec']['selector'], template['metadata']['labels'])
                self.assertIn(digest, template['metadata']['annotations'].values())
                pod = template['spec']
                self.assertFalse(pod.get('hostNetwork', False))
                proxy, = pod['containers']
                self.assertEqual(proxy['image'], image)
                self.assertEqual(proxy['ports'][0]['name'], port['targetPort'])
                self.assertEqual(proxy['args'][0], ':' + str(proxy['ports'][0]['containerPort']))
                self.assertEqual(proxy['readinessProbe']['httpGet']['scheme'], 'HTTPS')
                self.assertEqual(proxy['readinessProbe']['httpGet']['path'], '/v2/')
                self.assertEqual(next(v['secret']['secretName'] for v in pod['volumes']
                                      if 'secret' in v), service['metadata']['name'])
                build = (root / 'provision.sh').read_text()
                self.assertIn('kubectl apply -f /usr/share/nico-local/k8s/registry-service.yaml', build)
                self.assertNotIn('nico-local-dpf-registry-proxy.service', build)
                launch = (root / 'provision-lab.sh').read_text()
                self.assertLess(launch.index('registry-service.yaml'), launch.index('create secret tls'))
                self.assertLess(launch.index('kube rollout status'), launch.index('--cacert'))
                self.assertLess(launch.index('--cacert'), launch.index('configure-dpf-endpoints'))


if __name__ == '__main__':
    unittest.main()
