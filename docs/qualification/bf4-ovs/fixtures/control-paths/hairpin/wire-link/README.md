# T071 transparent PF1 wire

The retained lab connects the two emulated PF1 physical links through an outer
Linux bridge. T071 deliberately returns packets through their ingress physical
port. Ordinary bridge source learning moves both remote VF MACs onto the local
hairpin endpoint. The bridge then drops returning unicast packets because their
destination resolves to the ingress endpoint.

The fixture disables source learning on the two PF1 data taps and flushes their
dynamic FDB entries. Unknown-unicast flooding sends frames to the other endpoint,
matching a physical cable. Management and PF0 networks are unaffected.

Run `configure-wire.py` on `bf4-ovs-next-dev`, where the retained inner VM state
is available. It resolves current runtime namespace/tap identities and requires
exactly two endpoints on the shared PF1 network before any mutation.

```sh
python3 /home/vm/configure-t071-wire.py apply /home/vm/t071-wire-UNIQUE
```

Each evidence directory must be new. `before.json` preserves attachment details,
bridge flags and FDB entries; `after.json` records the resulting state. To restore
the original lab baseline (learning and flooding enabled) for a diagnostic control:

```sh
python3 /home/vm/configure-t071-wire.py restore /home/vm/t071-wire-restore-UNIQUE
```

This runtime fixture must be reapplied after the data topology is recreated.
It does not build or update a device, reprovision guests, or edit upstream tests.
The retained lab is left with learning disabled on PF1 after qualification.
See `qualification.json` for original test results and the restore-learning control.
