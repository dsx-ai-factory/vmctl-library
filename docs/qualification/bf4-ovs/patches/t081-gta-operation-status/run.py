from pathlib import Path
import subprocess,json
subprocess.run(['python3','/home/vm/update-existing.py','localhost/bf4-ovs-suite:t081-status','t081-status'],check=True)
for name in ['t071','t073']:subprocess.run(['python3','/home/vm/configure-'+name+'-wire.py','apply','/home/vm/fixture-checks/t081-status-'+name+'-wire'],check=True)
for script,label in [('test-ovs-dpdk-ipv6-frags-modify-hdr.sh','t081-status'),('test-ovs-dpdk-ipv6-frags-modify-hdr.sh','t081-status-repeat'),('test-ovs-dpdk-ct-tcp-no-ethdev.sh','t028-after-t081-status'),('test-ovs-dpdk-illegal-offload-flow.sh','t079-after-t081-status')]:
 subprocess.run(['python3','/home/vm/run-control-case.py',script,label],check=True)
