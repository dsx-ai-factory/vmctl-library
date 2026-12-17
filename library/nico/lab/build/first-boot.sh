#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

set -eu

environment_file=${VM_NICO_ENVIRONMENT_FILE:-/etc/vm/environment}
set -a
. "$environment_file"
set +a

configure_runtime=${VM_NICO_CONFIGURE_RUNTIME_COMMAND:-/usr/local/libexec/vm-nico-configure-runtime}
configure_topology=${VM_NICO_CONFIGURE_TOPOLOGY_COMMAND:-/usr/local/libexec/vm-nico-configure-topology}
deps_first_boot=${VM_NICO_DEPS_FIRST_BOOT_COMMAND:-/usr/local/libexec/vm-nico-deps-first-boot}
refresh_certificates=${VM_NICO_REFRESH_CERTIFICATES_COMMAND:-/usr/local/libexec/vm-nico-refresh-certificates}
configure_dpf_bfb=${NICO_LOCAL_CONFIGURE_DPF_BFB_COMMAND:-/usr/local/libexec/nico-local-configure-dpf-bfb}
configure_hbn_chart=${NICO_LOCAL_CONFIGURE_HBN_CHART_COMMAND:-/usr/share/nico-local/hbn/configure-site.sh}
configure_ovs_cni=${NICO_LOCAL_CONFIGURE_OVS_CNI_COMMAND:-/usr/share/nico-local/ovs-cni/configure.sh}
prepare_control_plane=${NICO_LOCAL_PREPARE_CONTROL_PLANE_COMMAND:-/usr/share/nico-local/attach-nico.sh}
start_site_agent=${NICO_LOCAL_START_SITE_AGENT_COMMAND:-/usr/local/libexec/nico-local-start-site-agent}
provision_lab=${NICO_LOCAL_PROVISION_LAB_COMMAND:-/usr/share/nico-local/provision-lab.sh}
check_published_services=${NICO_LOCAL_CHECK_PUBLISHED_SERVICES_COMMAND:-/usr/local/libexec/nico-local-check-published-services}
systemctl_command=${VM_NICO_SYSTEMCTL_COMMAND:-systemctl}
ready_file=${VM_NICO_READY_FILE:-/run/vm-nico-control-plane-ready}
serial_device=${VM_NICO_SERIAL_DEVICE:-/dev/console}

# Keepalived needs a primary address before advertising the DPU API VIP.
configure_oob_address() {
  address=$(python3 - "${NICO_DPF_K8S_API_VIP:?}" "${NICO_LOCAL_DHCP_BMC_ADDRESS:?}" <<'PYTHON'
import ipaddress
import sys
network = ipaddress.ip_interface(sys.argv[2]).network
ip = ipaddress.ip_address(sys.argv[1])
if ip not in network:
    sys.exit("DPF API address is outside the lab OOB network")
print(f"{ip}/{network.prefixlen}")
PYTHON
  )
  ip address replace "$address" dev "${NICO_DPF_DPU_INTERFACE:?}"
}

startup_error() {
  result=$?
  if ! KUBECONFIG=/var/snap/microk8s/current/credentials/client.config \
      sh "${VM_NICO_NETWORK_DIAGNOSTICS_COMMAND:-/usr/local/libexec/vm-nico-record-network-state}"; then
    echo 'warning: NICo network snapshot is incomplete; preserving first-boot failure' >&2
  fi
  if ! printf "%s\n" "VM-NICO-CONTROL-PLANE/1 ERROR" >"$serial_device"; then
    echo "warning: failed to report NICo-local control-plane ERROR status to $serial_device" >&2
  fi
  exit "$result"
}

trap startup_error EXIT

pxe_artifact_image=localhost:32000/nico/nvmetal-carbide:nico-local-pxe-artifacts

"$configure_runtime"
"$deps_first_boot"
# Apply the current VM environment before starting attached applications.
VM_NICO_DEFER_APPLICATION_START=true "$configure_topology"
# The topology writer resets site values; restore the packaged DPU selections
# before NICo performs its startup-only DPF reconciliation.
"$configure_dpf_bfb"
bash "$configure_hbn_chart"
KUBECTL_BIN=/snap/microk8s/current/kubectl \
  KUBECONFIG=/var/snap/microk8s/current/credentials/client.config \
  bash "$configure_ovs_cni"
"$refresh_certificates"

timeout --foreground 970 "$systemctl_command" restart \
  vm-nico-vault-unseal.service
# Adding the OOB address before certificate refresh can restart MicroK8s.
if [ -n "${NICO_DPF_DPU_INTERFACE:-}" ]; then
  configure_oob_address
  bash /usr/share/nico-local/hbn/publish-policy.sh
fi
NICO_LOCAL_PXE_ARTIFACT_IMAGE="$pxe_artifact_image" \
  "$prepare_control_plane" --prepare-control-plane
"$start_site_agent"
"$provision_lab"
"$check_published_services"

: >"$ready_file"
if ! printf "%s\n" "VM-NICO-CONTROL-PLANE/1 READY" >"$serial_device"; then
  echo "warning: failed to report NICo-local control-plane READY status to $serial_device" >&2
fi
trap - EXIT
