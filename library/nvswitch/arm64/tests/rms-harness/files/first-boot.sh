#!/bin/sh
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Configures and starts the Rack Management Service harness from the
# deployment environment:
#
#   RMS_MGMT_MAC, RMS_MGMT_ADDRESS  the harness NIC and its CIDR address on
#                                   the switch management network
#   RMS_SWITCH_MODE                 "insecure" (lab mode: no switch client
#                                   mTLS) or "secure"
#   RMS_SWITCH_SANS                 secure only: subjectAltName entries of
#                                   the switch certificate RMS installs, such
#                                   as "IP:192.168.71.10"
#
# Secure mode generates a lab PKI: one CA, the switch identity RMS installs
# on switches, and RMS's own client identity, all under /etc/rms.
set -eu
if [ -x /usr/local/libexec/vm-library-authorize-key ]; then
  /usr/local/libexec/vm-library-authorize-key
fi
. /etc/vm/environment
: "${RMS_MGMT_MAC:?RMS_MGMT_MAC is required}"
: "${RMS_MGMT_ADDRESS:?RMS_MGMT_ADDRESS is required}"
mode=${RMS_SWITCH_MODE:-insecure}

(
umask 077
printf 'network:\n  version: 2\n  ethernets:\n    mgmt:\n      match:\n        macaddress: "%s"\n      dhcp4: false\n      addresses: ["%s"]\n' \
  "$RMS_MGMT_MAC" "$RMS_MGMT_ADDRESS" >/etc/netplan/60-rms-management.yaml
)
rm -f /etc/netplan/50-vm-library.yaml
netplan apply

domain=lab
pki=/etc/rms/pki
issue() {
  # issue NAME SUBJECT EXTENSIONS: a P-256 key and a CA-signed certificate.
  openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
    -subj "$2" -keyout "$pki/$1.key" -out "$pki/$1.csr" 2>/dev/null
  printf '%s\n' "$3" >"$pki/$1.ext"
  openssl x509 -req -in "$pki/$1.csr" -CA "$pki/ca.pem" -CAkey "$pki/ca.key" \
    -CAcreateserial -days 365 -extfile "$pki/$1.ext" -out "$pki/$1.pem" 2>/dev/null
}

case $mode in
  insecure)
    cat >/etc/rms/config.toml <<'CONFIG'
# Lab mode: switches are driven without client mTLS (NVUE over unverified
# HTTPS, NMX-C over plaintext gRPC).
port = 8801

[tls]
insecure = true

[switches]
insecure_switch = true
CONFIG
    ;;
  secure)
    : "${RMS_SWITCH_SANS:?RMS_SWITCH_SANS is required in secure mode}"
    install -d -m 0700 "$pki"
    if [ ! -f "$pki/ca.pem" ]; then
      openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 365 \
        -subj "/CN=NVLink lab CA" -keyout "$pki/ca.key" -out "$pki/ca.pem" \
        -addext "basicConstraints=critical,CA:TRUE" \
        -addext "keyUsage=critical,keyCertSign,cRLSign" 2>/dev/null
      issue switch "/CN=nvlink-switch" \
        "basicConstraints=CA:FALSE
keyUsage=critical,digitalSignature
extendedKeyUsage=serverAuth,clientAuth
subjectAltName=$RMS_SWITCH_SANS"
      issue rms "/CN=rack-management-service" \
        "basicConstraints=CA:FALSE
keyUsage=critical,digitalSignature
extendedKeyUsage=clientAuth
subjectAltName=URI:spiffe://nvlink-lab/rack-management-service"
    fi
    for root in switch-certs client-tls; do
      install -d -m 0700 "/etc/rms/$root/$domain"
      install -m 0644 "$pki/ca.pem" "/etc/rms/$root/$domain/ca.pem"
    done
    install -m 0644 "$pki/switch.pem" "/etc/rms/switch-certs/$domain/client.pem"
    install -m 0600 "$pki/switch.key" "/etc/rms/switch-certs/$domain/client.key"
    install -m 0644 "$pki/rms.pem" "/etc/rms/client-tls/$domain/client.pem"
    install -m 0600 "$pki/rms.key" "/etc/rms/client-tls/$domain/client.key"
    cat >/etc/rms/config.toml <<CONFIG
# Secure mode: switches are driven over mTLS with the lab PKI.
port = 8801

[tls]
insecure = true

[switches]
switch_cert_root = "/etc/rms/switch-certs"
client_tls_root = "/etc/rms/client-tls"
default_switch_domain = "$domain"
CONFIG
    ;;
  *)
    printf 'RMS_SWITCH_MODE must be insecure or secure, not %s\n' "$mode" >&2
    exit 1
    ;;
esac
systemctl restart rms.service
