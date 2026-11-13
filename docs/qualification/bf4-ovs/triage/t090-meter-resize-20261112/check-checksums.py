# SPDX-License-Identifier: MIT
from pathlib import Path
import struct,json,sys,collections
root=Path(sys.argv[1]);out={}
def checksum(data):
 if len(data)%2:data+=b'\0'
 s=sum(struct.unpack('!'+str(len(data)//2)+'H',data))
 while s>>16:s=(s&65535)+(s>>16)
 return (~s)&65535
for p in sorted(root.glob('*.pcap')):
 if '-dpu-' not in p.name:continue
 c=collections.Counter();bad=[]
 with p.open('rb') as f:
  h=f.read(24);end='<' if h[:4]==b'\xd4\xc3\xb2\xa1' else '>';assert struct.unpack(end+'I',h[20:24])[0]==1
  while h:=f.read(16):
   ts,us,n,wire=struct.unpack(end+'IIII',h);d=f.read(n);ip=14
   if len(d)<54 or d[12:14]!=b'\x08\x00':continue
   ihl=(d[ip]&15)*4;length=struct.unpack('!H',d[ip+2:ip+4])[0]
   if d[ip+9]!=6:continue
   if len(d)<ip+length:c['truncated']+=1;continue
   c['tcp_packets']+=1
   if checksum(d[ip:ip+ihl]):c['bad_ip_checksum']+=1
   tcp=d[ip+ihl:ip+length];pseudo=d[ip+12:ip+20]+struct.pack('!BBH',0,6,len(tcp));cs=checksum(pseudo+tcp)
   if cs:
    c['bad_tcp_checksum']+=1
    if len(bad)<10:bad.append({'time':ts+us/1e6,'ports':struct.unpack('!HH',tcp[:4]),'seq':struct.unpack('!I',tcp[4:8])[0],'length':len(tcp),'residual':cs})
 out[p.name]={'counters':dict(c),'bad_samples':bad}
print(json.dumps(out,indent=2))
