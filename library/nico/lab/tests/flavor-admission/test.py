#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: MIT
"""Host-safe regression for admission readiness before immutable replacement."""
import json
import os
from pathlib import Path
import re
import shlex
import shutil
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
    elif args[1] == 'deployment/nico-api':
        print('{"spec":{"replicas":1,"selector":{"matchLabels":{"app":"nico-api"}}}}')
    elif args[1] in ('dpus', 'dpusets', 'dpudeployments', 'dpus,dpudevices,dpunodes', 'pods'):
        print('{"items":[]}')
    else:
        sys.exit('unexpected read: ' + repr(args))
elif args[0] in ('scale', 'rollout') or args[:2] == ['delete', 'pods']:
    record({'api': args[0]})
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
    assert 'desired' not in item
    state.write_text(json.dumps({'items': [item]}))
else:
    sys.exit('unexpected operation: ' + repr(args))
'''


class FlavorAdmissionTest(unittest.TestCase):
    def run_configuration(self, architecture, mode, configured=False, rate='', existing=None, authorize=False):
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
            if existing is not None:
                original = existing
            if authorize:
                native['bfcfgParameters'] = ['SSH_PUBLIC_KEY=fixture']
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
                os.environ, FIXTURE=str(root), ADMISSION_MODE=mode, NICO_LOCAL_IP2ME_PPS=rate,
                PATH=str(root) + os.pathsep + os.environ['PATH'],
                NICO_LOCAL_KUBECTL_BIN=str(kubectl),
                NICO_LOCAL_NATIVE_DOCA_SPEC=str(root / 'native.json'),
                NICO_LOCAL_DPF_WEBHOOK_WAIT_SECONDS='1' if mode == 'timeout' else '30',
            )
            command = NICO / architecture / 'build/configure-static-dpf.sh'
            args = ['bash', str(command)]
            if authorize:
                args.append('--image-build')
                if not rate:
                    del environment['NICO_LOCAL_IP2ME_PPS']
            result = subprocess.run(args, env=environment,
                                    text=True, capture_output=True, timeout=10)
            log = root / 'operations.jsonl'
            operations = [json.loads(line) for line in log.read_text().splitlines()] if log.exists() else []
            final = json.loads((root / 'flavors.json').read_text())['items'][0]['spec']
            return result, operations, final, native, original

    @unittest.skipUnless(shutil.which('packer'), 'requires Packer')
    def test_packer_renders_policer_rate(self):
        # Syntax validation alone accepts unknown HCL functions.
        for architecture in ('lab', 'lab-arm64'):
            with self.subTest(architecture=architecture):
                recipe = (NICO / architecture / 'build/Image.pkr.hcl').read_text()
                expression, = re.findall(r'^ +content += (.*var\.nico_hbn_ip2me_pps.*)$',
                                         recipe, re.MULTILINE)
                rendered = subprocess.run(
                    ['packer', 'console', '-config-type=hcl2'],
                    input=expression.replace('var.nico_hbn_ip2me_pps', '12000') + '\n',
                    text=True, capture_output=True, timeout=15)
                self.assertEqual(rendered.returncode, 0, rendered.stderr)
                self.assertEqual(rendered.stdout.strip(), '12000')

    def test_hbn_rate_preserves_native_configuration(self):
        for architecture in ('lab', 'lab-arm64'):
            with self.subTest(architecture=architecture):
                result, _, final, native, _ = self.run_configuration(architecture, 'transient', rate='10000')
                self.assertEqual(result.returncode, 0, result.stderr)
                policy = final['configFiles'].pop()
                self.assertEqual(final, native)
                self.assertEqual(policy['path'], '/var/lib/hbn/etc/supervisor/conf.d/nico-local-ip2me.conf')
                self.assertIn('supervisorctl status nvued-startup', policy['raw'])
                self.assertIn('nv set system control-plane policer ip2me rate 10000;', policy['raw'])
                self.assertNotIn('@RATE@', policy['raw'])
                self.assertNotIn('burst', policy['raw'])

    def test_ssh_replacement_preserves_image_policer(self):
        for architecture in ('lab', 'lab-arm64'):
            with self.subTest(architecture=architecture):
                result, _, built, _, _ = self.run_configuration(architecture, 'transient', rate='12000')
                self.assertEqual(result.returncode, 0, result.stderr)
                policy, = built['configFiles']
                built['configFiles'].append({'path': '/obsolete', 'raw': 'old'})
                result, _, updated, native, _ = self.run_configuration(
                    architecture, 'transient', existing=built, authorize=True)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(updated, dict(native, configFiles=[policy]))
                result, operations, _, _, _ = self.run_configuration(
                    architecture, 'denied', existing=updated, authorize=True)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(operations, [])
                result, _, replaced, _, _ = self.run_configuration(
                    architecture, 'transient', existing=updated, authorize=True, rate='15000')
                self.assertEqual(result.returncode, 0, result.stderr)
                override, = replaced['configFiles']
                self.assertIn('ip2me rate 15000;', override['raw'])

    def test_duplicate_policer_rejected_before_ssh_replacement(self):
        result, _, built, _, _ = self.run_configuration('lab', 'transient', rate='12000')
        self.assertEqual(result.returncode, 0, result.stderr)
        built['configFiles'] *= 2
        result, operations, final, _, _ = self.run_configuration(
            'lab', 'transient', existing=built, authorize=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('duplicate HBN ip2me policy', result.stderr)
        self.assertEqual(operations, [])
        self.assertEqual(final, built)

    def test_runtime_skips_active_edits_and_ignores_detached_revisions(self):
        result, _, final, _, _ = self.run_configuration('lab', 'transient', rate='10000')
        self.assertEqual(result.returncode, 0, result.stderr)
        policy = final['configFiles'][-1]['raw']
        command = next(line.removeprefix('command = ') for line in policy.splitlines()
                       if line.startswith('command = '))
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            supervisor = root / 'supervisorctl'
            supervisor.write_text('#!/bin/sh\necho nvued-startup EXITED\nexit 3\n')
            supervisor.chmod(0o755)
            nv = root / 'nv'
            nv.write_text("""#!/bin/sh
case "$1 $2" in
  "config revision") echo "$REVISIONS" ;;
  "show system") echo '{"rate":10000}' ;;
  *) echo "$*" >> "$CALLS" ;;
esac
""")
            nv.chmod(0o755)
            for state in ('detached', 'pending'):
                calls = root / state
                env = dict(os.environ, PATH=directory + os.pathsep + os.environ['PATH'],
                           REVISIONS=json.dumps({'1': {'state': state}}), CALLS=str(calls))
                run = subprocess.run(shlex.split(command), env=env, capture_output=True, timeout=5)
                if state == 'detached':
                    self.assertEqual(run.returncode, 0, run.stderr)
                    self.assertEqual(calls.read_text().splitlines(), [
                        'set system control-plane policer ip2me rate 10000', 'config apply -y'])
                else:
                    self.assertNotEqual(run.returncode, 0)
                    self.assertFalse(calls.exists())

    def test_invalid_hbn_rate_does_not_replace_flavors(self):
        for rate in ('9', '50001', '10000; false'):
            with self.subTest(rate=rate):
                result, operations, final, _, original = self.run_configuration('lab', 'transient', rate=rate)
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual(operations, [])
                self.assertEqual(final, original)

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


if __name__ == '__main__':
    unittest.main()
