#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Host-safe regression for admission readiness before immutable replacement."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

NICO = Path(__file__).resolve().parents[3]
KUBECTL = r'''#!/usr/bin/env python3
import json, os, pathlib, sys
root = pathlib.Path(os.environ['FIXTURE'])
args = sys.argv[3:]
state = root / 'flavors.json'
operations = root / 'operations.jsonl'
def record(operation):
    with operations.open('a') as stream:
        stream.write(json.dumps(operation) + '\n')
if args[0] == 'get':
    if args[1] == 'dpuflavors':
        print(state.read_text())
    elif args[1] in ('dpus', 'dpusets', 'dpudeployments'):
        print('{"items":[]}')
    else:
        sys.exit('unexpected read: ' + repr(args))
elif args[:2] == ['delete', 'dpuflavor']:
    assert '--dry-run=server' in args and '--wait=false' in args, args
    timeout = next(arg for arg in args if arg.startswith('--request-timeout='))
    assert 0 < int(timeout.split('=')[1][:-1]) <= 15, args
    count_file = root / 'probes'
    count = int(count_file.read_text()) + 1 if count_file.exists() else 1
    count_file.write_text(str(count))
    record({'probe': count})
    mode = os.environ['ADMISSION_MODE']
    if mode == 'denied':
        sys.exit('admission webhook "vdpuflavor.kb.io" denied the request: flavor is in use')
    if mode == 'timeout' or count < 3:
        sys.exit('failed calling webhook "vdpuflavor.kb.io": dial tcp 10.0.0.1:443: connect: connection refused')
    (root / 'admission-ready').touch()
    print('dpuflavor "native" deleted (server dry run)')
elif args[0] == 'replace':
    assert '--force' in args
    record({'replace': True})
    if not (root / 'admission-ready').exists():
        sys.exit('mutation attempted before the admission webhook was ready')
    item = json.load(sys.stdin)
    state.write_text(json.dumps({'items': [item]}))
else:
    sys.exit('unexpected operation: ' + repr(args))
'''


class FlavorAdmissionTest(unittest.TestCase):
    def run_configuration(self, architecture, mode, configured=False):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            native = {
                'dpuMode': 'zero-trust',
                'nvconfig': [{'parameters': ['HIDE_PORT2_PF=True']}],
                'configFiles': [],
                'ovs': {'rawConfigScript': 'virtual platform'},
            }
            original = json.loads(json.dumps(native))
            if not configured:
                original['ovs']['rawConfigScript'] = 'physical platform'
            item = {
                'apiVersion': 'provisioning.dpu.nvidia.com/v1alpha1',
                'kind': 'DPUFlavor',
                'metadata': {'name': 'native', 'namespace': 'dpf-operator-system'},
                'spec': original,
            }
            (root / 'flavors.json').write_text(json.dumps({'items': [item]}))
            (root / 'native.json').write_text(json.dumps(native))
            kubectl = root / 'kubectl'
            kubectl.write_text(KUBECTL)
            kubectl.chmod(0o755)
            # Transient-success tests need no wall-clock sleep. The deadline
            # case uses real sleep so it verifies the bounded failure path.
            sleep = root / 'sleep'
            sleep.write_text('#!/bin/sh\n[ "$ADMISSION_MODE" != timeout ] || exec /bin/sleep "$@"\n')
            sleep.chmod(0o755)
            environment = dict(
                os.environ, FIXTURE=str(root), ADMISSION_MODE=mode,
                PATH=str(root) + os.pathsep + os.environ['PATH'],
                NICO_LOCAL_KUBECTL_BIN=str(kubectl),
                NICO_LOCAL_NATIVE_DOCA_SPEC=str(root / 'native.json'),
                NICO_LOCAL_DPF_WEBHOOK_WAIT_SECONDS='1' if mode == 'timeout' else '30',
            )
            command = NICO / architecture / 'build/configure-static-dpf.sh'
            result = subprocess.run(['bash', str(command)], env=environment,
                                    text=True, capture_output=True, timeout=10)
            log = root / 'operations.jsonl'
            operations = [json.loads(line) for line in log.read_text().splitlines()] if log.exists() else []
            final = json.loads((root / 'flavors.json').read_text())['items'][0]['spec']
            return result, operations, final, native, original

    def test_waits_for_live_admission_before_replacement(self):
        for architecture in ('lab', 'lab-arm64'):
            with self.subTest(architecture=architecture):
                result, operations, final, native, _ = self.run_configuration(architecture, 'transient')
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(operations, [{'probe': 1}, {'probe': 2}, {'probe': 3}, {'replace': True}])
                self.assertEqual(final, native)

    def test_rejection_is_terminal_and_preserves_flavor(self):
        for architecture in ('lab', 'lab-arm64'):
            with self.subTest(architecture=architecture):
                result, operations, final, _, original = self.run_configuration(architecture, 'denied')
                self.assertNotEqual(result.returncode, 0)
                self.assertIn('flavor is in use', result.stderr)
                self.assertEqual(operations, [{'probe': 1}])
                self.assertEqual(final, original)

    def test_unavailable_webhook_times_out_without_mutation(self):
        for architecture in ('lab', 'lab-arm64'):
            with self.subTest(architecture=architecture):
                result, operations, final, _, original = self.run_configuration(architecture, 'timeout')
                self.assertNotEqual(result.returncode, 0)
                self.assertIn('did not become ready', result.stderr)
                self.assertIn('connection refused', result.stderr)
                self.assertTrue(operations)
                self.assertTrue(all('probe' in operation for operation in operations))
                self.assertEqual(final, original)

    def test_configured_flavor_needs_no_admission_or_mutation(self):
        for architecture in ('lab', 'lab-arm64'):
            with self.subTest(architecture=architecture):
                result, operations, final, native, _ = self.run_configuration(architecture, 'denied', configured=True)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(operations, [])
                self.assertEqual(final, native)


class SupplementalPolicy(unittest.TestCase):
    def configure(self, arch, rate='10000', extra=''):
        import shutil
        import tomllib
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            shutil.copytree(NICO / arch / 'build/hbn', root / 'hbn')
            (root / 'hbn/ip2me-pps').write_text(rate)
            site = ('[dpf.services.doca_hbn]\nhelm_repo_url="repo"\nhelm_chart="chart"\n'
                    'helm_version="1"\n[dpf.services.dpu_agent.extra_helm_values]\n'
                    'certsDir="/opt/forge"\n' + extra)
            cm = {'kind': 'ConfigMap', 'data': {name + '-site-config.toml': site
                                               for name in ('nico-api', 'carbide-api')}}
            (root / 'site').write_text(json.dumps(cm))
            for name, body in [('ip', 'exit 99'), ('host', """
case "$4" in
  get) test "$5" = configmap; cat site ;;
  replace) cat >site ;;
  *) exit 1 ;;
esac"""), ('tenant', """
test "$1" = --request-timeout=15s
shift
case "$1 $2" in
  'get namespace') echo namespace/dpf-operator-system ;;
  'create configmap')
    test "$3" = nico-local-hbn-policy && test "$5" = dpf-operator-system || exit 1
    echo "${6#--from-literal=supplemental.json=}" ;;
  'apply -f') cat >policy ;;
  *) exit 1 ;;
esac""")]:
                script = root / name
                script.write_text('#!/bin/sh\nset -eu\n' + body)
                script.chmod(0o755)
            env = dict(os.environ, PATH=str(root) + os.pathsep + os.environ['PATH'],
                       NICO_DPF_DPU_INTERFACE='test-oob', NICO_DPF_K8S_API_VIP='192.0.2.10',
                       NICO_LOCAL_DHCP_BMC_ADDRESS='192.0.2.20/24',
                       NICO_LOCAL_KUBECTL_BIN=str(root / 'host'),
                       NICO_LOCAL_DPU_KUBECTL_BIN=str(root / 'tenant'))
            command = ['bash', 'hbn/configure-site.sh']
            if not extra and rate != '50001':
                build = subprocess.run(command + ['--image-build'], cwd=root,
                                       env=dict(env, NICO_LOCAL_DPU_KUBECTL_BIN='/bin/false'),
                                       text=True, capture_output=True, timeout=5)
                self.assertEqual(build.returncode, 0, build.stderr)
                self.assertFalse((root / 'policy').exists())
                self.assertNotIn('supplementalNetworkConfig', (root / 'site').read_text())
            for _ in range(2):
                result = subprocess.run(command, cwd=root, env=env,
                                        text=True, capture_output=True, timeout=10)
                if extra or rate == '50001':
                    self.assertNotEqual(result.returncode, 0)
                    self.assertFalse((root / 'policy').exists())
                    self.assertEqual(json.loads((root / 'site').read_text()), cm)
                    return
                self.assertEqual(result.returncode, 0, result.stderr)
                subprocess.run(['bash', 'hbn/publish-policy.sh'], cwd=root, env=env,
                               check=True, capture_output=True, timeout=10)
                self.assertEqual(json.loads((root / 'policy').read_text()),
                                 {'system': {'control-plane': {'policer': {'ip2me': {'rate': int(rate)}}}}})
                for text in json.loads((root / 'site').read_text())['data'].values():
                    values = tomllib.loads(text)['dpf']['services']['dpu_agent']['extra_helm_values']
                    self.assertEqual(values, {'certsDir': '/opt/forge', 'supplementalNetworkConfig':
                                              {'name': 'nico-local-hbn-policy'}})

    def test_first_boot_oob_before_policy(self):
        for arch in ('lab', 'lab-arm64'):
            for interface, vip, expected in [
                ('test-oob', '192.0.2.10', ['address replace 192.0.2.10/24 dev test-oob', 'publish']),
                ('', '', []),
                ('test-oob', '198.51.100.10', None),
            ]:
                with self.subTest(arch=arch, vip=vip), tempfile.TemporaryDirectory() as tmp:
                    root = Path(tmp)
                    boot = (NICO / arch / 'build/first-boot.sh').read_text()
                    (root / 'boot').write_text(boot.replace('/usr/share/nico-local/hbn/publish-policy.sh',
                                                            './publish'))
                    for name, command in [('noop', ':'), ('ip', 'echo "$*" >>calls'),
                                          ('refresh', 'echo refresh >>calls'), ('vault', 'echo vault >>calls'),
                                          ('publish', 'echo publish >>calls'), ('prepare', 'echo prepare >>calls')]:
                        path = root / name
                        path.write_text('#!/bin/sh\n' + command + '\n')
                        path.chmod(0o755)
                    env = dict(PATH=tmp + os.pathsep + os.environ['PATH'], VM_NICO_ENVIRONMENT_FILE='/dev/null',
                               VM_NICO_READY_FILE='ready', VM_NICO_SERIAL_DEVICE='serial',
                               VM_NICO_NETWORK_DIAGNOSTICS_COMMAND='./noop', VM_NICO_SYSTEMCTL_COMMAND='./vault',
                               VM_NICO_REFRESH_CERTIFICATES_COMMAND='./refresh',
                               NICO_LOCAL_PREPARE_CONTROL_PLANE_COMMAND='./prepare',
                               NICO_DPF_DPU_INTERFACE=interface, NICO_DPF_K8S_API_VIP=vip,
                               NICO_LOCAL_DHCP_BMC_ADDRESS='192.0.2.20/24')
                    for step in ('CONFIGURE_RUNTIME', 'DEPS_FIRST_BOOT', 'CONFIGURE_TOPOLOGY'):
                        env[f'VM_NICO_{step}_COMMAND'] = './noop'
                    for step in ('CONFIGURE_DPF_BFB', 'CONFIGURE_HBN_CHART', 'CONFIGURE_OVS_CNI',
                                 'START_SITE_AGENT', 'PROVISION_LAB', 'CHECK_PUBLISHED_SERVICES'):
                        env[f'NICO_LOCAL_{step}_COMMAND'] = './noop'
                    result = subprocess.run(['sh', 'boot'], cwd=root, env=env, timeout=5,
                                            text=True, capture_output=True)
                    calls = (root / 'calls').read_text().splitlines()
                    if expected is None:
                        self.assertNotEqual(result.returncode, 0)
                        self.assertIn('outside the lab OOB network', result.stderr)
                        self.assertEqual(calls, ['refresh', 'vault'])
                        self.assertFalse((root / 'ready').exists())
                    else:
                        self.assertEqual(result.returncode, 0, result.stderr)
                        self.assertEqual(calls, ['refresh', 'vault', *expected, 'prepare'])
                        self.assertTrue((root / 'ready').exists())

    def test_unresponsive_dpu_api_stops_policy_publication(self):
        for arch in ('lab', 'lab-arm64'):
            with self.subTest(arch=arch), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                script = (NICO / arch / 'build/hbn/publish-policy.sh').read_text()
                (root / 'publish-policy.sh').write_text(script.replace('SECONDS + 300', 'SECONDS + 1'))
                (root / 'ip2me-pps').write_text('10000')
                for name, body in [('ip', 'exit 0'), ('tenant', 'echo "$*" >>calls; exec sleep 4')]:
                    executable = root / name
                    executable.write_text('#!/bin/sh\n' + body)
                    executable.chmod(0o755)
                env = dict(os.environ, PATH=tmp + os.pathsep + os.environ['PATH'],
                           NICO_DPF_DPU_INTERFACE='test-oob', NICO_DPF_K8S_API_VIP='192.0.2.10',
                           NICO_LOCAL_DHCP_BMC_ADDRESS='192.0.2.20/24',
                           NICO_LOCAL_DPU_KUBECTL_BIN=str(root / 'tenant'))
                result = subprocess.run(['bash', 'publish-policy.sh'], cwd=root, env=env,
                                        text=True, capture_output=True, timeout=3)
                self.assertEqual(result.returncode, 1)
                self.assertEqual(result.stderr, 'Timed out waiting for the DPU cluster API before publishing '
                                 'nico-local-hbn-policy in namespace dpf-operator-system.\n')
                self.assertEqual((root / 'calls').read_text().splitlines(), [
                    '--request-timeout=15s get namespace dpf-operator-system --ignore-not-found -o name'])

    def test_incompatible_agent_config(self):
        base = ('[dpf.services.doca_hbn]\nhelm_repo_url="repo"\nhelm_chart="chart"\n'
                'helm_version="1"\ncredential="private-value"\n')
        cases = [
            ('', 'expected a dpf.services.dpu_agent table'),
            ('[dpf.services.dpu_agent]\nextra_helm_values = { key = "private-value" }\n',
             'use a standard [dpf.services.dpu_agent.extra_helm_values] table instead of an inline table'),
            ('[dpf.services.dpu_agent]\nextra_helm_values = "private-value"\n',
             'expected dpf.services.dpu_agent.extra_helm_values to be a table'),
        ]
        for arch in ('lab', 'lab-arm64'):
            for agent, reason in cases:
                with self.subTest(arch=arch, reason=reason):
                    cm = {'kind': 'ConfigMap', 'data': {'nico-api-site-config.toml': base + agent}}
                    result = subprocess.run(
                        ['python3', NICO / arch / 'build/hbn/select-chart.py', '--policy-configmap', 'policy'],
                        input=json.dumps(cm), text=True, capture_output=True, timeout=5)
                    self.assertEqual(result.returncode, 1)
                    self.assertEqual(result.stdout, '')
                    self.assertEqual(result.stderr, f'Cannot configure HBN IP2ME policy: {reason}.\n')

    def test_agent_policy(self):
        for arch in ('lab', 'lab-arm64'):
            self.configure(arch)
            self.configure(arch, '12000')
            self.configure(arch, '50001')
            self.configure(arch, extra='supplementalNetworkConfig = {name="other"}\n')


if __name__ == '__main__':
    unittest.main()
