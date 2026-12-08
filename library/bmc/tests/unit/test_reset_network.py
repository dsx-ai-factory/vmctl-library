# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Run the factory reset network service against stand-ins for ip and networkctl."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]

# Addresses live in one file per interface; a line marked dynamic is a DHCP lease.
IP = r'''#!/bin/sh
case "$*" in
  "-4 -o address show scope global dynamic")
    for file in "$FAKE"/address.*; do
      [ -e "$file" ] || continue
      name=${file##*.}
      grep dynamic "$file" | while read -r address; do
        echo "2: $name    inet ${address% dynamic} brd 192.0.2.255 scope global dynamic $name"
      done
    done ;;
  "-4 -o address show dev "*" scope global dynamic")
    [ -e "$FAKE/address.$6" ] || exit 0
    grep dynamic "$FAKE/address.$6" | while read -r address; do
      echo "2: $6    inet ${address% dynamic} scope global dynamic $6"
    done ;;
  "link set dev "*)
    [ ! -e "$FAKE/fail-link-$4-$5" ] || exit 1
    echo "ip $*" >>"$CALL_LOG" ;;
  "-4 address flush dev "*" scope global dynamic")
    echo "ip $*" >>"$CALL_LOG"
    grep -v dynamic "$FAKE/address.$5" >"$FAKE/address.$5.kept" || true
    mv "$FAKE/address.$5.kept" "$FAKE/address.$5" ;;
  *) echo "unexpected ip $*" >>"$CALL_LOG"; exit 1 ;;
esac
'''
OTHER = '#!/bin/sh\necho "{name} $*" >>"$CALL_LOG"\n'
NETWORKCTL = '#!/bin/sh\necho "networkctl $*" >>"$CALL_LOG"\n[ ! -e "$FAKE/fail-networkctl" ]\n'
# The outage sleep can stop the service, as a unit stop would.
SLEEP = '#!/bin/sh\necho "sleep $*" >>"$CALL_LOG"\n[ ! -e "$FAKE/stop-during-$1" ] || kill -TERM "$PPID"\n'


class ResetNetworkTests(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.root = Path(self.directory.name)
        (self.root / 'etc/vm').mkdir(parents=True)
        (self.root / 'fake').mkdir()
        (self.root / 'bin').mkdir()
        (self.root / 'etc/vm/bmc-defaults').write_text((ROOT / 'defaults.env').read_text())
        self.environment('BMC_FACTORY_RESET_NETWORK=true\n')
        for name, text in [('ip', IP), ('networkctl', NETWORKCTL), ('sleep', SLEEP)]:
            path = self.root / 'bin' / name
            path.write_text(text)
            path.chmod(0o755)
        self.script = (ROOT / 'reset-network.sh').read_text() \
            .replace('/etc/', str(self.root) + '/etc/') \
            .replace('/var/lib/', str(self.root) + '/state/')

    def environment(self, text):
        (self.root / 'etc/vm/environment').write_text(text)

    def lease(self, interface, *addresses):
        (self.root / 'fake' / f'address.{interface}').write_text(''.join(a + '\n' for a in addresses))

    def save(self, count=None, missing=False):
        path = self.root / 'state/vm-bmc-mock/accounts.json'
        if missing:
            path.unlink(missing_ok=True)
            return
        path.parent.mkdir(parents=True, exist_ok=True)
        state = {'version': 1, 'accounts': [{'username': 'root', 'password': 'test-only-secret'}]}
        if count is not None:
            state['factory_reset_generation'] = count
        path.write_text(json.dumps(state, indent=2))

    def run_once(self, passes='1'):
        return subprocess.run(['sh', '-c', self.script, 'vm-bmc-reset-network', passes], text=True,
                              capture_output=True,
                              env={**os.environ, 'PATH': str(self.root / 'bin') + ':' + os.environ['PATH'],
                                   'CALL_LOG': str(self.root / 'calls'), 'FAKE': str(self.root / 'fake')})

    def calls(self):
        path = self.root / 'calls'
        return path.read_text().splitlines() if path.exists() else []

    def events(self):
        path = self.root / 'state/vm-bmc-reset-network/events.log'
        return path.read_text().splitlines() if path.exists() else []

    def test_off_by_default_and_rejects_other_values(self):
        self.save(3)
        self.environment('')
        result = self.run_once()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.calls(), [])
        self.assertFalse((self.root / 'state/vm-bmc-reset-network').exists())
        self.environment('BMC_FACTORY_RESET_NETWORK=yes\n')
        self.assertEqual(self.run_once().returncode, 2)
        self.environment('BMC_FACTORY_RESET_NETWORK=true\nBMC_FACTORY_RESET_NETWORK_OUTAGE=soon\n')
        self.assertEqual(self.run_once().returncode, 2)
        self.assertEqual(self.calls(), [])

    def test_first_read_records_the_count_without_touching_the_network(self):
        self.save(4)
        self.lease('eth0', '192.0.2.10/24 dynamic')
        result = self.run_once()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.calls(), [])
        self.assertEqual(self.events(), [])
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '4\n')

    def test_a_reset_restarts_each_leased_interface_once(self):
        self.save(0)
        self.lease('eth0', '192.0.2.10/24 dynamic')
        self.lease('eth1', '198.51.100.7/24')
        self.lease('eth2', '203.0.113.9/24 dynamic')
        self.assertEqual(self.run_once().returncode, 0)
        self.save(1)
        result = self.run_once('2')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.calls(), [
            'sleep 3',
            'ip link set dev eth0 down', 'ip -4 address flush dev eth0 scope global dynamic', 'sleep 5',
            'ip link set dev eth0 up', 'networkctl reconfigure eth0',
            'ip link set dev eth2 down', 'ip -4 address flush dev eth2 scope global dynamic', 'sleep 5',
            'ip link set dev eth2 up', 'networkctl reconfigure eth2',
            'sleep 2'])
        events = self.events()
        self.assertEqual(len(events), 2)
        self.assertRegex(events[0], r'^generation=1 seen=\S+ interface=eth0 action=dhcp-restart '
                                    r'before=192\.0\.2\.10/24 down=\S+ up=\S+ after-restart=none$')
        self.assertIn(' interface=eth2 action=dhcp-restart before=203.0.113.9/24 ', events[1])
        # The statically addressed interface keeps its address and is never named.
        self.assertEqual((self.root / 'fake/address.eth1').read_text(), '198.51.100.7/24\n')
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '1\n')

    def test_static_addressing_is_left_alone(self):
        self.save(0)
        self.lease('eth0', '198.51.100.7/24')
        self.assertEqual(self.run_once().returncode, 0)
        self.save(1)
        self.assertEqual(self.run_once().returncode, 0)
        self.assertEqual(self.calls(), [])
        self.assertRegex(self.events()[0], r'^generation=1 seen=\S+ action=none reason=no-dhcp-lease$')

    def test_timings_come_from_the_guest_environment(self):
        self.environment('BMC_FACTORY_RESET_NETWORK=true\nBMC_FACTORY_RESET_NETWORK_GRACE=1\n'
                         'BMC_FACTORY_RESET_NETWORK_OUTAGE=9\n')
        self.save(0)
        self.lease('eth0', '192.0.2.10/24 dynamic')
        self.run_once()
        self.save(2)
        self.assertEqual(self.run_once().returncode, 0)
        self.assertEqual([c for c in self.calls() if c.startswith('sleep')], ['sleep 1', 'sleep 9'])

    def test_only_a_rising_saved_count_is_a_reset(self):
        self.lease('eth0', '192.0.2.10/24 dynamic')
        self.save()  # a state saved before bmc-mock counted resets
        self.assertEqual(self.run_once().returncode, 0)
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '0\n')
        self.save(missing=True)  # an unreadable state is not a reset
        self.run_once()
        self.assertEqual(self.calls(), [])
        self.save(5)
        self.run_once()
        self.assertEqual(len(self.events()), 1)
        self.lease('eth0', '192.0.2.10/24 dynamic')
        calls = len(self.calls())
        self.save(5)
        self.run_once()
        self.save(2)  # the BMC's state was replaced
        self.run_once()
        self.assertEqual(len(self.calls()), calls)
        self.assertEqual(len(self.events()), 1)
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '2\n')

    def test_an_interface_that_cannot_go_down_is_recorded_and_the_rest_restart(self):
        self.save(0)
        self.lease('eth0', '192.0.2.10/24 dynamic')
        self.lease('eth2', '203.0.113.9/24 dynamic')
        (self.root / 'fake/fail-link-eth0-down').touch()
        self.run_once()
        self.save(1)
        result = self.run_once()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertNotIn('ip link set dev eth0 up', self.calls())
        self.assertIn('networkctl reconfigure eth2', self.calls())
        self.assertIn(' interface=eth0 action=failed reason=link-down before=192.0.2.10/24', self.events()[0])
        self.assertEqual(self.pending(), [])

    def test_a_static_address_beside_a_lease_survives_the_restart(self):
        self.save(0)
        self.lease('eth0', '192.0.2.10/24 dynamic', '198.51.100.7/24')
        self.run_once()
        self.save(1)
        self.assertEqual(self.run_once().returncode, 0)
        self.assertEqual((self.root / 'fake/address.eth0').read_text(), '198.51.100.7/24\n')
        self.assertRegex(self.events()[0], r' action=dhcp-restart before=192\.0\.2\.10/24 down=\S+ up=\S+ '
                                           r'after-restart=none$')

    def test_a_reset_before_the_first_saved_state_is_not_missed(self):
        self.lease('eth0', '192.0.2.10/24 dynamic')
        self.save(missing=True)
        self.assertEqual(self.run_once().returncode, 0)
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '0\n')
        self.save(0)  # the simulator's first save, with no reset yet
        self.run_once()
        self.assertEqual(self.calls(), [])
        self.save(1)
        self.run_once()
        self.assertIn('networkctl reconfigure eth0', self.calls())
        self.assertEqual(len(self.events()), 1)

    def test_a_reset_between_start_and_the_first_saved_state_restarts_dhcp(self):
        self.lease('eth0', '192.0.2.10/24 dynamic')
        self.save(missing=True)
        self.run_once()
        self.save(1)  # the first state this service sees already counts a reset
        self.run_once()
        self.assertIn('ip link set dev eth0 down', self.calls())
        self.assertIn(' action=dhcp-restart ', self.events()[0])

    def pending(self):
        path = self.root / 'state/vm-bmc-reset-network/pending'
        return path.read_text().split() if path.exists() else []

    def test_a_failed_restart_is_recorded_as_failed_and_stays_pending(self):
        for reset, (marker, reason) in enumerate((('fail-link-eth0-up', 'link-up'),
                                                  ('fail-networkctl', 'dhcp-client')), start=1):
            with self.subTest(reason=reason):
                (self.root / 'fake' / marker).touch()
                self.save(reset - 1)
                self.lease('eth0', '192.0.2.10/24 dynamic')
                self.run_once()
                count = len(self.events())
                self.save(reset)
                result = self.run_once()
                self.assertEqual(result.returncode, 0, result.stderr)
                event = self.events()[count]
                self.assertRegex(event, r' interface=eth0 action=failed reason=%s before=192\.0\.2\.10/24 '
                                        r'down=\S+$' % reason)
                self.assertNotIn(' up=', event)
                self.assertEqual(self.pending(), ['eth0'])
                # Once the step works again, the next read finishes the restart.
                (self.root / 'fake' / marker).unlink()
                self.assertEqual(self.run_once().returncode, 0)
                self.assertEqual(self.pending(), [])
                self.assertRegex(self.events()[-1], r'^seen=\S+ interface=eth0 action=restore$')

    def test_a_recovery_that_fails_keeps_the_interface_pending_and_retries(self):
        self.save(1)
        self.run_once()
        (self.root / 'state/vm-bmc-reset-network/pending').write_text('eth0\neth2\n')
        (self.root / 'fake/fail-link-eth0-up').touch()
        result = self.run_once('3')
        self.assertEqual(result.returncode, 0, result.stderr)
        # eth2 recovered on the first read; eth0 was tried on each read and recorded once.
        self.assertEqual(self.pending(), ['eth0'])
        self.assertEqual(self.calls().count('networkctl reconfigure eth0'), 3)
        self.assertEqual(self.calls().count('networkctl reconfigure eth2'), 1)
        events = self.events()
        self.assertEqual(len(events), 2)
        self.assertRegex(events[0], r'^seen=\S+ interface=eth0 action=failed-restore reason=link-up$')
        self.assertRegex(events[1], r'^seen=\S+ interface=eth2 action=restore$')
        (self.root / 'fake/fail-link-eth0-up').unlink()
        self.assertEqual(self.run_once().returncode, 0)
        self.assertEqual(self.pending(), [])
        self.assertRegex(self.events()[-1], r'^seen=\S+ interface=eth0 action=restore$')

    def test_the_baseline_is_recorded_before_the_simulator_starts(self):
        unit = (ROOT / 'vm-bmc-mock.service').read_text()
        pre = unit.index('ExecStartPre=-/usr/local/libexec/vm-bmc-reset-network baseline\n')
        self.assertLess(pre, unit.index('ExecStart=/usr/local/libexec/vm-run-bmc-mock\n'))
        self.lease('eth0', '192.0.2.10/24 dynamic')
        self.save(missing=True)
        result = self.run_once('baseline')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '0\n')
        self.assertEqual(self.calls(), [])
        # The simulator starts, saves its state and accepts a reset before this service's first read.
        self.save(1)
        self.assertEqual(self.run_once().returncode, 0)
        self.assertIn('networkctl reconfigure eth0', self.calls())
        self.assertIn('generation=1 ', self.events()[0])

    def test_a_count_from_before_the_service_was_enabled_is_the_baseline(self):
        self.lease('eth0', '192.0.2.10/24 dynamic')
        self.save(3)
        self.assertEqual(self.run_once('baseline').returncode, 0)
        self.assertEqual(self.run_once().returncode, 0)
        self.assertEqual(self.calls(), [])
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '3\n')

    def test_a_reset_saved_while_the_service_was_not_running_is_handled_at_the_next_start(self):
        self.lease('eth0', '192.0.2.10/24 dynamic')
        self.save(1)
        self.run_once('baseline')
        self.run_once()
        self.save(2)  # saved, then the guest stopped before this service read it
        self.assertEqual(self.run_once('baseline').returncode, 0)
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '1\n')
        self.assertEqual(self.run_once().returncode, 0)
        self.assertIn('ip link set dev eth0 down', self.calls())
        self.assertIn('generation=2 ', self.events()[0])

    def test_the_baseline_step_does_nothing_when_the_setting_is_off(self):
        self.environment('')
        self.save(2)
        result = self.run_once('baseline')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertFalse((self.root / 'state/vm-bmc-reset-network').exists())

    def test_a_stop_during_the_outage_brings_the_interface_back_up_and_the_reset_runs_again(self):
        self.save(0)
        self.lease('eth0', '192.0.2.10/24 dynamic')
        self.lease('eth2', '203.0.113.9/24 dynamic')
        self.run_once()
        (self.root / 'fake/stop-during-5').touch()
        self.save(1)
        result = self.run_once('0')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.calls()[-2:], ['ip link set dev eth0 up', 'networkctl reconfigure eth0'])
        self.assertNotIn('ip link set dev eth2 down', self.calls())
        self.assertRegex(self.events()[-1], r'^seen=\S+ interface=eth0 action=restore$')
        self.assertEqual(self.pending(), [])
        # The reset is recorded only once its restart has been attempted on every interface.
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '0\n')
        (self.root / 'fake/stop-during-5').unlink()
        self.lease('eth0', '192.0.2.11/24 dynamic')  # the lease the restored interface got meanwhile
        self.assertEqual(self.run_once().returncode, 0)
        self.assertIn('ip link set dev eth2 down', self.calls())
        self.assertEqual(self.calls().count('ip link set dev eth0 down'), 2)
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '1\n')
        calls = len(self.calls())
        self.run_once()
        self.assertEqual(len(self.calls()), calls)

    def test_a_stop_during_the_grace_period_leaves_the_reset_to_the_next_start(self):
        self.save(0)
        self.lease('eth0', '192.0.2.10/24 dynamic')
        self.run_once()
        (self.root / 'fake/stop-during-3').touch()
        self.save(1)
        result = self.run_once('0')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.calls(), ['sleep 3'])
        self.assertEqual(self.events(), [])
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '0\n')
        (self.root / 'fake/stop-during-3').unlink()
        self.assertEqual(self.run_once('baseline').returncode, 0)  # the pre-start step keeps the recorded count
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '0\n')
        self.assertEqual(self.run_once().returncode, 0)
        self.assertIn('networkctl reconfigure eth0', self.calls())
        self.assertRegex(self.events()[0], r'^generation=1 \S+ interface=eth0 action=dhcp-restart ')
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '1\n')

    def test_an_interface_that_keeps_failing_does_not_repeat_the_reset(self):
        self.save(0)
        self.lease('eth0', '192.0.2.10/24 dynamic')
        self.run_once()
        (self.root / 'fake/fail-link-eth0-up').touch()
        self.save(1)
        result = self.run_once('4')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((self.root / 'state/vm-bmc-reset-network/generation').read_text(), '1\n')
        self.assertEqual(self.calls().count('ip link set dev eth0 down'), 1)
        self.assertEqual(self.pending(), ['eth0'])

    def test_an_interface_left_down_by_a_killed_run_is_brought_up_at_start(self):
        self.save(1)
        self.run_once()
        (self.root / 'state/vm-bmc-reset-network/pending').write_text('eth0\n')
        result = self.run_once()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.calls(), ['ip link set dev eth0 up', 'networkctl reconfigure eth0'])
        self.assertRegex(self.events()[0], r'^seen=\S+ interface=eth0 action=restore$')
        self.assertEqual(self.pending(), [])

    def test_account_data_is_never_printed_or_recorded(self):
        self.save(0)
        self.lease('eth0', '192.0.2.10/24 dynamic')
        first = self.run_once()
        self.save(1)
        second = self.run_once()
        text = first.stdout + first.stderr + second.stdout + second.stderr + '\n'.join(self.events())
        self.assertNotIn('test-only-secret', text)
        self.assertNotIn('root', text)

    def test_the_image_installs_the_service_and_starts_it_with_the_simulator(self):
        provision = (ROOT / 'provision.sh').read_text()
        self.assertIn('install -m 0755 /tmp/bmc-source/reset-network.sh /usr/local/libexec/vm-bmc-reset-network\n',
                      provision)
        self.assertIn('install -m 0644 /tmp/bmc-source/vm-bmc-reset-network.service '
                      '/etc/systemd/system/vm-bmc-reset-network.service\n', provision)
        staged = (ROOT / 'stage-source.py').read_text()
        self.assertIn("'reset-network.sh'", staged)
        self.assertIn("'vm-bmc-reset-network.service'", staged)
        unit = (ROOT / 'vm-bmc-reset-network.service').read_text()
        self.assertIn('ExecStart=/usr/local/libexec/vm-bmc-reset-network\n', unit)
        self.assertIn('Restart=on-failure\n', unit)
        # First boot starts only the simulator; that unit brings this one along.
        self.assertIn('Wants=network-online.target vm-bmc-reset-network.service\n',
                      (ROOT / 'vm-bmc-mock.service').read_text())
        self.assertIn('\nBMC_FACTORY_RESET_NETWORK=false\n', (ROOT / 'defaults.env').read_text())
