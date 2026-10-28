#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Adds the Rack Management Service to an installed NICo control plane, as
# NICo's setup.sh installs it (phase 5c), and makes every later preparation of
# NICo's core values enable the component manager with switches through RMS.
set -euo pipefail

layer=/tmp/nico-rms
share=/usr/share/nico/rms
libexec=/usr/local/libexec
microk8s=/snap/bin/microk8s
namespace=rack-manager
domain=$(<"$layer/switch-dns-domain")

cloud-init status --wait
test -s /usr/share/nico/image-registry
test -d /opt/nico/helm-prereqs/values
test -x "$libexec/vm-nico-prepare-core-values"
if [[ -e "$libexec/vm-nico-prepare-core-values.base" ]]; then
  echo "the parent image already has the RMS layer" >&2
  exit 1
fi
"$microk8s" status --wait-ready >/dev/null
if [[ -x "$libexec/vm-nico-wait-registry" ]]; then
  "$libexec/vm-nico-wait-registry"
fi

# Validate the DNS domain and the site configuration before changing anything.
python3 - "$layer" "$domain" <<'PYTHON'
import sys
from pathlib import Path
sys.path.insert(0, sys.argv[1])
import rms_values
site_config = (Path(sys.argv[1]) / "site-config.toml").read_text(encoding="utf-8")
rms_values.configure_core(
    {"nico-api": {"siteConfig": {"nicoApiSiteConfig": ""}}}, site_config, sys.argv[2])
PYTHON

registry=$(</usr/share/nico/image-registry)
rms_environment=$(bash "$layer/build-rms.sh" "$layer" "$registry" /opt/nico-rms)
eval "$rms_environment"

install -d -m 0755 "$share"
install -m 0644 /opt/nico/helm-prereqs/values/rms.yaml "$share/rms.yaml"
python3 "$layer/rms_values.py" rms "$share/rms.yaml" "$domain"
install -m 0644 "$layer/rms_values.py" "$share/rms_values.py"
install -m 0644 "$layer/site-config.toml" "$share/site-config.toml"
printf '%s\n' "$domain" >"$share/switch-dns-domain"
printf 'NICO_RMS_CHART=%q\nNICO_RMS_IMAGE_REPO=%q\nNICO_RMS_IMAGE_TAG=%q\n' \
  "$NICO_RMS_CHART" "$NICO_RMS_IMAGE_REPO" "$NICO_RMS_IMAGE_TAG" >"$share/rms.env"

# setup.sh phase 5c: the namespace, the ESO-synced database credentials that
# nico-prereqs provisions for every site, then the rack-manager chart.
"$microk8s" kubectl create namespace "$namespace" --dry-run=client -o yaml |
  "$microk8s" kubectl apply -f - >/dev/null
for attempt in $(seq 1 60); do
  if "$microk8s" kubectl get secret rms.nico.nico-pg-cluster.credentials \
      -n "$namespace" >/dev/null 2>&1; then
    break
  fi
  if [[ $attempt == 60 ]]; then
    echo "RMS database credentials never appeared" >&2
    echo "  secret: $namespace/rms.nico.nico-pg-cluster.credentials" >&2
    echo "  hint: check 'kubectl describe clusterexternalsecret rms-db-eso'" >&2
    exit 1
  fi
  sleep 5
done
"$microk8s" helm3 upgrade --install rack "$NICO_RMS_CHART" \
  --namespace "$namespace" \
  -f "$share/rms.yaml" \
  --set "namespace=$namespace" \
  --set-string "apiServer.image.repository=$NICO_RMS_IMAGE_REPO" \
  --set-string "global.image.tag=$NICO_RMS_IMAGE_TAG"
"$microk8s" kubectl wait --for=condition=Ready \
  certificate/rms-api-server-certificate -n "$namespace" --timeout=300s
"$microk8s" kubectl rollout status deployment/rms-api-server \
  -n "$namespace" --timeout=600s

# NICo core: wrap the parent's value preparation. The next topology
# application (every boot of the stack) renders the RMS settings.
mv "$libexec/vm-nico-prepare-core-values" "$libexec/vm-nico-prepare-core-values.base"
install -m 0755 "$layer/prepare-core-values.py" "$libexec/vm-nico-prepare-core-values"

rm -rf -- "$layer"
docker system prune --all --force >/dev/null
sync
fstrim --all
