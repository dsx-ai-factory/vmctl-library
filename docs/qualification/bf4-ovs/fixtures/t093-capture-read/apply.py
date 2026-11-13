# SPDX-License-Identifier: MIT
"""Permit the stock test's tcpdump reader to read its exact capture path."""
from pathlib import Path
import json
import os
import pwd
import struct
import subprocess

out = Path('/root/t093-capture-read-evidence')
out.mkdir(exist_ok=False)
local = Path('/etc/apparmor.d/local/usr.bin.tcpdump')
before = local.read_bytes() if local.exists() else b''
(out / 'local-before.conf').write_bytes(before)
(out / 'profile.conf').write_bytes(Path('/etc/apparmor.d/usr.bin.tcpdump').read_bytes())
denials = subprocess.check_output(['journalctl', '-k', '--no-pager', '-g', 'apparmor.*DENIED.*tcpdump', '-n', '6'])
(out / 'denials-before.log').write_bytes(denials)
capture = Path('/tmp/tcpdump')
assert not capture.exists() and not capture.is_symlink()
frame = bytes.fromhex('0180c200000e02000000000188cc')
capture.write_bytes(struct.pack('<IHHIIII', 0xa1b2c3d4, 2, 4, 0, 0, 65535, 1) + struct.pack('<IIII', 1, 0, len(frame), len(frame)) + frame)
account = pwd.getpwnam('tcpdump')
os.chown(capture, account.pw_uid, account.pw_gid)
capture.chmod(0o644)
cmd = ['tcpdump', '-nn', '-r', str(capture), '-c', '1']
try:
    negative = subprocess.run(cmd, capture_output=True)
    (out / 'read-before.log').write_bytes(negative.stdout + negative.stderr)
    assert negative.returncode != 0 and b'Permission denied' in negative.stderr
    rule = b'\n# Stock OVS meter-test capture: read only, exact path.\n/tmp/tcpdump r,\n'
    assert b'/tmp/tcpdump r,' not in before
    local.write_bytes(before + rule)
    subprocess.run(['apparmor_parser', '-r', '/etc/apparmor.d/usr.bin.tcpdump'], check=True)
    positive = subprocess.run(cmd, capture_output=True)
    (out / 'read-after.log').write_bytes(positive.stdout + positive.stderr)
    assert positive.returncode == 0 and b'LLDP' in positive.stdout
    (out / 'local-after.conf').write_bytes(local.read_bytes())
    (out / 'checks.json').write_text(json.dumps({'before_read_exit': negative.returncode, 'after_read_exit': positive.returncode, 'capture_owner': account.pw_uid, 'scope': '/tmp/tcpdump read only', 'profile_disabled': False}, indent=2)+'\n')
finally:
    capture.unlink()
