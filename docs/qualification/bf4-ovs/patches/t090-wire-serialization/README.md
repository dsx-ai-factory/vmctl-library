# T090: managed physical egress serialization

The original two-switch meter/resize test now passes its functional checks twice with device PATCH-044 on package `3ae3905d`. Each run completes all 38 TCP streams with positive transfers (114 positive per-stream summary rows), both ports return 10/10 pings, offloads match 22/22 and 21/21, and OVS reports 18 resizes. The original raw verdict remains FAIL solely because the rates remain below 50 MBytes/sec. The user-authorized throughput exception applies; zero-byte summaries are not waived.

| Observation | First candidate run | Repeat |
| --- | ---: | ---: |
| PF0 traffic, MBytes/sec | 12.3 | 12.8 |
| PF1 traffic, MBytes/sec | 14.4 | 14.3 |
| Positive completed streams | 38/38 | 38/38 |
| Resize events | 18 | 18 |

The historical sweep initially failed PF1 attachment because bare VF selectors resolved incorrectly. Existing fixture commit `664672c` supplies explicit PF1 selectors. Current baseline then reached resize/offload checks, but a repeat had a zero completed summary on PF1; a later full capture reproduced two on PF0. Those failures remain recorded. A zero iperf summary can contain a sub-block TCP transfer; it is not evidence that literally no payload crossed the wire.

Full packet captures place missing retransmissions between the sending host and its DPU physical wire. All wire TCP/IP checksums were valid. A deterministic native test reproduces loss of the second back-to-back frame while the port serializer is busy. The managed forwarding code treated serialization debt as a full destination and dropped immediately.

The fix retains an owned copy of an already-steered frame while physical serialization is busy, using the existing 1,024-frame software queue limit. It keeps FIFO order and does not reevaluate steering, counters or meters. Actual downstream transport congestion and queue overflow still drop/count packets. Reset, link-down and link rebinding discard queued frames. No nominal port-rate, meter or test thresholds changed. Queue depth is an emulator bound, not a claim about physical BF4 buffer size.

Native regression checks include deterministic serialization/ownership, bounded overflow, transport congestion, rebind, reset and link-down. The first broad candidate failed an existing congestion-drop regression; that behavior was corrected before a package was built. Final race model/QoS/functionpeer, CX9 model and vet pass. T072 cross-port hairpin remains functionally accepted and T088 multiple meters remains original PASS. The batch mistakenly used an outer `t071-after-t090-fix1` label for the T072 script; the preserved result names T072 and inventory/local evidence map it correctly.

Source snapshots and raw logs retain the exact package chain. VM identities, disks, root images, CPU/memory, representors and original provider hashes pass final checks after updating the retained VMs. Upstream audits cover all 1,053 files on four guests before/after every run. Source changes and evidence are local and uncommitted; no push or signature verification was performed.

Run `build.sh` on the retained outer VM to reproduce native checks and package build. Use the unchanged `run-control-case.py` runner with fresh labels to repeat qualification. `qualify-first.py` reapplies the existing physical-wire fixtures after the retained update; `qualify-repeat-regressions.py` preserves the exact commands used. Detailed baseline captures and collector limitations are in `triage/t090-meter-resize-20261112`.
