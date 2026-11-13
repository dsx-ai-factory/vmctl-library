# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import textwrap
import unittest

import yaml

BUILD = Path(__file__).resolve().parents[2] / "build"
sys.path.insert(0, str(BUILD))
import rms_values  # noqa: E402

SITE = textwrap.dedent("""\
    [networks.admin]
    type = "admin"
    """)
RACK_PROFILE = textwrap.dedent("""\
    [rack_profiles.LAB_NVIDIA_NO_POWERSHELF]
    product_family = "gb200"
    """)


def core_values():
    return {
        "global": {"image": {"tag": "v1"}},
        "nico-api": {
            "componentManager": {"enabled": False, "nvSwitchUseStateController": True},
            "rms": {"enabled": False},
            "siteConfig": {"enabled": True, "nicoApiSiteConfig": SITE},
        },
    }


class CoreValuesTests(unittest.TestCase):
    def test_enables_switches_through_rms(self):
        api = rms_values.configure_core(core_values(), RACK_PROFILE, "nvswitch.lab.test")["nico-api"]
        self.assertEqual(api["componentManager"], {
            "enabled": True, "nvSwitchUseStateController": True, "nvSwitchBackend": "rms",
            "computeTrayBackend": "mock", "powerShelfBackend": "mock"})
        self.assertEqual(api["rms"], {"enabled": True})
        self.assertEqual(api["nvSwitchTls"]["nicoClient"], {
            "enabled": True, "uris": ["spiffe://nico.local/nico-system/sa/nico-api"]})

    def test_appends_switch_settings_then_the_site_overlay(self):
        text = rms_values.configure_core(
            core_values(), RACK_PROFILE, "nvswitch.lab.test")["nico-api"]["siteConfig"]["nicoApiSiteConfig"]
        self.assertTrue(text.startswith(SITE))
        self.assertEqual(rms_values.declared_tables(text), [
            "networks.admin", "switch_state_controller", "nvlink_config",
            "rack_profiles.LAB_NVIDIA_NO_POWERSHELF"])
        self.assertIn('nmx_c_tls_authority = "nvswitch.lab.test"\n', text)
        self.assertIn('switch_mtls_services = ["nvue_api", "scale_up_fabric_manager"]\n', text)
        self.assertTrue(text.endswith(RACK_PROFILE))

    def test_empty_overlay_adds_only_switch_settings(self):
        text = rms_values.configure_core(
            core_values(), "\n", "nvswitch.lab.test")["nico-api"]["siteConfig"]["nicoApiSiteConfig"]
        self.assertNotIn("Site configuration supplied", text)

    def test_overlay_cannot_set_owned_tables(self):
        with self.assertRaises(rms_values.ValuesError) as caught:
            rms_values.configure_core(core_values(), "[nvlink_config]\nenabled = false\n", "nvswitch.lab.test")
        self.assertEqual(str(caught.exception),
                         "site configuration overlay sets a table the RMS layer owns\n"
                         "  table: [nvlink_config]")

    def test_refuses_tables_the_site_already_declares(self):
        values = core_values()
        values["nico-api"]["siteConfig"]["nicoApiSiteConfig"] += "\n[switch_state_controller]\n"
        with self.assertRaises(rms_values.ValuesError) as caught:
            rms_values.configure_core(values, "", "nvswitch.lab.test")
        self.assertEqual(str(caught.exception),
                         "NICo site configuration already declares a table the RMS layer adds\n"
                         "  table: [switch_state_controller]")

    def test_rejects_a_domain_that_is_not_a_dns_name(self):
        with self.assertRaises(rms_values.ValuesError) as caught:
            rms_values.configure_core(core_values(), "", "NVSwitch Lab")
        self.assertEqual(str(caught.exception),
                         "switch DNS domain is not a lowercase DNS name\n"
                         "  switch DNS domain: 'NVSwitch Lab'")

    def test_requires_site_config_text(self):
        values = core_values()
        del values["nico-api"]["siteConfig"]
        with self.assertRaises(rms_values.ValuesError) as caught:
            rms_values.configure_core(values, "", "nvswitch.lab.test")
        self.assertEqual(str(caught.exception),
                         "NICo core values have no nico-api.siteConfig.nicoApiSiteConfig text")


class RmsValuesTests(unittest.TestCase):
    UPSTREAM = "namespace: rack-manager\napiServer:\n  tls:\n    enabled: true\n"

    def test_drives_switches_over_mtls(self):
        values = yaml.safe_load(rms_values.configure_rms(self.UPSTREAM, "nvswitch.lab.test"))
        server = values["apiServer"]
        self.assertFalse(server["insecureSwitch"])
        self.assertEqual(server["dnsDomain"], "nvswitch.lab.test")
        self.assertEqual(server["tls"], {"enabled": True})
        self.assertEqual(server["switchCertCertificates"],
                         [{"domain": "site-wide", "secret": "rms-switch-cert-material"}])
        self.assertEqual(server["clientTlsCertificates"][0]["secret"], "rms-nmxc-client-certificate")

    def test_renewal_window_is_shorter_than_vault_issued_lifetime(self):
        upstream = ("certificates:\n  enabled: true\n"
                    "  issuerRef:\n    name: vault-nico-issuer\n"
                    "  duration: 8760h0m0s\n  renewBefore: 720h0m0s\n\n" + self.UPSTREAM)
        values = yaml.safe_load(rms_values.configure_rms(upstream, "nvswitch.lab.test"))
        cert = values["certificates"]
        self.assertEqual(cert["renewBefore"], "168h0m0s")
        self.assertLess(168, 30 * 24)
        self.assertTrue(cert["enabled"])
        self.assertEqual(cert["issuerRef"], {"name": "vault-nico-issuer"})
        self.assertEqual(cert["duration"], "8760h0m0s")

    def test_refuses_to_configure_twice(self):
        once = rms_values.configure_rms(self.UPSTREAM, "nvswitch.lab.test")
        with self.assertRaises(rms_values.ValuesError):
            rms_values.configure_rms(once, "nvswitch.lab.test")


class PrepareWrapperTests(unittest.TestCase):
    def run_wrapper(self, base_code):
        directory = Path(self.enterContext(tempfile.TemporaryDirectory()))
        layer = directory / "layer"
        layer.mkdir()
        (layer / "rms_values.py").write_text((BUILD / "rms_values.py").read_text())
        (layer / "site-config.toml").write_text(RACK_PROFILE)
        (layer / "switch-dns-domain").write_text("nvswitch.lab.test\n")
        base = directory / "base.py"
        base.write_text(base_code)
        output = directory / "values.yaml"
        result = subprocess.run(
            [sys.executable, str(BUILD / "prepare-core-values.py"),
             "source.yaml", str(output), "registry", "tag", "arm64"],
            env={**os.environ, "VM_NICO_RMS_LAYER_DIR": str(layer),
                 "VM_NICO_RMS_BASE_PREPARE_COMMAND": str(base)},
            capture_output=True, text=True, check=False)
        return result, output

    def test_prepares_as_the_parent_then_adds_rms(self):
        result, output = self.run_wrapper(
            "import sys, yaml\n"
            f"values = {core_values()!r}\n"
            "values['global']['args'] = sys.argv[1:]\n"
            "open(sys.argv[2], 'w').write(yaml.safe_dump(values))\n")
        self.assertEqual(result.returncode, 0, result.stderr)
        values = yaml.safe_load(output.read_text())
        self.assertEqual(values["global"]["args"],
                         ["source.yaml", str(output), "registry", "tag", "arm64"])
        self.assertTrue(values["nico-api"]["rms"]["enabled"])
        self.assertIn("[rack_profiles.LAB_NVIDIA_NO_POWERSHELF]",
                      values["nico-api"]["siteConfig"]["nicoApiSiteConfig"])

    def test_parent_failure_stops_preparation(self):
        result, output = self.run_wrapper("import sys\nsys.exit(3)\n")
        self.assertEqual(result.returncode, 3)
        self.assertFalse(output.exists())


if __name__ == "__main__":
    unittest.main()
