# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

import socket,selectors,time,sys,json
sel=selectors.DefaultSelector()
for name in sys.argv[1:]:
 s=socket.socket(socket.AF_PACKET,socket.SOCK_RAW,socket.htons(3));s.bind((name,0));sel.register(s,selectors.EVENT_READ,name)
end=time.monotonic()+8
while time.monotonic()<end:
 for key,_ in sel.select(.2):
  frame,addr=key.fileobj.recvfrom(10000)
  if len(frame)>34 and frame[12:14]==b'\x08\x00' and frame[23]==1 and frame[34]==8:print(json.dumps(dict(iface=key.data,kind=addr[2],frame=frame.hex())),flush=True)
