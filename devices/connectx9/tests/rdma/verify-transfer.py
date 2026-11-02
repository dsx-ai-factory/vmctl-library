# SPDX-License-Identifier: Apache-2.0
import pathlib,re,sys,struct,hashlib
log=pathlib.Path(sys.argv[1]).read_text(); buffer=pathlib.Path(sys.argv[2]).read_bytes(); size=int(sys.argv[3]); source=pathlib.Path(sys.argv[4]).read_bytes()
m=re.search(r'allocated mmap buffer of size (\d+) at (0x[0-9a-f]+)',log)
a=re.search(r'local address:.*?VAddr (0x[0-9a-fA-F]+)',log)
if not m or not a: raise SystemExit('Missing mmap allocation or advertised destination address')
base=int(m[2],16);address=int(a[1],16);offset=address-base
if offset<0 or offset+size>int(m[1]): raise SystemExit('Destination outside mapped region')
expected=source[:size]
if len(expected)!=size or len(set(expected))<2: raise SystemExit('Source must contain varied data')
if buffer[:size]==expected: raise SystemExit('Source and destination initial payloads must differ')
actual=buffer[offset:offset+size]
if actual!=expected: raise SystemExit(f'Data mismatch at offset {offset}: first64={actual[:64].hex()}, expected={expected[:64].hex()}')
print(f'VERIFIED bytes={size} file_offset={offset} sha256={hashlib.sha256(actual).hexdigest()}')
