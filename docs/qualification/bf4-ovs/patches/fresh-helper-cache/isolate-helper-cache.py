from pathlib import Path
import subprocess,json,hashlib

v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state']
code=r'''from pathlib import Path
import hashlib,json
p=Path('/root/ovs-tests/lab-config.sh')
s=Path('/root/lab-config-before-preload.sh').read_text()
s+=''' + repr('''
# A cached alias can resolve to another DPU after a nested host hop. Early
# interface discovery also snapshots functions before common-dpdk.sh loads.
# Keep the upstream copier, but scope its cache to each call in this lab.
if declare -F __foo_copy >/dev/null && ! declare -F __vmctl_upstream_foo_copy >/dev/null; then
    __VMCTL_FOO_BODY=$(declare -f __foo_copy)
    eval "${__VMCTL_FOO_BODY/__foo_copy /__vmctl_upstream_foo_copy }"
    unset __VMCTL_FOO_BODY
fi
if declare -F __vmctl_upstream_foo_copy >/dev/null; then
    __foo_copy() {
        local -a __foo_copied=()
        __vmctl_upstream_foo_copy
    }
fi
''') + r'''
p.write_text(s)
print(json.dumps({'sha256':hashlib.sha256(p.read_bytes()).hexdigest(),'config':s}))
'''
result={n:json.loads(subprocess.check_output(v+['shell',n,'--','sudo','python3','-c',code])) for n in ['suite-a','suite-b','suite-a-dpu','suite-b-dpu']}
Path('/home/vm/helper-cache-fixture-evidence.json').write_text(json.dumps(result,indent=2)+'\n')
