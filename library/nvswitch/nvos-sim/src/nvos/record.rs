// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! What NVOS keeps across reboots.
//!
//! As on a real switch, the saved (startup) configuration survives a reboot
//! and applied-but-unsaved configuration does not. Accounts, cluster
//! application manager settings and imported certificates persist as soon as
//! they change.

use std::collections::BTreeMap;

use serde::{Deserialize, Serialize};
use serde_json::{Value, json};

use super::accounts::Accounts;

/// NVOS's durable state.
#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct NvosRecord {
    /// The saved configuration tree.
    pub startup: Value,
    pub accounts: Accounts,
    /// Manager settings of each cluster application, by application name.
    pub managers: BTreeMap<String, Manager>,
    /// Imported entity certificates, by NVOS certificate id.
    #[serde(default)]
    pub certificates: BTreeMap<String, StoredCertificate>,
    /// Imported CA certificates, by NVOS certificate id.
    #[serde(default)]
    pub ca_certificates: BTreeMap<String, StoredCaCertificate>,
}

impl NvosRecord {
    /// The state of a factory-fresh switch with the given accounts.
    pub fn factory(accounts: Accounts) -> Self {
        Self {
            startup: factory_config(),
            accounts,
            managers: CLUSTER_APPS
                .iter()
                .map(|app| (app.to_string(), Manager::default()))
                .collect(),
            certificates: BTreeMap::new(),
            ca_certificates: BTreeMap::new(),
        }
    }
}

/// The cluster applications an NVLink switch tray runs.
pub const CLUSTER_APPS: [&str; 2] = ["nmx-controller", "nmx-telemetry"];

/// The configuration NVOS ships with.
pub fn factory_config() -> Value {
    json!({
        "system": {
            "api": {"state": "enabled", "port": 443, "certificate": SELF_SIGNED, "mtls": {}},
            "gnmi-server": {"state": "disabled", "port": 9339, "certificate": SELF_SIGNED, "mtls": {}},
        },
        "cluster": {
            "state": "disabled",
            "node": {"primary": {"server": {}}, "secondary": {"server": {}}},
        },
    })
}

/// The certificate NVOS serves before one is configured.
pub const SELF_SIGNED: &str = "self-signed";

/// How a cluster application exposes its gRPC service to external clients.
#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct Manager {
    /// `enabled` opens the service to external clients.
    pub state: ManagerState,
    pub encryption: Encryption,
    /// Bound certificate id; empty when none is bound.
    #[serde(default)]
    pub certificate: String,
    /// Bound CA certificate id; empty when none is bound.
    #[serde(default)]
    pub ca_certificate: String,
}

impl Default for Manager {
    fn default() -> Self {
        Self {
            state: ManagerState::Disabled,
            encryption: Encryption::Disabled,
            certificate: String::new(),
            ca_certificate: String::new(),
        }
    }
}

#[derive(Clone, Copy, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(rename_all = "lowercase")]
pub enum ManagerState {
    Enabled,
    Disabled,
}

impl ManagerState {
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Enabled => "enabled",
            Self::Disabled => "disabled",
        }
    }
}

/// Transport security of a cluster application's gRPC service.
#[derive(Clone, Copy, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(rename_all = "lowercase")]
pub enum Encryption {
    Disabled,
    Tls,
    Mtls,
}

impl Encryption {
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Disabled => "disabled",
            Self::Tls => "tls",
            Self::Mtls => "mtls",
        }
    }

    pub fn parse(text: &str) -> Option<Self> {
        match text {
            "disabled" => Some(Self::Disabled),
            "tls" => Some(Self::Tls),
            "mtls" => Some(Self::Mtls),
            _ => None,
        }
    }
}

/// An imported entity certificate and its private key, as PEM.
#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct StoredCertificate {
    pub chain_pem: String,
    pub key_pem: String,
}

/// An imported CA certificate, as PEM.
#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct StoredCaCertificate {
    pub pem: String,
}
