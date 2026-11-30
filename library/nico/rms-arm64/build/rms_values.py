#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Turn a NICo control plane's Helm values into an RMS-managed site's.

core VALUES SITE_CONFIG DNS_DOMAIN
    Edit the NICo core values the control plane prepared for this boot:
    enable the component manager with switches through RMS, NICo's RMS
    client, and NICo's own NVSwitch client identity. Append to the site
    configuration the switch mTLS services, NMX-C over mTLS (verifying
    switches as DNS_DOMAIN), and the site's own TOML from SITE_CONFIG.

rms VALUES DNS_DOMAIN
    Edit NICo's rack-manager values so RMS drives switches over mTLS with
    Vault-issued material, installing the switch identity DNS_DOMAIN.
"""
from pathlib import Path
import re
import sys

import yaml

# NICo's SPIFFE identity, which its NVSwitch client certificate carries.
NICO_API_IDENTITY = "spiffe://nico.local/nico-system/sa/nico-api"
NVSWITCH_CLIENT_MOUNT = "/var/run/secrets/nvswitch-client"
# Tables this layer owns in the site configuration.
OWNED_TABLES = ("switch_state_controller", "nvlink_config")
DNS_NAME = re.compile(r"^(?=.{1,253}$)[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$")


class ValuesError(ValueError):
    """Values this layer cannot edit, with the condition that failed."""


def check_dns_domain(domain):
    if not DNS_NAME.match(domain):
        raise ValuesError(
            "switch DNS domain is not a lowercase DNS name\n"
            f"  switch DNS domain: {domain!r}")


def switch_site_config(domain):
    """The site configuration for switches managed through RMS over mTLS."""
    return (
        "\n"
        "# Added by library/nico/rms-arm64: RMS installs certificates for NVUE and\n"
        "# the NMX controller; NICo reaches NMX-C with its own client identity.\n"
        "[switch_state_controller]\n"
        'switch_mtls_services = ["nvue_api", "scale_up_fabric_manager"]\n'
        "\n"
        "[nvlink_config]\n"
        "enabled = true\n"
        "allow_insecure = false\n"
        'monitor_run_interval = "30s"\n'
        f'nmx_c_tls_ca_cert_path = "{NVSWITCH_CLIENT_MOUNT}/ca.crt"\n'
        f'nmx_c_tls_client_cert_path = "{NVSWITCH_CLIENT_MOUNT}/tls.crt"\n'
        f'nmx_c_tls_client_key_path = "{NVSWITCH_CLIENT_MOUNT}/tls.key"\n'
        f'nmx_c_tls_authority = "{domain}"\n'
    )


def declared_tables(toml):
    """Top-level table names a TOML document declares, in order."""
    return [match.group(1).strip() for match in
            re.finditer(r"^\s*\[([^\[\]]+)\]\s*(?:#.*)?$", toml, re.MULTILINE)]


def configure_core(values, site_config, domain):
    """Returns NICo core values for an RMS-managed site."""
    check_dns_domain(domain)
    api = values.get("nico-api")
    if not isinstance(api, dict):
        raise ValuesError("NICo core values have no nico-api section")
    site = api.get("siteConfig")
    if not isinstance(site, dict) or not isinstance(site.get("nicoApiSiteConfig"), str):
        raise ValuesError("NICo core values have no nico-api.siteConfig.nicoApiSiteConfig text")
    existing = declared_tables(site["nicoApiSiteConfig"])
    for table in declared_tables(site_config):
        if table in OWNED_TABLES:
            raise ValuesError(
                "site configuration overlay sets a table the RMS layer owns\n"
                f"  table: [{table}]")
    for table in OWNED_TABLES + tuple(declared_tables(site_config)):
        if table in existing:
            raise ValuesError(
                "NICo site configuration already declares a table the RMS layer adds\n"
                f"  table: [{table}]")
    api["componentManager"] = {
        **(api.get("componentManager") or {}),
        "enabled": True,
        "nvSwitchBackend": "rms",
        # The lab's compute trays and power shelves are not RMS-managed.
        "computeTrayBackend": "mock",
        "powerShelfBackend": "mock",
    }
    api["rms"] = {**(api.get("rms") or {}), "enabled": True}
    tls = api.setdefault("nvSwitchTls", {})
    tls["nicoClient"] = {**(tls.get("nicoClient") or {}),
                         "enabled": True, "uris": [NICO_API_IDENTITY]}
    text = site["nicoApiSiteConfig"].rstrip("\n") + "\n" + switch_site_config(domain)
    if site_config.strip():
        text += "\n# Site configuration supplied to library/nico/rms-arm64.\n"
        text += site_config.rstrip("\n") + "\n"
    site["nicoApiSiteConfig"] = text
    return values


RMS_ANCHOR = "apiServer:\n"


def configure_rms(text, domain):
    """Returns rack-manager values text that drives switches over mTLS."""
    check_dns_domain(domain)
    if len(re.findall(r"^apiServer:\n", text, re.MULTILINE)) != 1:
        raise ValuesError("expected exactly one top-level apiServer block in rms.yaml")
    if "switchCertCertificates" in text:
        raise ValuesError("rms.yaml already configures switch certificates")
    settings = (
        "apiServer:\n"
        "  # library/nico/rms-arm64: drive switches over mTLS with Vault-issued material.\n"
        "  insecureSwitch: false\n"
        f"  dnsDomain: {domain}\n"
        "  defaultSwitchDomain: site-wide\n"
        "  switchCertCertificates:\n"
        "    - domain: site-wide\n"
        "      secret: rms-switch-cert-material\n"
        "  clientTlsCertificates:\n"
        "    - domain: site-wide\n"
        "      secret: rms-nmxc-client-certificate\n"
        "      # Switches check only that RMS's certificate chains to the site CA.\n"
        "      certificate:\n"
        "        dnsNames:\n"
        "          - rms-api-server.rack-manager.svc.cluster.local\n"
    )
    # The lab Vault issuer caps certificates at 30 days, regardless of the
    # requested duration. A 30-day renewal lead would cause immediate renewal.
    match = re.search(r"^certificates:\n(?:[ \t].*\n|\n)*", text, re.MULTILINE)
    if match:
        block = yaml.safe_load(match.group())
        block["certificates"]["renewBefore"] = "168h0m0s"
        text = text[:match.start()] + yaml.safe_dump(block, sort_keys=False) + text[match.end():]
    else:
        text += "\ncertificates:\n  renewBefore: 168h0m0s\n"
    return re.sub(r"^apiServer:\n", lambda _: settings, text, count=1, flags=re.MULTILINE)


def main(argv):
    if len(argv) == 5 and argv[1] == "core":
        path, overlay, domain = Path(argv[2]), Path(argv[3]), argv[4]
        values = yaml.safe_load(path.read_text(encoding="utf-8"))
        if not isinstance(values, dict):
            raise ValuesError("NICo core values are not a mapping")
        configured = configure_core(values, overlay.read_text(encoding="utf-8"), domain)
        path.write_text(yaml.safe_dump(configured, sort_keys=False), encoding="utf-8")
    elif len(argv) == 4 and argv[1] == "rms":
        path, domain = Path(argv[2]), argv[3]
        path.write_text(configure_rms(path.read_text(encoding="utf-8"), domain), encoding="utf-8")
    else:
        print(f"usage: {argv[0]} core VALUES SITE_CONFIG DNS_DOMAIN\n"
              f"       {argv[0]} rms VALUES DNS_DOMAIN", file=sys.stderr)
        return 2
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv))
    except (OSError, ValueError, yaml.YAMLError) as error:
        print(f"cannot configure NICo values for RMS\n  {str(error).replace(chr(10), chr(10) + '  ')}",
              file=sys.stderr)
        sys.exit(1)
