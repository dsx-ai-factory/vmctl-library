from pathlib import Path
import subprocess,json,hashlib

v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
code=r'''from pathlib import Path
import hashlib,json
p=Path('/root/ovs-tests/lab-config.sh');s=p.read_text()
extra=''' + repr('''
# Re-reading common.sh restores its architecture-based predicates. This lab
# models both host and DPU on x86, so retain the configured PCI-role predicates.
is_bf_host() { [[ -e /sys/bus/pci/devices/0000:09:00.0 && -n "${BF_IP:-}" ]]; }
is_bf() { [[ -e /sys/bus/pci/devices/0000:08:00.0 && ! -e /sys/bus/pci/devices/0000:09:00.0 ]]; }
on_bf_exec() { __on_remote_exec "$BF_IP" "$@"; }
''') + r'''
assert '# Re-reading common.sh' not in s
s+=extra;p.write_text(s)
print(json.dumps({'sha256':hashlib.sha256(p.read_bytes()).hexdigest(),'config':s}))
'''
result={n:json.loads(subprocess.check_output(v+['shell',n,'--','sudo','python3','-c',code])) for n in ['suite-a','suite-b','suite-a-dpu','suite-b-dpu']}
Path('/home/vm/preload-fixture-v2-evidence.json').write_text(json.dumps(result,indent=2)+'\n')
