# T073 PF0 hairpin

T073 sends remote VF0/VF1 traffic through the local physical PF0 IN_PORT action.
The retained BF lab needs two fixture adaptations; the device package is unchanged.

Fixture034 preserves space-containing OpenFlow arguments and propagates T073's
remote validation flag/status to the initiator. Without that propagation, the
unchanged original script can print TEST PASSED while its remote ping reports
zero replies. The argv-only trace preserves that raw PASS and classifies it as
a supplemental functional failure. It must never count as an accepted test.

Fixture035 treats the outer PF0 bridge as a transparent two-endpoint cable:
disable source learning and clear dynamic FDB entries on its two data taps.
Otherwise hairpinned frames move both remote VF MACs onto the local endpoint,
and the bridge drops returning unicast traffic. Captures before the correction
show182 requests from ns0 but only1 reaching ns1; captures after show10 requests
and10 replies at each endpoint.

Run the PF0 wire helper on the outer lab VM with a fresh evidence directory:

```sh
python3 /home/vm/configure-t073-wire.py apply /home/vm/t073-wire-UNIQUE
```

The helper resolves slot16 from current runtime identities and requires exactly
two endpoints. Management and PF1 networks are unaffected. Its inspect operation
is read-only; restore enables the original learning/flooding baseline for controls.
Reapply the transparent-wire fixture if the data topology is recreated.

Original upstream files and assertions stay unchanged. Qualification requires
successful ping, positive required offload counts, completed positive traffic,
clean cleanup and explicit throughput-only raw FAIL. Fixture034/035 are committed; see `qualification.json` and the raw run manifests.

Local fix commits: `BF4-PATCH-034` → `7819cd734af8b38084706b6668dcc5c514f32ef9`, `BF4-PATCH-035` → `036e449d5b3c70ec887d18917c6a1dfb6a989cbd`. Qualification used the exact precommit source.
