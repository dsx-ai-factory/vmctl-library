from pathlib import Path
import subprocess,json,sys,time
v=['/home/vm/src/vmctl/build/bin/vm','--state-dir','/home/vm/suite-state'];o=Path('/home/vm/case-evidence')/sys.argv[1];o.mkdir(exist_ok=False)
def cmd(args):
 p=subprocess.run(v+['shell','suite-a-dpu','--','sudo']+args,capture_output=True,text=True,timeout=100)
 return {'cmd':args,'rc':p.returncode,'stdout':p.stdout,'stderr':p.stderr}
records=[]
try:
 records.append(cmd(['bash','/root/reset-guest.sh','0']))
 assert records[-1]['rc']==0
 records.append(cmd(['ovs-appctl','dpdk/log-set','pmd.net.mlx5:debug']))
 records.append(cmd(['ovs-vsctl','add-br','t079-probe','--','set','Bridge','t079-probe','datapath_type=netdev']))
 for name,args in [('pf1','0000:08:00.1,dv_xmeta_en=4,dv_flow_en=2'),('vf1','0000:08:00.1,dv_xmeta_en=4,dv_flow_en=2,representor=[0]')]:
  records.append(cmd(['ovs-vsctl','add-port','t079-probe',name,'--','set','Interface',name,'type=dpdk','options:dpdk-devargs='+args]))
 records.append(cmd(['ovs-vsctl','--columns=name,options,ofport,error','list','Interface']))
 records.append(cmd(['ovs-vsctl','set','Interface','vf1','options:dpdk-devargs=0000:08:00.1,dv_xmeta_en=4,dv_flow_en=2,representor=pf1vf0']))
 records.append(cmd(['ovs-vsctl','--columns=name,options,ofport,error','list','Interface']))
 records.append(cmd(['ovs-appctl','netdev-doca/dev-cache-show']))
 records.append(cmd(['tail','-n','450','/var/log/openvswitch/ovs-vswitchd.log']))
finally:
 records.append(cmd(['bash','/root/reset-guest.sh','0']))
 (o/'probe.json').write_text(json.dumps(records,indent=2)+'\n')
 for r in records:
  if 'list' in r['cmd']:print(r['stdout'],flush=True)
