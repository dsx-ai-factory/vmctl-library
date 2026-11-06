# CONNECTX9 Weave device

This independent native device model was qualified with the two-node Weave
fixture. Common packet/HWS, RDMA, queue, memory, PCC and SF mechanisms are
provided by `devices/mlx5/shared`; firmware transfers use `devices/mlx5/shared/firmwareworker` and packet
rewrites use the existing `docaflow` module. The frontend and per-function
resource maps remain device-specific.

See [qualification and prerequisites](../../docs/weave-devices.md) for the
measured results, compatible Core requirement, remaining startup defects, and
exact tested package digests. This is a draft integration, not a claim of full
hardware compatibility. Vendor NIC firmware payloads are not executed.

```sh
python3 scripts/stage-weave-device.py connectx9 --core /path/to/compatible/core
vm devices build build/connectx9/cmd/connectx9
```

The native descriptor is implemented in [cmd/connectx9](cmd/connectx9); model behavior
and regression tests are in [model](model). Local fixture definitions under
[tests](tests) record earlier focused probes; the companion `examples/weave`
workflow supplies the full upstream Weave reuse test.

The local `model` package selects this device’s profile of `devices/mlx5/shared/model`.
Run `scripts/test-weave-devices.sh` with compatible Core sources to exercise
both profiles, shared peer transport and staged native builds.
