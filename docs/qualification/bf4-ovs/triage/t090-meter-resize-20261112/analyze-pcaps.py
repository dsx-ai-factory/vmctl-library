# SPDX-License-Identifier: MIT
"""Compare TCP header records across passive captures; truncated payload is not read."""
from pathlib import Path
import struct,collections,json,sys,socket
root=Path(sys.argv[1])
def packets(p):
 with p.open('rb') as f:
  h=f.read(24)
  if len(h)!=24:return
  end='<' if h[:4] in [b'\xd4\xc3\xb2\xa1',b'\x4d\x3c\xb2\xa1'] else '>';link=struct.unpack(end+'I',h[20:24])[0]
  assert link in [1,113,276],link
  while h:=f.read(16):
   sec,us,n,l=struct.unpack(end+'IIII',h);d=f.read(n);off=14 if link==1 else 20 if link==276 else 16
   if len(d)<off+40 or d[off]>>4!=4:continue
   ihl=(d[off]&15)*4;t=off+ihl
   if d[off+9]!=6 or len(d)<t+20:continue
   ports=struct.unpack('!HH',d[t:t+4]);seq,ack=struct.unpack('!II',d[t+4:t+12]);size=struct.unpack('!H',d[off+2:off+4])[0]-ihl-(d[t+12]>>4)*4
   yield (socket.inet_ntoa(d[off+12:off+16]),socket.inet_ntoa(d[off+16:off+20]),*ports,seq,ack,size,d[t+13])
counts={p.stem:collections.Counter(packets(p)) for p in sorted(root.glob('*.pcap'))}
out={'captures':{},'wire_comparisons':{},'host_vs_wire':{}}
for name,c in counts.items():
 flows=collections.defaultdict(lambda:collections.Counter())
 for p,n in c.items():
  key=f'{p[0]}:{p[2]}->{p[1]}:{p[3]}';flows[key]['packets']+=n;flows[key]['payload_packets']+=n*(p[6]>0);flows[key]['payload_bytes_including_retransmissions']+=n*p[6]
 out['captures'][name]={'tcp_packets':sum(c.values()),'flows':dict(sorted(flows.items()))}
for pf in [0,1]:
 a=counts[f'suite-a-dpu-pf{pf}'];b=counts[f'suite-b-dpu-pf{pf}'];out['wire_comparisons'][f'pf{pf}']={'a_packets':sum(a.values()),'b_packets':sum(b.values()),'a_only_records':sum((a-b).values()),'b_only_records':sum((b-a).values())}
 if f'suite-a-ns{pf}' in counts:
  h=counts[f'suite-a-ns{pf}'];dest=f'{pf+1}.{pf+1}.{pf+1}.7';a=collections.Counter({p:n for p,n in a.items() if p[1]==dest});h=collections.Counter({p:n for p,n in h.items() if p[1]==dest});missing=a-h
  out['host_vs_wire'][f'pf{pf}']={'wire_incoming_tcp_packets':sum(a.values()),'host_incoming_tcp_packets':sum(h.values()),'wire_only_records':sum(missing.values()),'host_only_records':sum((h-a).values()),'wire_only_payload_packets':sum(n for p,n in missing.items() if p[6]>0),'scope':'Exact IPs, ports, sequence, ACK, payload length, flags. Offload/coalescing and capture start/stop may change counts; compare capture logs for losses and timing before attributing.'}
print(json.dumps(out,indent=2))
