# DOCA routing pattern fixture

`doca-route-pattern.bin` is a 560-byte CREATE_GENERAL_OBJECT / MODIFY_HDR_PATTERN
request captured on 2026-11-04 from DOCA Flow 3.4.0112, using the direct
`library/mlx5-doca/build/qualification/flow.c` routing pipe. The model returned
status 3 before the routing-action implementation. The regression test replaces
only the session UID before submitting this request through the command path.

The five immutable operations are DMAC low/high SET, SMAC low/high SET, and
IPv4 TTL ADD. Their operands arrive separately through the ARG queue; they are
not embedded in this pattern. The queued regression supplies those operands
and verifies delivery, unchanged source storage, rewritten Ethernet bytes,
TTL decrement, and IPv4 checksum delta.

Field IDs and opcode definitions agree with the upstream
[DPDK mlx5 PRM definitions](https://mails.dpdk.org/archives/dev/2020-January/155938.html).
The captured request has no packet payload, credentials, or guest memory.
