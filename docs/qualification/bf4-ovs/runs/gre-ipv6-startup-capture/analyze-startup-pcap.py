from pathlib import Path
import struct,json,sys,re
p=Path(sys.argv[1]);out={}
for f in p.glob('*startup.pcap'):
 raw=f.read_bytes()
 if len(raw)<24:out[f.name]={'valid_pcap':False};continue
 endian='<' if raw[:4] in [b'\xd4\xc3\xb2\xa1',b'\x4d\x3c\xb2\xa1'] else '>'
 nano=raw[:4] in [b'\x4d\x3c\xb2\xa1',b'\xa1\xb2\x3c\x4d'];at=24;events=[];packets=0
 while at+16<=len(raw):
  sec,sub,n,_=struct.unpack_from(endian+'IIII',raw,at);at+=16;frame=raw[at:at+n];at+=n;packets+=1
  if len(frame)<34:continue
  ether=int.from_bytes(frame[12:14],'big');ip=14
  if ether in [0x8100,0x88a8]:ether=int.from_bytes(frame[16:18],'big');ip=18
  if ether!=0x800 or frame[ip]>>4!=4 or frame[ip+9]!=1:continue
  icmp=ip+4*(frame[ip]&15)
  if len(frame)<icmp+8 or frame[icmp] not in [0,8]:continue
  events.append({'timestamp_ns':sec*10**9+sub*(1 if nano else 1000),'type':'request' if frame[icmp]==8 else 'reply','id':int.from_bytes(frame[icmp+4:icmp+6],'big'),'sequence':int.from_bytes(frame[icmp+6:icmp+8],'big')})
 out[f.name]={'valid_pcap':at==len(raw),'packets':packets,'icmp':events,'requests':[e['sequence'] for e in events if e['type']=='request'],'replies':[e['sequence'] for e in events if e['type']=='reply']}
plain=re.sub(r'\x1b\[[0-9;]*[a-zA-Z]','',(p/'test.log').read_text())
result={'printed_ping_statistics':re.findall(r'\d+ packets transmitted, \d+ received, [0-9.]+% packet loss',plain),'captures':out,'note':'Endpoint capture proves arrival at VF capture hook, not userspace ping receipt. Bridge collectors require readiness; empty/failed captures cannot locate loss. Diagnostic excluded from qualification score.'}
(p/'packet-analysis.json').write_text(json.dumps(result,indent=2)+'\n')
print(json.dumps({k:{x:v for x,v in val.items() if x!='icmp'} for k,val in out.items()},indent=2))
