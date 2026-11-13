# T072 host PF peers and cleanup

T072 uses the remote host's two physical functions as namespace endpoints and
removes its VFs. In the retained BF lab, those host PFs need separate DPU OVS
bridges connecting each host-PF representor to its own physical uplink.

Fixture033 extends the existing host-PF peer helper specifically to T072 and
preserves the earlier T079 path. During cleanup it returns the actual PFs from
ns0/ns1 before root-interface cleanup runs, then selects the PFs instead of the
removed VFs as cleanup targets. Real namespace or peer setup failures propagate.
The original upstream script and assertions are unchanged.

The peer1 candidate restores traffic and offloads but still emits cleanup
warnings; that run remains an incomplete functional qualification. The final
peer2 candidate passes all functional checks twice with only the allowed
throughput threshold failure. See `qualification.json`, `source.json` and the
linked raw runs. T079 and T071 are checked as regressions on the same package.

Only fixture code changes. The candidate9 device package is retained, guest
identities/disks/resources are preserved, and PF1 retains transparent-wire
fixture032. Fixture033 is committed as `87eb26170b64c4a100db56964ce0df75cf981473`. Qualification used the exact precommit source; this is not physical BF4 qualification.
