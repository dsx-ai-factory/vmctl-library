from pathlib import Path
import subprocess, json, hashlib

v = ['/home/vm/src/vmctl/build/bin/vm', '--state-dir', '/home/vm/suite-state']
code = r'''from pathlib import Path
import hashlib,json
p=Path('/root/ovs-tests/lab-config.sh')
s=p.read_text()
assert '__VMCTL_DPDK_PRELOAD' not in s
Path('/root/lab-config-before-preload.sh').write_text(s)
s += ''' + repr('''
# common.sh probes the DPU before common-dpdk.sh finishes loading. Ensure the
# first serialized remote helper snapshot already contains the DPDK helpers.
if [[ ${__COMMON_SH:-0} == 1 && ${__VMCTL_DPDK_PRELOAD:-0} != 1 ]]; then
    __VMCTL_DPDK_PRELOAD=1
    . /root/ovs-tests/ovs-dpdk-tests/common-dpdk.sh
fi
''') + r'''
p.write_text(s)
print(json.dumps({'before_sha256':hashlib.sha256(Path('/root/lab-config-before-preload.sh').read_bytes()).hexdigest(),'after_sha256':hashlib.sha256(p.read_bytes()).hexdigest(),'config':s}))
'''
evidence={}
for n in ['suite-a', 'suite-b', 'suite-a-dpu', 'suite-b-dpu']:
    evidence[n]=json.loads(subprocess.check_output(v+['shell',n,'--','sudo','python3','-c',code]))
Path('/home/vm/preload-fixture-evidence.json').write_text(json.dumps(evidence,indent=2)+'\n')
