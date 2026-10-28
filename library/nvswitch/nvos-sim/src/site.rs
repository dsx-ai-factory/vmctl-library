// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! The switch tray's identity and the NVLink domain it serves.
//!
//! A deployment supplies the tray's rack placement and, once compute trays
//! are cabled to it, the GPUs of the domain. Everything else NVOS reports is
//! derived from these values, so a restart with the same inputs presents the
//! same switch.

use std::fs;
use std::path::{Path, PathBuf};

use nmxc_mock::{SimComputeNode, SimDomain, SimGpu, SimSwitch};
use serde::Deserialize;
use uuid::Uuid;

/// Where the tray sits and what the NVLink domain contains.
#[derive(Clone, Debug)]
pub struct Site {
    /// The rack chassis serial NVOS reports as `chassis-sn`.
    pub chassis_serial: String,
    /// The switch tray's own serial number.
    pub switch_serial: String,
    /// The rack slot the tray occupies.
    pub slot_number: u32,
    /// The tray's index among the rack's switch trays; RMS elects the tray
    /// with the lowest index as the fabric manager primary.
    pub tray_index: u32,
    /// The rack topology identifier NVOS reports as `topology-id`.
    pub topology_id: u32,
    /// NVSwitch ASICs on the tray.
    pub asics: u32,
    /// The NVLink domain UUID NMX-C reports in every response header.
    pub domain_uuid: Uuid,
    /// The compute trays cabled to the domain and their GPUs.
    pub compute_nodes: Vec<SimComputeNode>,
    /// The switch NIC each cabled GPU's NVLink traffic arrives on.
    pub gpu_links: Vec<GpuLink>,
}

/// The switch side of one GPU's NVLink cabling. Each GPU has its own link to
/// the switch, as each GB200 GPU has its own NVLinks.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct GpuLink {
    pub tray_index: u32,
    pub module_id: u32,
    /// The GPU's fabric GUID, its NMX-C uid.
    pub uid: u64,
    /// MAC of the switch NIC cabled to the GPU, lowercase.
    pub mac: String,
}

impl GpuLink {
    /// The name the switch gives the link interface, such as `nvl3g2`.
    pub fn interface(&self) -> String {
        format!("nvl{}g{}", self.tray_index, self.module_id)
    }
}

/// The compute trays of an inventory and their cabling.
#[derive(Clone, Debug, Default)]
pub struct Inventory {
    pub compute_nodes: Vec<SimComputeNode>,
    pub gpu_links: Vec<GpuLink>,
}

impl Site {
    /// The domain UUID a tray reports when the deployment does not choose one:
    /// stable for a chassis, so every tray of a rack agrees on it.
    pub fn default_domain_uuid(chassis_serial: &str) -> Uuid {
        Uuid::new_v5(
            &Uuid::NAMESPACE_OID,
            format!("nvos-sim/{chassis_serial}").as_bytes(),
        )
    }

    /// The single NMX-C domain this tray serves.
    pub fn domain(&self) -> SimDomain {
        SimDomain {
            key: self.chassis_serial.clone(),
            domain_uuid: self.domain_uuid,
            nvos_ips: Vec::new(),
            switches: vec![SimSwitch {
                chassis_serial: self.chassis_serial.clone(),
                slot_number: self.slot_number,
                tray_index: self.tray_index,
                num_switches: self.asics,
            }],
            compute_nodes: self.compute_nodes.clone(),
        }
    }
}

/// The longest rack chassis serial a GB200 compute tray's GPUs report through
/// NVML; every tray of a rack shares the serial, so the switch tray's must fit.
pub const CHASSIS_SERIAL_MAX: usize = 13;

/// A rack chassis serial the GPUs of the rack could not report.
#[derive(Debug, thiserror::Error)]
#[error(
    "rack chassis serial does not fit the GPUs' platform info\n  chassis serial: {serial:?}\n  expected: 1 to {CHASSIS_SERIAL_MAX} printable ASCII characters\n  hint: give every tray of the rack the same serial of at most {CHASSIS_SERIAL_MAX} characters"
)]
pub struct ChassisSerialError {
    pub serial: String,
}

/// Accepts a rack chassis serial that the rack's GPUs can report unchanged.
pub fn parse_chassis_serial(serial: &str) -> Result<String, ChassisSerialError> {
    let fits = !serial.is_empty()
        && serial.len() <= CHASSIS_SERIAL_MAX
        && serial.bytes().all(|byte| byte.is_ascii_graphic());
    if !fits {
        return Err(ChassisSerialError {
            serial: serial.to_owned(),
        });
    }
    Ok(serial.to_owned())
}

/// A failure to read the domain inventory.
#[derive(Debug, thiserror::Error)]
pub enum InventoryError {
    #[error(
        "cannot read NVLink domain inventory\n  inventory path: {path}\n  system error: {source}"
    )]
    Read {
        path: PathBuf,
        #[source]
        source: std::io::Error,
    },
    #[error(
        "NVLink domain inventory is not valid JSON\n  inventory path: {path}\n  system error: {source}"
    )]
    Parse {
        path: PathBuf,
        #[source]
        source: serde_json::Error,
    },
    #[error(
        "NVLink domain inventory lists a GPU twice\n  inventory path: {path}\n  GPU uid: {uid:#018x}"
    )]
    DuplicateGpu { path: PathBuf, uid: u64 },
    #[error(
        "NVLink domain inventory has an invalid link MAC\n  inventory path: {path}\n  compute tray index: {tray_index}\n  GPU module id: {module_id}\n  link mac: {mac}"
    )]
    InvalidLinkMac {
        path: PathBuf,
        tray_index: u32,
        module_id: u32,
        mac: String,
    },
    #[error(
        "NVLink domain inventory cables two GPUs to the same switch NIC\n  inventory path: {path}\n  link mac: {mac}"
    )]
    DuplicateLinkMac { path: PathBuf, mac: String },
    #[error(
        "NVLink domain inventory cables two GPUs with the same tray and module\n  inventory path: {path}\n  compute tray index: {tray_index}\n  GPU module id: {module_id}"
    )]
    DuplicateGpuLink {
        path: PathBuf,
        tray_index: u32,
        module_id: u32,
    },
}

/// The inventory file: the compute trays cabled to this NVLink domain.
#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
struct InventoryFile {
    #[serde(default)]
    compute_nodes: Vec<ComputeNodeEntry>,
}

#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
struct ComputeNodeEntry {
    chassis_serial: String,
    slot_number: u32,
    tray_index: u32,
    #[serde(default)]
    host_id: u32,
    gpus: Vec<GpuEntry>,
}

#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
struct GpuEntry {
    /// The GPU fabric GUID, as `nvidia-smi` reports `platform.gpu_fabric_guid`:
    /// a `0x`-prefixed hexadecimal string or a plain number.
    #[serde(deserialize_with = "fabric_guid")]
    uid: u64,
    module_id: u32,
    /// MAC of the switch NIC cabled to this GPU; omitted when the GPU's
    /// NVLink traffic is not simulated.
    #[serde(default)]
    link_mac: Option<String>,
}

fn fabric_guid<'de, D: serde::Deserializer<'de>>(deserializer: D) -> Result<u64, D::Error> {
    #[derive(Deserialize)]
    #[serde(untagged)]
    enum Guid {
        Number(u64),
        Text(String),
    }
    match Guid::deserialize(deserializer)? {
        Guid::Number(uid) => Ok(uid),
        Guid::Text(text) => {
            let parsed = match text.strip_prefix("0x").or_else(|| text.strip_prefix("0X")) {
                Some(hex) => u64::from_str_radix(hex, 16),
                None => text.parse(),
            };
            parsed.map_err(|_| {
                serde::de::Error::custom(format!(
                    "GPU fabric GUID {text:?} is neither 0x-prefixed hexadecimal nor decimal"
                ))
            })
        }
    }
}

/// Reads the compute trays of the domain from `path`.
pub fn read_inventory(path: &Path) -> Result<Inventory, InventoryError> {
    let text = fs::read_to_string(path).map_err(|source| InventoryError::Read {
        path: path.to_path_buf(),
        source,
    })?;
    parse_inventory(path, &text)
}

/// Parses an inventory; `path` names its source in diagnostics.
pub fn parse_inventory(path: &Path, text: &str) -> Result<Inventory, InventoryError> {
    let file: InventoryFile =
        serde_json::from_str(text).map_err(|source| InventoryError::Parse {
            path: path.to_path_buf(),
            source,
        })?;
    let mut seen = std::collections::BTreeSet::new();
    let mut macs = std::collections::BTreeSet::new();
    let mut cabled = std::collections::BTreeSet::new();
    let mut nodes = Vec::with_capacity(file.compute_nodes.len());
    let mut gpu_links = Vec::new();
    for node in file.compute_nodes {
        let mut gpus = Vec::with_capacity(node.gpus.len());
        for gpu in node.gpus {
            if !seen.insert(gpu.uid) {
                return Err(InventoryError::DuplicateGpu {
                    path: path.to_path_buf(),
                    uid: gpu.uid,
                });
            }
            if let Some(mac) = &gpu.link_mac {
                let canonical =
                    canonical_mac(mac).ok_or_else(|| InventoryError::InvalidLinkMac {
                        path: path.to_path_buf(),
                        tray_index: node.tray_index,
                        module_id: gpu.module_id,
                        mac: mac.clone(),
                    })?;
                if !macs.insert(canonical.clone()) {
                    return Err(InventoryError::DuplicateLinkMac {
                        path: path.to_path_buf(),
                        mac: canonical,
                    });
                }
                if !cabled.insert((node.tray_index, gpu.module_id)) {
                    return Err(InventoryError::DuplicateGpuLink {
                        path: path.to_path_buf(),
                        tray_index: node.tray_index,
                        module_id: gpu.module_id,
                    });
                }
                gpu_links.push(GpuLink {
                    tray_index: node.tray_index,
                    module_id: gpu.module_id,
                    uid: gpu.uid,
                    mac: canonical,
                });
            }
            gpus.push(SimGpu {
                uid: gpu.uid,
                module_id: gpu.module_id,
            });
        }
        nodes.push(SimComputeNode {
            chassis_serial: node.chassis_serial,
            slot_number: node.slot_number,
            tray_index: node.tray_index,
            host_id: node.host_id,
            gpus,
        });
    }
    Ok(Inventory {
        compute_nodes: nodes,
        gpu_links,
    })
}

/// A MAC address as six colon-separated lowercase hex octets.
fn canonical_mac(text: &str) -> Option<String> {
    let octets: Vec<&str> = text.split(':').collect();
    let valid = octets.len() == 6
        && octets
            .iter()
            .all(|octet| octet.len() == 2 && octet.chars().all(|c| c.is_ascii_hexdigit()));
    valid.then(|| text.to_ascii_lowercase())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn parse(text: &str) -> Result<Vec<SimComputeNode>, InventoryError> {
        parse_inventory(Path::new("inventory.json"), text).map(|inventory| inventory.compute_nodes)
    }

    #[test]
    fn reads_hex_and_decimal_fabric_guids() {
        let nodes = parse(
            r#"{"compute_nodes":[{"chassis_serial":"RACK1","slot_number":3,"tray_index":2,
                "gpus":[{"uid":"0x00000a1b2c3d4e01","module_id":1},{"uid":42,"module_id":2}]}]}"#,
        )
        .unwrap();
        assert_eq!(nodes.len(), 1);
        assert_eq!(nodes[0].host_id, 0);
        let uids: Vec<u64> = nodes[0].gpus.iter().map(|gpu| gpu.uid).collect();
        assert_eq!(uids, vec![0x0a1b_2c3d_4e01, 42]);
    }

    #[test]
    fn rejects_duplicate_gpus_across_trays() {
        let error = parse(
            r#"{"compute_nodes":[
                {"chassis_serial":"R","slot_number":1,"tray_index":0,"gpus":[{"uid":7,"module_id":1}]},
                {"chassis_serial":"R","slot_number":2,"tray_index":1,"gpus":[{"uid":"0x7","module_id":1}]}]}"#,
        )
        .unwrap_err();
        assert_eq!(
            error.to_string(),
            "NVLink domain inventory lists a GPU twice\n  inventory path: inventory.json\n  GPU uid: 0x0000000000000007"
        );
    }

    #[test]
    fn rejects_malformed_fabric_guid() {
        let error = parse(
            r#"{"compute_nodes":[{"chassis_serial":"R","slot_number":1,"tray_index":0,
                "gpus":[{"uid":"0xnothex","module_id":1}]}]}"#,
        )
        .unwrap_err();
        assert!(matches!(error, InventoryError::Parse { .. }), "{error}");
    }

    #[test]
    fn cabled_gpus_name_their_switch_links() {
        let inventory = parse_inventory(
            Path::new("inventory.json"),
            r#"{"compute_nodes":[{"chassis_serial":"R","slot_number":3,"tray_index":2,
                "gpus":[{"uid":7,"module_id":1,"link_mac":"02:AA:00:00:00:02"},
                        {"uid":8,"module_id":2}]},
                {"chassis_serial":"R","slot_number":4,"tray_index":3,"gpus":[]}]}"#,
        )
        .unwrap();
        assert_eq!(
            inventory.gpu_links,
            vec![GpuLink {
                tray_index: 2,
                module_id: 1,
                uid: 7,
                mac: "02:aa:00:00:00:02".into(),
            }]
        );
        assert_eq!(inventory.gpu_links[0].interface(), "nvl2g1");
    }

    #[test]
    fn rejects_bad_gpu_cabling() {
        for (gpus, message) in [
            (
                r#"{"uid":7,"module_id":1,"link_mac":"02:aa:00"}"#,
                "NVLink domain inventory has an invalid link MAC\n  inventory path: inventory.json\n  compute tray index: 2\n  GPU module id: 1\n  link mac: 02:aa:00",
            ),
            (
                r#"{"uid":7,"module_id":1,"link_mac":"02:aa:00:00:00:02"},{"uid":8,"module_id":2,"link_mac":"02:AA:00:00:00:02"}"#,
                "NVLink domain inventory cables two GPUs to the same switch NIC\n  inventory path: inventory.json\n  link mac: 02:aa:00:00:00:02",
            ),
            (
                r#"{"uid":7,"module_id":1,"link_mac":"02:aa:00:00:00:02"},{"uid":8,"module_id":1,"link_mac":"02:aa:00:00:00:03"}"#,
                "NVLink domain inventory cables two GPUs with the same tray and module\n  inventory path: inventory.json\n  compute tray index: 2\n  GPU module id: 1",
            ),
        ] {
            let text = format!(
                r#"{{"compute_nodes":[{{"chassis_serial":"R","slot_number":3,"tray_index":2,"gpus":[{gpus}]}}]}}"#
            );
            let error = parse_inventory(Path::new("inventory.json"), &text).unwrap_err();
            assert_eq!(error.to_string(), message);
        }
    }

    #[test]
    fn tray_level_link_mac_is_rejected() {
        // Links are per GPU; a tray-level link MAC is from the old layout.
        let error = parse(
            r#"{"compute_nodes":[{"chassis_serial":"R","slot_number":3,"tray_index":2,
                "link_mac":"02:aa:00:00:00:02","gpus":[]}]}"#,
        )
        .unwrap_err();
        assert!(matches!(error, InventoryError::Parse { .. }), "{error}");
    }

    #[test]
    fn empty_inventory_is_a_domain_without_gpus() {
        assert!(parse("{}").unwrap().is_empty());
    }

    #[test]
    fn chassis_serial_fits_the_gpus_platform_info() {
        assert_eq!(
            parse_chassis_serial("NVSIMCHASSIS0").unwrap(),
            "NVSIMCHASSIS0"
        );
        assert_eq!(parse_chassis_serial("1823224012").unwrap(), "1823224012");
        for serial in ["", "NVSIM-CHASSIS-0", "RACK 1", "R\u{e9}"] {
            assert!(parse_chassis_serial(serial).is_err(), "{serial:?}");
        }
        assert_eq!(
            parse_chassis_serial("NVSIM-CHASSIS-0")
                .unwrap_err()
                .to_string(),
            "rack chassis serial does not fit the GPUs' platform info\n  \
             chassis serial: \"NVSIM-CHASSIS-0\"\n  \
             expected: 1 to 13 printable ASCII characters\n  \
             hint: give every tray of the rack the same serial of at most 13 characters"
        );
    }

    #[test]
    fn default_domain_uuid_is_stable_per_chassis() {
        assert_eq!(
            Site::default_domain_uuid("RACK1"),
            Site::default_domain_uuid("RACK1")
        );
        assert_ne!(
            Site::default_domain_uuid("RACK1"),
            Site::default_domain_uuid("RACK2")
        );
    }
}
