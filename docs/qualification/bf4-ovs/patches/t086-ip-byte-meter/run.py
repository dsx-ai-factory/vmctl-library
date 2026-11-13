from pathlib import Path
import subprocess
subprocess.run(['python3','/home/vm/update-existing.py','localhost/bf4-ovs-suite:t086-fix1','t086-fix1'],check=True)
for name in ['t071','t073']:
 subprocess.run(['python3','/home/vm/configure-'+name+'-wire.py','apply','/home/vm/fixture-checks/t086-fix1-'+name+'-wire'],check=True)
subprocess.run(['python3','/home/vm/configure-t083-lldp-wire.py','apply','/home/vm/fixture-checks/t086-fix1-lldp'],check=True)
for script,label in [('test-ovs-dpdk-meter-iperf.sh','t086-fix1'),('test-ovs-dpdk-meter-iperf.sh','t086-fix1-repeat'),('test-ovs-dpdk-meter.sh','t093-after-t086-fix1'),('test-ovs-dpdk-ct-tcp-no-ethdev.sh','t028-after-t086-fix1')]:
 subprocess.run(['python3','/home/vm/run-control-case.py',script,label],check=True)
