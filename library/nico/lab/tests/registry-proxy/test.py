#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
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
        self.check_renewal(expired=False)

    def test_renewal_replaces_expired_pending_certificate(self):
        self.check_renewal(expired=True)

    def check_renewal(self, expired):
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
                                '-addext', 'subjectAltName=DNS:charts.example.test',
                                '-keyout', work / 'old.key'], check=True, capture_output=True)
                original = cert.read_bytes()
                kube = work / 'kubectl'
                kube.write_text("""#!/bin/sh
set -eu
echo "$*" >> "$LOG"
case " $* " in
  *" get service registry "*) echo 10.0.0.42 ;;
  *" get deployment nico-dhcp "*) echo example.test/dhcp:local ;;
  *" get secret "*) base64 < "$STATE/secret" ;;
  *" create configmap "*)
    for arg do
      case "$arg" in --from-file=*) cat "${arg#*=ca-certificates.crt=}" ;; esac
    done ;;
  *" create secret tls "*)
    for arg do
      case "$arg" in --cert=*) cat "${arg#--cert=}" ;; esac
    done ;;
  *" apply --server-side -f - "*)
    if [ "$FAIL" = secret ]; then cat >/dev/null; exit 9; fi
    cat > "$STATE/secret" ;;
  *" apply -f - "*) cat > "$STATE/applied" ;;
  *" rollout status deployment dpuservice-controller-manager "*)
    if grep -qF -f "$STATE/old-line" "$STATE/applied"; then phase=stage; else phase=prune; fi
    [ "$FAIL" != "$phase" ] || exit 9
    cp "$STATE/applied" "$STATE/trusted" ;;
  *" rollout status deployment/nico-local-dpf-registry-proxy "*)
    [ "$FAIL" != proxy ] || exit 9 ;;
  *" apply -f "*|*" patch deployment "*) ;;
  *) exit 42 ;;
esac
""")
                kube.chmod(0o755)
                curl = work / 'curl'
                curl.write_text("""#!/bin/sh
set -eu
while [ "$1" != --cacert ]; do shift; done
test "$3" = https://charts.example.test:32443/v2/
cmp "$2" "$STATE/secret"
echo readiness >> "$LOG"
[ "$FAIL" != readiness ] || exit 1
openssl verify -CAfile "$2" -verify_hostname charts.example.test "$2"
""")
                curl.chmod(0o755)
                sleep = work / 'sleep'
                sleep.write_text('#!/bin/sh\nexit 0\n')
                sleep.chmod(0o755)
                log = work / 'log'
                env = dict(os.environ, PATH=tmp + os.pathsep + os.environ['PATH'], STATE=tmp,
                           NICO_LOCAL_KUBECTL_BIN=str(kube), NICO_LOCAL_ASSETS=str(root),
                           NICO_LOCAL_REGISTRY_TLS_DIR=str(tls), LOG=str(log),
                           NICO_LOCAL_PROVISIONED_MARKER=str(marker),
                           VM_NICO_ENVIRONMENT_FILE=str(env_file),
                           NICO_LOCAL_PREPARE_TLS_COMMAND=str(root / 'prepare-registry-tls.sh'),
                           NICO_LOCAL_RENDER_COMMAND=str(root / 'render-template.py'))
                cmd = ['bash', root / 'provision-lab.sh', '--renew-registry-tls']
                secret = work / 'secret'
                trusted = work / 'trusted'
                secret.write_bytes(original)
                trusted.write_bytes(original)
                (work / 'old-line').write_bytes(original.splitlines()[2] + b'\n')

                def run(phase, expected=9):
                    log.write_text('')
                    result = subprocess.run(cmd, env=dict(env, FAIL=phase),
                                            capture_output=True, timeout=15)
                    self.assertEqual(result.returncode, expected, result.stderr)
                    expected_files = [cert]
                    if phase in ('secret', 'proxy', 'readiness', 'prune'):
                        expected_files.append(tls / 'next.crt')
                        if expired:
                            expected_files.append(tls / 'previous.crt')
                    self.assertCountEqual(tls.iterdir(), expected_files)
                    calls = log.read_text()
                    self.assertNotIn('dpuservicetemplate', calls)
                    return calls

                if expired:
                    # The Secret changed, then the lab stayed offline for 30 days.
                    stale = tls / 'next.crt'
                    # OpenSSL 3.6 rejects negative -days. Use a fixed past validity
                    # interval with the same key and subject on both OpenSSL versions.
                    (work / 'index').touch()
                    (work / 'ca.cnf').write_text("""[ca]
default_ca = fixture
[fixture]
database = index
serial = serial
new_certs_dir = .
default_md = sha256
policy = subject
copy_extensions = copy
[subject]
commonName = supplied
""")
                    subprocess.run(['openssl', 'req', '-new', '-key', 'old.key', '-subj', '/CN=old',
                                    '-addext', 'subjectAltName=DNS:charts.example.test',
                                    '-out', 'old.csr'],
                                   cwd=work, check=True, capture_output=True)
                    subprocess.run(['openssl', 'ca', '-config', 'ca.cnf', '-batch', '-notext',
                                    '-selfsign', '-keyfile', 'old.key', '-rand_serial',
                                    '-startdate', '200101000000Z', '-enddate', '200102000000Z',
                                    '-in', 'old.csr', '-out', stale],
                                   cwd=work, check=True, capture_output=True)
                    expiry = subprocess.run(['openssl', 'x509', '-in', stale, '-checkend', '0',
                                             '-noout'], capture_output=True)
                    self.assertEqual(expiry.returncode, 1, expiry.stderr)
                    stale_bytes = stale.read_bytes()
                    secret.write_bytes(stale_bytes)
                    calls = run('secret')
                    self.assertEqual(secret.read_bytes(), stale_bytes)
                    self.assertIn(stale_bytes, trusted.read_bytes())
                    self.assertIn(original, trusted.read_bytes())
                    calls = run('proxy')
                    fresh = secret.read_bytes()
                    self.assertNotEqual(fresh, stale_bytes)
                    for pem in (original, stale_bytes, fresh):
                        self.assertIn(pem, trusted.read_bytes())
                    calls = run('readiness', 1)
                    self.assertNotIn('create secret tls', calls)
                    self.assertIn(stale_bytes, trusted.read_bytes())
                    calls = run('success', 0)
                    self.assertNotIn('create secret tls', calls)
                    self.assertEqual(cert.read_bytes(), fresh)
                    self.assertIn(fresh, trusted.read_bytes())
                    self.assertNotIn(stale_bytes, trusted.read_bytes())
                    self.assertNotIn(original, trusted.read_bytes())
                    continue

                # A failed trust rollout must not switch the proxy.
                calls = run('stage')
                self.assertNotIn('create secret tls', calls)
                self.assertEqual(secret.read_bytes(), original)
                self.assertEqual(cert.read_bytes(), original)

                # A failed Secret write leaves the active certificate unchanged.
                run('secret')
                self.assertEqual(secret.read_bytes(), original)
                self.assertIn(original, trusted.read_bytes())
                unused = (tls / 'next.crt').read_bytes()

                # A partial proxy rollout may serve either certificate.
                calls = run('proxy')
                self.assertLess(calls.index('rollout status deployment dpuservice-controller'),
                                calls.index('create secret tls'))
                pending = secret.read_bytes()
                self.assertNotEqual(pending, original)
                self.assertNotEqual(pending, unused)
                self.assertIn(original, trusted.read_bytes())
                self.assertIn(pending, trusted.read_bytes())
                self.assertNotIn('readiness', calls)

                # Retry the same certificate and keep the old local marker
                # until the final controller rollout succeeds.
                calls = run('readiness', 1)
                self.assertEqual(calls.count('create configmap'), 1)
                self.assertIn(original, trusted.read_bytes())
                self.assertIn(pending, trusted.read_bytes())
                calls = run('prune')
                self.assertNotIn('create secret tls', calls)
                self.assertLess(calls.index('readiness'), calls.rindex('create configmap'))
                self.assertEqual(cert.read_bytes(), original)
                self.assertIn(pending, trusted.read_bytes())
                self.assertIn(original, trusted.read_bytes())
                calls = run('success', 0)
                self.assertEqual(cert.read_bytes(), pending)
                self.assertIn(pending, trusted.read_bytes())
                self.assertNotIn(original, trusted.read_bytes())
                self.assertEqual(run('stage', 0), '')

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
                self.assertLess(launch.index('configure-dpf-endpoints'),
                                launch.index('rollout_controller_trust "$pending/registry.crt"'))


if __name__ == '__main__':
    unittest.main()
