# SPDX-License-Identifier: MIT
# BASH_ENV entry point, installed outside the audited upstream test tree.
. /root/bf4-control-fixture/namespace-owner.sh
if [[ -f /root/bf4-control-fixture/role-reload.sh ]]; then
    . /root/bf4-control-fixture/role-reload.sh
fi
if [[ -f /root/bf4-control-fixture/representor-owner.sh ]]; then
    . /root/bf4-control-fixture/representor-owner.sh
fi
if [[ -f /root/bf4-control-fixture/veth-owner.sh ]]; then
    . /root/bf4-control-fixture/veth-owner.sh
fi
if [[ -f /root/bf4-control-fixture/dpdk-representor-selector.sh ]]; then
    . /root/bf4-control-fixture/dpdk-representor-selector.sh
fi
if [[ -f /root/bf4-control-fixture/host-pf-peer.sh ]]; then
    . /root/bf4-control-fixture/host-pf-peer.sh
fi
if [[ -f /root/bf4-control-fixture/multiport-owner.sh ]]; then
    . /root/bf4-control-fixture/multiport-owner.sh
fi
if [[ -f /root/bf4-control-fixture/hairpin-owner.sh ]]; then
    . /root/bf4-control-fixture/hairpin-owner.sh
fi
