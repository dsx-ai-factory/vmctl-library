#!/usr/bin/env bash
# Run on spark4 against the existing astra-nic-lab. Mutates only astra-host's
# Weave attachment; restores it even if the negative forwarding check fails.
set -euo pipefail
control() { vm shell astra-control -- sudo "$@" </dev/null; }
host() { vm shell astra-host -- "$@" </dev/null; }
cli() { control docker exec astra-weave-flow /vpcctl "$@"; }
restore() { cli create-attachment --id astra-host --vnet-id astra-test --type pf --rep ens18nc1pf0; }
# A configured address alone is insufficient: require a successful baseline.
host ip -4 address show dev ens18np0
host ping -n -I ens18np0 -c 5 -W 2 10.26.0.0
trap 'restore || true' EXIT
cli delete-attachment --id astra-host
# Allow stock controller reconciliation; this is not a model-side bypass.
sleep 2
set +e
host ping -n -I ens18np0 -c 3 -W 1 10.26.0.0
result=$?
set -e
# iputils status 1 means no replies; status 2 is a test/setup error.
[[ $result == 1 ]] || { echo "FAIL: expected unreachable ping status 1, got $result"; exit 1; }
restore
trap - EXIT
sleep 2
host ping -n -I ens18np0 -c 5 -W 2 10.26.0.0
control ovs-vsctl --columns=name,type,ofport,error list Interface ens18np0 ens18nc1pf0
echo 'PASS: Weave attachment forwarded, deletion blocked, recreation restored traffic'
