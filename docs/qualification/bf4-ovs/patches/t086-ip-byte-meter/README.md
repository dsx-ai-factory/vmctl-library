# T086 IP-byte meter device fix

Original T086 now **PASS twice**:2/2 required offloads and387Mbps vs400Mbps, inside its10% tolerance. No throughput exception. See `live-checks.json` and saved original iperf JSON in both raw runs. A repeat live meter snapshot records14595 red-drop packets.

The baseline and diagnostic runs fail before offload because DOCA submits a valid single-bucket green-start IP-byte ASO profile0xa0, but the model only accepted packet mode0xa3. The candidate adds mode0 validation and IP-byte token charging, excluding Ethernet/VLAN headers and padding. Packet mode retains its128-byte charge. Reserved bits, ownership, PD, exponent bounds and unsupported bucket/mode checks remain strict.

Native tests cover both slots, queued ASO completion, byte budgets, speculative rollback, independent PPS accounting, mode updates, IPv4/IPv6/VLAN/padding/fragments and invalid profile/owner/PD rejection. BF4race, CX9model and vet pass. Source hashes and the scoped patch are preserved; the diagnostic logger is excluded from candidate20914823.

Corrected T093 packet-meter and T028CT regressions PASS. The first T093 rawPASS had an unreadable capture and is retained as supplementalFAIL. Separate fixture PATCH043 enables only reading /tmp/tcpdump under AppArmor; rerun reads124UDP packets<=210. No assertion or provider code changes.

All1053 upstream files on4guests match before/after all7raw runs. Final identities/disks/images/resources, representors, package and original provider hashes pass. Network fixtures, including LLDP forwarding, were reapplied after retained-device updates.

Only observed IP-byte mode0 is newly qualified. L2/IPG modes and dual buckets remain unsupported. Full-frame charging for non-IP/unusable IP-length frames is conservative; physical parity for those cases is not established here. The observer's original meter-output filter missed the colon formatter, so live drop proof is the explicit manual-meter-stats.log snapshot; iperf JSON was captured successfully.

Device patch BF4-PATCH-042 is implemented and qualified, uncommitted. Qualification covers the recorded source snapshot, with no post-commit verification claim.
