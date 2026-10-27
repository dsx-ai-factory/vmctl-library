// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! The NVLink data path: partitions decide which GPUs can reach each other.
//!
//! Each compute tray connects to the switch over one link, a NIC of the
//! switch VM identified by MAC. Every GPU on the tray uses its own VLAN on
//! that link, numbered `VLAN_BASE + module_id`. The switch keeps one bridge
//! per NMX-C partition and attaches the VLAN interfaces of exactly that
//! partition's GPUs, so traffic crosses only between GPUs of one partition.
//! A GPU in no partition is detached and reaches nothing.
//!
//! The switch never forwards a frame back down the link it arrived on. The
//! network between a tray and the switch does not separate VLANs, so a frame
//! hairpinned onto another VLAN of its own link would teach that network the
//! sender's MAC on the switch side and cut the tray off. GPUs of one tray
//! reach each other inside the tray, as its VM's own interfaces.

use std::collections::{BTreeMap, BTreeSet};
use std::time::Duration;

use serde::Deserialize;
use tokio::process::Command;
use tokio::sync::watch;

use crate::site::TrayLink;
use crate::store::PartitionRecord;

/// How often the data path is re-checked without a partition change, so
/// interfaces changed behind the switch's back are repaired.
const RESYNC: Duration = Duration::from_secs(15);

/// The VLAN of GPU module 1; module `n` uses `VLAN_BASE + n`.
pub const VLAN_BASE: u16 = 100;

/// Where a GPU's traffic enters the switch.
#[derive(Clone, Debug, PartialEq, Eq, PartialOrd, Ord)]
pub struct GpuPort {
    /// The switch-side link interface of the GPU's compute tray.
    pub link: String,
    pub vlan: u16,
}

impl GpuPort {
    /// The VLAN interface name, such as `nvl3.101`.
    pub fn interface(&self) -> String {
        format!("{}.{}", self.link, self.vlan)
    }
}

/// The nftables table that keeps the switch from hairpinning frames.
pub const HAIRPIN_TABLE: &str = "nvos_datapath";

/// The nftables script that drops bridged frames between VLAN interfaces of
/// the same tray link. Applying it replaces any previous version atomically.
pub fn hairpin_rules(ports: &BTreeMap<u64, GpuPort>) -> String {
    let mut by_link: BTreeMap<&str, BTreeSet<String>> = BTreeMap::new();
    for port in ports.values() {
        by_link
            .entry(port.link.as_str())
            .or_default()
            .insert(port.interface());
    }
    let mut script = format!(
        "table bridge {HAIRPIN_TABLE} {{}}\ndelete table bridge {HAIRPIN_TABLE}\ntable bridge {HAIRPIN_TABLE} {{\n  chain forward {{\n    type filter hook forward priority 0; policy accept;\n"
    );
    for interfaces in by_link.values() {
        let set = interfaces
            .iter()
            .map(|name| format!("\"{name}\""))
            .collect::<Vec<_>>()
            .join(", ");
        script.push_str(&format!(
            "    iifname {{ {set} }} oifname {{ {set} }} drop\n"
        ));
    }
    script.push_str("  }\n}\n");
    script
}

/// The bridge name of a partition. Linux interface names are limited to 15
/// bytes; partition IDs are at most five digits.
pub fn bridge(partition_id: u32) -> String {
    format!("nvpart{partition_id}")
}

/// What the data path should look like: each partition's bridge and the GPU
/// VLAN interfaces attached to it.
#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct Plan {
    pub bridges: BTreeMap<String, BTreeSet<String>>,
    /// Every GPU VLAN interface the switch manages, attached or not.
    pub interfaces: BTreeSet<GpuPort>,
}

/// Plans the data path for `partitions`, given each GPU's port. GPUs of a
/// partition with no known port are skipped: their trays are not cabled.
pub fn plan(partitions: &[PartitionRecord], ports: &BTreeMap<u64, GpuPort>) -> Plan {
    let mut bridges = BTreeMap::new();
    for partition in partitions {
        let members: BTreeSet<String> = partition
            .gpu_uids
            .iter()
            .filter_map(|uid| ports.get(uid))
            .map(GpuPort::interface)
            .collect();
        if !members.is_empty() {
            bridges.insert(bridge(partition.id), members);
        }
    }
    Plan {
        bridges,
        interfaces: ports.values().cloned().collect(),
    }
}

/// One change to the switch's interfaces.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Step {
    CreateVlan(GpuPort),
    CreateBridge(String),
    Attach { interface: String, bridge: String },
    Detach { interface: String },
    DeleteBridge(String),
}

impl Step {
    /// The `ip` command arguments that make the change.
    pub fn ip_arguments(&self) -> Vec<String> {
        let words: Vec<&str> = match self {
            Self::CreateVlan(port) => {
                return vec![
                    "link".into(),
                    "add".into(),
                    "link".into(),
                    port.link.clone(),
                    "name".into(),
                    port.interface(),
                    "up".into(),
                    "type".into(),
                    "vlan".into(),
                    "id".into(),
                    port.vlan.to_string(),
                ];
            }
            Self::CreateBridge(name) => {
                return ["link", "add", name.as_str(), "up", "type", "bridge"]
                    .map(str::to_string)
                    .to_vec();
            }
            Self::Attach { interface, bridge } => {
                vec!["link", "set", interface, "master", bridge, "up"]
            }
            Self::Detach { interface } => vec!["link", "set", interface, "nomaster"],
            Self::DeleteBridge(name) => vec!["link", "del", name],
        };
        words.into_iter().map(str::to_string).collect()
    }
}

/// The interfaces as they are now: existing VLAN interfaces with the bridge
/// each is attached to, and existing partition bridges.
#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct Observed {
    pub vlans: BTreeMap<String, Option<String>>,
    pub bridges: BTreeSet<String>,
}

/// The changes that turn `observed` into `plan`, in an order that keeps
/// every intermediate state isolating: members leave a bridge before others
/// join, and bridges are removed once empty.
pub fn reconcile(plan: &Plan, observed: &Observed) -> Vec<Step> {
    let mut steps = Vec::new();
    let wanted: BTreeMap<&str, &str> = plan
        .bridges
        .iter()
        .flat_map(|(bridge, members)| {
            members
                .iter()
                .map(move |member| (member.as_str(), bridge.as_str()))
        })
        .collect();
    for port in &plan.interfaces {
        let name = port.interface();
        let current = observed.vlans.get(&name);
        let target = wanted.get(name.as_str()).copied();
        if let Some(Some(bridge)) = current
            && Some(bridge.as_str()) != target
        {
            steps.push(Step::Detach { interface: name });
        }
    }
    for bridge in &observed.bridges {
        if !plan.bridges.contains_key(bridge) {
            steps.push(Step::DeleteBridge(bridge.clone()));
        }
    }
    for bridge in plan.bridges.keys() {
        if !observed.bridges.contains(bridge) {
            steps.push(Step::CreateBridge(bridge.clone()));
        }
    }
    for port in &plan.interfaces {
        let name = port.interface();
        let current = observed.vlans.get(&name);
        if current.is_none() {
            steps.push(Step::CreateVlan(port.clone()));
        }
        if let Some(bridge) = wanted.get(name.as_str())
            && current.and_then(Option::as_deref) != Some(*bridge)
        {
            steps.push(Step::Attach {
                interface: name,
                bridge: (*bridge).to_string(),
            });
        }
    }
    steps
}

/// The GPU ports of the cabled compute trays, by fabric GUID.
pub fn gpu_ports(links: &[TrayLink]) -> BTreeMap<u64, GpuPort> {
    links
        .iter()
        .flat_map(|link| {
            link.gpus.iter().filter_map(move |(uid, module)| {
                let vlan = u16::try_from(*module).ok()?.checked_add(VLAN_BASE)?;
                Some((
                    *uid,
                    GpuPort {
                        link: link.interface(),
                        vlan,
                    },
                ))
            })
        })
        .collect()
}

/// A failure to read or change the switch's interfaces.
#[derive(Debug, thiserror::Error)]
pub enum DatapathError {
    #[error("cannot run {program}\n  arguments: {arguments}\n  system error: {source}")]
    Spawn {
        program: &'static str,
        arguments: String,
        #[source]
        source: std::io::Error,
    },
    #[error(
        "{program} failed\n  arguments: {arguments}\n  exit status: {status}\n  stderr: {stderr}"
    )]
    Command {
        program: &'static str,
        arguments: String,
        status: std::process::ExitStatus,
        stderr: String,
    },
    #[error("ip -json output is not understood\n  system error: {0}")]
    Parse(#[from] serde_json::Error),
    #[error(
        "NVLink link NIC is missing\n  expected interface: {interface}\n  link mac: {mac}\n  hint: cable the compute tray's NVLink network to the switch VM with this MAC"
    )]
    LinkMissing { interface: String, mac: String },
}

/// Keeps the data path matching the published partitions until the
/// controller stops. Failures are logged and retried.
pub async fn run(links: Vec<TrayLink>, mut partitions: watch::Receiver<Vec<PartitionRecord>>) {
    if links.is_empty() {
        tracing::info!("no compute trays are cabled; the NVLink data path is idle");
        return;
    }
    let ports = gpu_ports(&links);
    let rules = hairpin_rules(&ports);
    loop {
        let current = partitions.borrow_and_update().clone();
        match converge(&links, &ports, &rules, &current).await {
            Ok(0) => {}
            Ok(changes) => tracing::info!(changes, "NVLink data path converged"),
            Err(error) => tracing::warn!(%error, "NVLink data path not converged; retrying"),
        }
        tokio::select! {
            changed = partitions.changed() => if changed.is_err() { return },
            () = tokio::time::sleep(RESYNC) => {}
        }
    }
}

/// Applies one reconciliation pass; returns how many changes it made.
async fn converge(
    links: &[TrayLink],
    ports: &BTreeMap<u64, GpuPort>,
    rules: &str,
    partitions: &[PartitionRecord],
) -> Result<usize, DatapathError> {
    let mut changes = name_links(links, &observe_links().await?).await?;
    // Before any bridge forwards: rules on interface names apply as soon
    // as the interfaces exist.
    nft(rules).await?;
    let observed = observed(&observe_links().await?);
    let steps = reconcile(&plan(partitions, ports), &observed);
    for step in &steps {
        ip(&step.ip_arguments()).await?;
    }
    changes += steps.len();
    Ok(changes)
}

/// One interface as `ip -json -details link show` reports it.
#[derive(Debug, Deserialize)]
struct Link {
    ifname: String,
    #[serde(default)]
    address: Option<String>,
    #[serde(default)]
    master: Option<String>,
    #[serde(default)]
    linkinfo: Option<LinkInfo>,
}

#[derive(Debug, Deserialize)]
struct LinkInfo {
    #[serde(default)]
    info_kind: Option<String>,
}

impl Link {
    fn kind(&self) -> Option<&str> {
        self.linkinfo.as_ref()?.info_kind.as_deref()
    }
}

async fn observe_links() -> Result<Vec<Link>, DatapathError> {
    let output = ip_output(&["-json", "-details", "link", "show"]).await?;
    Ok(serde_json::from_slice(&output)?)
}

/// Names each cabled tray's NIC `nvl<tray index>`, found by MAC.
async fn name_links(links: &[TrayLink], observed: &[Link]) -> Result<usize, DatapathError> {
    let mut changes = 0;
    for link in links {
        let wanted = link.interface();
        let found = observed.iter().find(|candidate| {
            candidate.kind().is_none()
                && candidate
                    .address
                    .as_deref()
                    .is_some_and(|address| address.eq_ignore_ascii_case(&link.mac))
        });
        let Some(found) = found else {
            return Err(DatapathError::LinkMissing {
                interface: wanted,
                mac: link.mac.clone(),
            });
        };
        if found.ifname != wanted {
            ip(&["link", "set", "dev", &found.ifname, "down"]).await?;
            ip(&["link", "set", "dev", &found.ifname, "name", &wanted]).await?;
            changes += 1;
        }
        ip(&["link", "set", "dev", &wanted, "up"]).await?;
    }
    Ok(changes)
}

fn observed(links: &[Link]) -> Observed {
    let mut observed = Observed::default();
    for link in links {
        match link.kind() {
            Some("vlan") if link.ifname.starts_with("nvl") => {
                observed
                    .vlans
                    .insert(link.ifname.clone(), link.master.clone());
            }
            Some("bridge") if link.ifname.starts_with("nvpart") => {
                observed.bridges.insert(link.ifname.clone());
            }
            _ => {}
        }
    }
    observed
}

async fn ip(arguments: &[impl AsRef<str>]) -> Result<(), DatapathError> {
    ip_output(arguments).await.map(drop)
}

async fn ip_output(arguments: &[impl AsRef<str>]) -> Result<Vec<u8>, DatapathError> {
    let arguments: Vec<&str> = arguments.iter().map(AsRef::as_ref).collect();
    run_command("ip", &arguments, None).await
}

/// Applies an nftables script atomically.
async fn nft(script: &str) -> Result<(), DatapathError> {
    run_command("nft", &["-f", "-"], Some(script))
        .await
        .map(drop)
}

async fn run_command(
    program: &'static str,
    arguments: &[&str],
    stdin: Option<&str>,
) -> Result<Vec<u8>, DatapathError> {
    use tokio::io::AsyncWriteExt;

    let rendered = arguments.join(" ");
    let spawn_error = |source| DatapathError::Spawn {
        program,
        arguments: rendered.clone(),
        source,
    };
    let mut child = Command::new(program)
        .args(arguments)
        .stdin(if stdin.is_some() {
            std::process::Stdio::piped()
        } else {
            std::process::Stdio::null()
        })
        .stdout(std::process::Stdio::piped())
        .stderr(std::process::Stdio::piped())
        .spawn()
        .map_err(spawn_error)?;
    if let (Some(text), Some(mut input)) = (stdin, child.stdin.take()) {
        input
            .write_all(text.as_bytes())
            .await
            .map_err(spawn_error)?;
    }
    let output = child.wait_with_output().await.map_err(spawn_error)?;
    if output.status.success() {
        Ok(output.stdout)
    } else {
        Err(DatapathError::Command {
            program,
            arguments: rendered,
            status: output.status,
            stderr: String::from_utf8_lossy(&output.stderr).trim().to_string(),
        })
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn port(link: &str, module: u16) -> GpuPort {
        GpuPort {
            link: link.into(),
            vlan: VLAN_BASE + module,
        }
    }

    fn partition(id: u32, gpus: &[u64]) -> PartitionRecord {
        PartitionRecord {
            id,
            name: format!("p{id}"),
            gpu_uids: gpus.to_vec(),
        }
    }

    fn ports() -> BTreeMap<u64, GpuPort> {
        BTreeMap::from([
            (1, port("nvl1", 1)),
            (2, port("nvl1", 2)),
            (3, port("nvl2", 1)),
            (4, port("nvl2", 2)),
        ])
    }

    #[test]
    fn partitions_become_bridges_of_their_gpus() {
        let plan = plan(
            &[partition(32766, &[1, 2, 3]), partition(7, &[99])],
            &ports(),
        );
        assert_eq!(
            plan.bridges,
            BTreeMap::from([(
                "nvpart32766".to_string(),
                BTreeSet::from(["nvl1.101".into(), "nvl1.102".into(), "nvl2.101".into()])
            )]),
            "GPU 4 is in no partition and GPU 99 is not cabled"
        );
        assert_eq!(plan.interfaces.len(), 4);
        assert!(bridge(32766).len() <= 15);
    }

    #[test]
    fn a_fresh_switch_creates_everything() {
        let plan = plan(&[partition(1, &[1, 3])], &ports());
        let steps = reconcile(&plan, &Observed::default());
        assert_eq!(steps[0], Step::CreateBridge("nvpart1".into()));
        assert!(steps.contains(&Step::CreateVlan(port("nvl2", 2))));
        assert!(steps.contains(&Step::Attach {
            interface: "nvl1.101".into(),
            bridge: "nvpart1".into()
        }));
        assert!(!steps.iter().any(|step| matches!(
            step,
            Step::Attach { interface, .. } if interface == "nvl2.102"
        )));
    }

    #[test]
    fn moving_a_gpu_detaches_before_attaching_and_drops_empty_bridges() {
        let observed = Observed {
            vlans: BTreeMap::from([
                ("nvl1.101".into(), Some("nvpart32766".into())),
                ("nvl1.102".into(), Some("nvpart32766".into())),
                ("nvl2.101".into(), Some("nvpart32766".into())),
                ("nvl2.102".into(), Some("nvpart32766".into())),
            ]),
            bridges: BTreeSet::from(["nvpart32766".into()]),
        };
        let plan = plan(&[partition(1, &[1, 3]), partition(2, &[2, 4])], &ports());
        let steps = reconcile(&plan, &observed);
        let first_attach = steps
            .iter()
            .position(|step| matches!(step, Step::Attach { .. }))
            .unwrap();
        assert!(
            steps[..first_attach]
                .iter()
                .filter(|step| matches!(step, Step::Detach { .. }))
                .count()
                == 4,
            "{steps:?}"
        );
        assert!(steps.contains(&Step::DeleteBridge("nvpart32766".into())));
        assert!(!steps.iter().any(|step| matches!(step, Step::CreateVlan(_))));
    }

    #[test]
    fn a_converged_switch_needs_no_steps() {
        let plan = plan(&[partition(1, &[1])], &ports());
        let observed = Observed {
            vlans: plan
                .interfaces
                .iter()
                .map(|port| {
                    let name = port.interface();
                    let bridge = (name == "nvl1.101").then(|| "nvpart1".to_string());
                    (name, bridge)
                })
                .collect(),
            bridges: BTreeSet::from(["nvpart1".into()]),
        };
        assert_eq!(reconcile(&plan, &observed), Vec::new());
    }

    #[test]
    fn ip_json_is_read_for_partition_interfaces_only() {
        let links: Vec<Link> = serde_json::from_str(
            r#"[{"ifname":"lo"},
                {"ifname":"nvl1","address":"02:aa:00:00:00:01"},
                {"ifname":"nvl1.101","master":"nvpart1","linkinfo":{"info_kind":"vlan"}},
                {"ifname":"nvl1.102","linkinfo":{"info_kind":"vlan"}},
                {"ifname":"nvpart1","linkinfo":{"info_kind":"bridge"}},
                {"ifname":"br-other","linkinfo":{"info_kind":"bridge"}}]"#,
        )
        .unwrap();
        assert_eq!(
            observed(&links),
            Observed {
                vlans: BTreeMap::from([
                    ("nvl1.101".into(), Some("nvpart1".into())),
                    ("nvl1.102".into(), None),
                ]),
                bridges: BTreeSet::from(["nvpart1".into()]),
            }
        );
    }

    #[test]
    fn tray_gpus_map_to_module_vlans() {
        let links = [TrayLink {
            tray_index: 4,
            mac: "02:aa:00:00:00:04".into(),
            gpus: vec![(10, 1), (11, 4)],
        }];
        assert_eq!(
            gpu_ports(&links),
            BTreeMap::from([(10, port("nvl4", 1)), (11, port("nvl4", 4))])
        );
    }

    #[test]
    fn hairpin_rules_keep_each_links_vlans_apart() {
        assert_eq!(
            hairpin_rules(&ports()),
            "table bridge nvos_datapath {}\n\
             delete table bridge nvos_datapath\n\
             table bridge nvos_datapath {\n  chain forward {\n    \
             type filter hook forward priority 0; policy accept;\n    \
             iifname { \"nvl1.101\", \"nvl1.102\" } oifname { \"nvl1.101\", \"nvl1.102\" } drop\n    \
             iifname { \"nvl2.101\", \"nvl2.102\" } oifname { \"nvl2.101\", \"nvl2.102\" } drop\n  \
             }\n}\n"
        );
    }

    #[test]
    fn steps_render_as_ip_commands() {
        assert_eq!(
            Step::CreateVlan(port("nvl1", 1)).ip_arguments().join(" "),
            "link add link nvl1 name nvl1.101 up type vlan id 101"
        );
        assert_eq!(
            Step::Attach {
                interface: "nvl1.101".into(),
                bridge: "nvpart1".into()
            }
            .ip_arguments()
            .join(" "),
            "link set nvl1.101 master nvpart1 up"
        );
    }
}
