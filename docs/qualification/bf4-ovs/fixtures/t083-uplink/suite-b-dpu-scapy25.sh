# SPDX-License-Identifier: MIT
# Physical-uplink LLDP fixture; original upstream test is unchanged.
. /root/ovs-tests/lab-config.sh
REMOTE_SERVER='10.89.81.4'
REMOTE_NIC='p0'
export PYTHONPATH=/root/bf4-t083-deps/scapy-2.5.0
T083_HOST_OWNER='10.89.81.2'
