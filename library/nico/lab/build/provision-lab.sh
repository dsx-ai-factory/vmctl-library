#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

set -euo pipefail

kubectl=${NICO_LOCAL_KUBECTL_BIN:-/snap/microk8s/current/kubectl}
kubeconfig=${NICO_LOCAL_KUBECONFIG:-/var/snap/microk8s/current/credentials/client.config}
assets=${NICO_LOCAL_ASSETS:-/usr/share/nico-local}
provisioned_marker=${NICO_LOCAL_PROVISIONED_MARKER:-/var/lib/vm/nico-local-provisioned}
systemctl_command=${NICO_LOCAL_SYSTEMCTL_COMMAND:-systemctl}

tls=${NICO_LOCAL_REGISTRY_TLS_DIR:-/var/lib/nico-local/dpf-registry}
renew=false
if [[ ${1:-} == --renew-registry-tls ]]; then
  [[ -f "$provisioned_marker" ]] || exit 0
  if openssl x509 -in "$tls/registry.crt" -noout -checkend 604800; then
    exit 0
  fi
  renew=true
  source "${VM_NICO_ENVIRONMENT_FILE:-/etc/vm/environment}"
elif [[ -f "$provisioned_marker" ]]; then
  printf 'NICo-local cluster was already enrolled.\n'
  exit 0
fi

kube() {
  "$kubectl" --kubeconfig "$kubeconfig" -n nico-system "$@"
}

rollout_controller_trust() {
  local registry_ca_bundle=$pending/ca-certificates.crt registry_ca_digest controller_patch
  local certificate
  for certificate in /etc/ssl/certs/ca-certificates.crt "$@"; do
    [[ -s "$certificate" ]] || {
      printf 'required DPF registry trust file is missing: %s\n' "$certificate" >&2
      exit 1
    }
  done
  cat /etc/ssl/certs/ca-certificates.crt "$@" >"$registry_ca_bundle"
  "$kubectl" --kubeconfig "$kubeconfig" create configmap \
      nico-local-dpf-registry-ca -n dpf-operator-system \
      --from-file="ca-certificates.crt=$registry_ca_bundle" \
      --dry-run=client -o yaml |
    "$kubectl" --kubeconfig "$kubeconfig" apply -f - >/dev/null
  registry_ca_digest=$(sha256sum "$registry_ca_bundle" | awk '{print $1}')
  controller_patch=$(jq -nc --arg digest "$registry_ca_digest" '
    {
      spec: {
        template: {
          metadata: {
            annotations: {
              "nico-local.nvidia.com/registry-ca-sha256": $digest
            }
          },
          spec: {
            containers: [{
              name: "manager",
              env: [{
                name: "SSL_CERT_FILE",
                value: "/etc/nico-local/ca-certificates.crt"
              }],
              volumeMounts: [{
                name: "nico-local-registry-ca",
                mountPath: "/etc/nico-local/ca-certificates.crt",
                subPath: "ca-certificates.crt",
                readOnly: true
              }]
            }],
            volumes: [{
              name: "nico-local-registry-ca",
              configMap: {name: "nico-local-dpf-registry-ca"}
            }]
          }
        }
      }
    }
  ')
  "$kubectl" --kubeconfig "$kubeconfig" patch deployment \
    dpuservice-controller-manager -n dpf-operator-system \
    --type=strategic -p "$controller_patch" >/dev/null
  "$kubectl" --kubeconfig "$kubeconfig" rollout status deployment \
    dpuservice-controller-manager -n dpf-operator-system --timeout=5m >/dev/null
}

dpf_helm_repository=${NICO_DPF_HELM_REPOSITORY:?NICO_DPF_HELM_REPOSITORY is required for the DPF NICo image}
case "$dpf_helm_repository" in
  oci://*) ;;
  *) echo "NICO_DPF_HELM_REPOSITORY must begin with oci://" >&2; exit 1 ;;
esac
dpf_helm_repository=${dpf_helm_repository#oci://}
case "$dpf_helm_repository" in
  ''|/*|*/|*//*|*[!A-Za-z0-9./:-]*)
    echo "invalid NICO_DPF_HELM_REPOSITORY" >&2
    exit 1
    ;;
  */*) ;;
  *) echo "NICO_DPF_HELM_REPOSITORY must include a repository path" >&2; exit 1 ;;
esac
dpf_helm_registry=${dpf_helm_repository%%/*}
dpf_helm_path=${dpf_helm_repository#*/}
case "$dpf_helm_registry" in
  *:*) dpf_helm_host=${dpf_helm_registry%:*} ;;
  *) dpf_helm_host=$dpf_helm_registry ;;
esac
dpf_helm_tls_repository=$dpf_helm_host:32443/$dpf_helm_path

# Use the preloaded management image and a read-only binary, like the DHCP
# relay. This must work before DPF can fetch any of its own charts.
proxy=nico-local-dpf-registry-proxy
registry_ip=$("$kubectl" --kubeconfig "$kubeconfig" -n container-registry get service registry -o jsonpath='{.spec.clusterIP}')
if [[ ! $registry_ip =~ ^[0-9]+(\.[0-9]+){3}$ ]]; then
  echo 'Expected an IPv4 ClusterIP for the management registry' >&2
  exit 1
fi
install -d -m 0700 "$tls"
pending=$(mktemp -d "$tls/pending.XXXXXXXX")
cleanup_tls() { rm -rf -- "$pending"; }
trap cleanup_tls EXIT
kube apply -f "$assets/k8s/registry-service.yaml"
# A previous attempt may have switched the Secret but failed before the
# proxy or controller finished rolling out. Resume that certificate so a
# retry never removes trust for a still-serving replica.
if $renew && [[ -s "$tls/next.crt" ]]; then
  # Only trust a certificate issued locally. A failed Secret update may have
  # left the old certificate active, in which case generate a fresh pair.
  kube get secret "$proxy" -o jsonpath='{.data.tls\.crt}' | base64 -d >"$pending/live.crt"
  if cmp -s "$pending/live.crt" "$tls/next.crt"; then
    if openssl x509 -in "$tls/next.crt" -noout -checkend 0; then
      cp "$tls/next.crt" "$pending/registry.crt"
    else
      # Keep the last Secret identifiable if publishing its replacement
      # fails after next.crt changes. Never resume an expired certificate.
      openssl x509 -in "$tls/next.crt" -noout
      cp "$tls/next.crt" "$pending/previous.crt"
      mv "$pending/previous.crt" "$tls/previous.crt"
    fi
  elif ! cmp -s "$pending/live.crt" "$tls/registry.crt" &&
       ! cmp -s "$pending/live.crt" "$tls/previous.crt"; then
    echo 'DPF registry Secret does not match either local certificate' >&2
    exit 1
  fi
fi
if [[ ! -s "$pending/registry.crt" ]]; then
  sh "${NICO_LOCAL_PREPARE_TLS_COMMAND:-/usr/local/libexec/nico-local-prepare-registry-tls}" "$dpf_helm_host" "$pending"
fi
if $renew; then
  trust=("$tls/registry.crt")
  if [[ -s "$tls/previous.crt" ]]; then
    trust+=("$tls/previous.crt")
  fi
  rollout_controller_trust "${trust[@]}" "$pending/registry.crt"
fi
if [[ -f "$pending/registry.key" ]]; then
  if $renew; then
    cp "$pending/registry.crt" "$pending/next.crt"
    mv "$pending/next.crt" "$tls/next.crt"
  fi
  kube create secret tls "$proxy" --cert="$pending/registry.crt" --key="$pending/registry.key" \
    --dry-run=client -o yaml | kube apply --server-side -f - >/dev/null
  # Only the public certificate is needed for the controller trust bundle.
  rm -f "$pending/registry.key"
fi
dhcp_image=$(kube get deployment nico-dhcp -o jsonpath='{.spec.template.spec.containers[0].image}')
digest=$(sha256sum "$pending/registry.crt")
REGISTRY_IP="$registry_ip" NICO_DHCP_IMAGE="$dhcp_image" TLS_SHA256="${digest%% *}" \
  python3 "${NICO_LOCAL_RENDER_COMMAND:-/usr/local/libexec/nico-local-render-template}" "$assets/k8s/registry-proxy.yaml" | kube apply -f -
kube rollout status "deployment/$proxy" --timeout=5m

for _attempt in {1..60}; do
  if curl --connect-timeout 2 --max-time 5 --fail --silent --show-error --cacert "$pending/registry.crt" \
      "https://$dpf_helm_host:32443/v2/" >/dev/null; then
    break
  fi
  if [[ "$_attempt" -eq 60 ]]; then
    echo "NICo local DPF chart TLS proxy did not become ready" >&2
    exit 1
  fi
  sleep 1
done

if ! $renew; then
  KUBECTL_BIN=$kubectl \
  KUBECONFIG=$kubeconfig \
    "$assets/publish-site-root.sh" --dpf-only

  # Attachment rollouts can put enough load on the single-node control plane for
  # Vault's liveness probe to restart its container. Ensure that restart is
  # unsealed before credential seeding talks to Vault directly.
  "$systemctl_command" restart vm-nico-vault-unseal.service

  KUBECTL_BIN=$kubectl \
  KUBECONFIG=$kubeconfig \
  NICO_LOCAL_REGISTRY_ENDPOINT=localhost:32000 \
  NICO_LOCAL_MOCK_DPU_COUNT=${host_count:-0} \
    "$assets/seed-credentials.sh"

  bash "${NICO_LOCAL_CONFIGURE_DPF_ENDPOINTS_COMMAND:-/usr/local/libexec/nico-local-configure-dpf-endpoints}"
fi
# First boot starts NICo API and triggers its one-shot DPF catalog
# reconciliation. Apply the local TLS endpoint after that reconciliation so
# it cannot restore the image's original plain-HTTP repository URL over this
# compatibility patch.
rollout_controller_trust "$pending/registry.crt"
# Commit the renewal only after both rollouts. A failed run retries next time.
mv "$pending/registry.crt" "$tls/registry.crt"
rm -f "$tls/next.crt" "$tls/previous.crt"
cleanup_tls
trap - EXIT
if $renew; then exit 0; fi

templates=$(
  "$kubectl" --kubeconfig "$kubeconfig" get dpuservicetemplates \
    -n dpf-operator-system -o json
)
while IFS= read -r template; do
  [[ -n "$template" ]] || continue
  patch=$(jq -nc --arg repository "oci://$dpf_helm_tls_repository" \
    '{spec:{helmChart:{source:{repoURL:$repository}}}}')
  "$kubectl" --kubeconfig "$kubeconfig" patch dpuservicetemplate "$template" \
    -n dpf-operator-system --type=merge -p "$patch" >/dev/null
done < <(
  printf '%s' "$templates" | jq -r --arg repository "oci://$dpf_helm_repository" \
    '.items[] | select(.spec.helmChart.source.repoURL == $repository) | .metadata.name'
)

# Runtime DPF endpoints and the complete immutable PXE payload must exist
# before discovery starts. Expected Machines are registered later through
# the public owner interface while these discovery services are active.
KUBECTL_BIN=$kubectl \
KUBECONFIG=$kubeconfig \
NICO_LOCAL_PXE_ARTIFACT_IMAGE=localhost:32000/nico/nvmetal-carbide:nico-local-pxe-artifacts \
  "$assets/attach-nico.sh"

KUBECTL_BIN=$kubectl \
KUBECONFIG=$kubeconfig \
  "$assets/publish-site-root.sh" --pxe-only

completion_message='NICo-local cluster attachments, DPF chart repository, credentials, and site root are ready.'

install -d -m 0755 "$(dirname -- "$provisioned_marker")"
: >"$provisioned_marker"
printf '%s\n' "$completion_message"
