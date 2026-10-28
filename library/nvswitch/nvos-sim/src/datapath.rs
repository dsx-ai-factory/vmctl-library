// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! The NVLink data path: partitions decide which GPUs can reach each other.
//!
//! Each GPU connects to the switch over its own link, a NIC of the switch VM
//! identified by MAC, as each GB200 GPU has its own NVLinks. The switch keeps
//! one bridge per NMX-C partition and attaches the links of exactly that
//! partition's GPUs, so traffic crosses only between GPUs of one partition.
//! A GPU in no partition is detached and reaches nothing.

use std::collections::{BTreeMap, BTreeSet};
use std::time::Duration;

use serde::Deserialize;
use tokio::process::Command;
use tokio::sync::watch;

use crate::site::GpuLink;
use crate::store::PartitionRecord;

/// How often the data path is re-checked without a partition change, so
/// interfaces changed behind the switch's back are repaired.
const RESYNC: Duration = Duration::from_secs(15);

/// The name of a partition's bridge.
pub fn bridge(partition_id: u32) -> String {
    format!("nvpart{partition_id}")
}

/// What the data path should look like: each partition's bridge and the GPU
/// link interfaces attached to it.
#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct Plan {
    pub bridges: BTreeMap<String, BTreeSet<String>>,
    /// Every GPU link interface the switch manages, attached or not.
    pub interfaces: BTreeSet<String>,
}

/// Plans the data path for `partitions`, given each GPU's link interface by
/// fabric GUID. GPUs of a partition with no link are skipped: they are not
/// cabled.
pub fn plan(partitions: &[PartitionRecord], ports: &BTreeMap<u64, String>) -> Plan {
    let mut bridges = BTreeMap::new();
    for partition in partitions {
        let members: BTreeSet<String> = partition
            .gpu_uids
            .iter()
            .filter_map(|uid| ports.get(uid))
            .cloned()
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
    CreateBridge(String),
    Attach { interface: String, bridge: String },
    Detach { interface: String },
    DeleteBridge(String),
}

impl Step {
    /// The `ip` command arguments that make the change.
    pub fn ip_arguments(&self) -> Vec<String> {
        let words: Vec<&str> = match self {
            Self::CreateBridge(name) => vec!["link", "add", name, "up", "type", "bridge"],
            Self::Attach { interface, bridge } => {
                vec!["link", "set", interface, "master", bridge, "up"]
            }
            Self::Detach { interface } => vec!["link", "set", interface, "nomaster"],
            Self::DeleteBridge(name) => vec!["link", "del", name],
        };
        words.into_iter().map(str::to_string).collect()
    }
}

/// The interfaces as they are now: existing GPU link interfaces with the
/// bridge each is attached to, and existing partition bridges.
#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct Observed {
    pub links: BTreeMap<String, Option<String>>,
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
    for name in &plan.interfaces {
        let current = observed.links.get(name).and_then(Option::as_deref);
        let target = wanted.get(name.as_str()).copied();
        if current.is_some() && current != target {
            steps.push(Step::Detach {
                interface: name.clone(),
            });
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
    for name in &plan.interfaces {
        let current = observed.links.get(name).and_then(Option::as_deref);
        if let Some(bridge) = wanted.get(name.as_str())
            && current != Some(*bridge)
        {
            steps.push(Step::Attach {
                interface: name.clone(),
                bridge: (*bridge).to_string(),
            });
        }
    }
    steps
}

/// Each cabled GPU's link interface, by fabric GUID.
pub fn gpu_ports(links: &[GpuLink]) -> BTreeMap<u64, String> {
    links
        .iter()
        .map(|link| (link.uid, link.interface()))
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
        "NVLink link NIC is missing\n  expected interface: {interface}\n  link mac: {mac}\n  hint: cable the GPU's NVLink network to the switch VM with this MAC"
    )]
    LinkMissing { interface: String, mac: String },
}

/// Keeps the data path matching the published partitions until the
/// controller stops. Failures are logged and retried.
pub async fn run(links: Vec<GpuLink>, mut partitions: watch::Receiver<Vec<PartitionRecord>>) {
    if links.is_empty() {
        tracing::info!("no GPUs are cabled; the NVLink data path is idle");
        return;
    }
    let ports = gpu_ports(&links);
    loop {
        let current = partitions.borrow_and_update().clone();
        match converge(&links, &ports, &current).await {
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
    links: &[GpuLink],
    ports: &BTreeMap<u64, String>,
    partitions: &[PartitionRecord],
) -> Result<usize, DatapathError> {
    let mut changes = name_links(links, &observe_links().await?).await?;
    let observed = observed(&observe_links().await?, ports);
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

/// Names each cabled GPU's NIC `nvl<tray>g<module>`, found by MAC.
async fn name_links(links: &[GpuLink], observed: &[Link]) -> Result<usize, DatapathError> {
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

/// The GPU links in `ports` and the partition bridges, as they are now.
fn observed(links: &[Link], ports: &BTreeMap<u64, String>) -> Observed {
    let managed: BTreeSet<&str> = ports.values().map(String::as_str).collect();
    let mut observed = Observed::default();
    for link in links {
        match link.kind() {
            None if managed.contains(link.ifname.as_str()) => {
                observed
                    .links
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

    fn partition(id: u32, gpus: &[u64]) -> PartitionRecord {
        PartitionRecord {
            id,
            name: format!("p{id}"),
            gpu_uids: gpus.to_vec(),
        }
    }

    fn ports() -> BTreeMap<u64, String> {
        BTreeMap::from([
            (1, "nvl1g1".into()),
            (2, "nvl1g2".into()),
            (3, "nvl2g1".into()),
            (4, "nvl2g2".into()),
        ])
    }

    #[test]
    fn partitions_become_bridges_of_their_gpu_links() {
        let plan = plan(
            &[partition(32766, &[1, 2, 3]), partition(7, &[99])],
            &ports(),
        );
        assert_eq!(
            plan.bridges,
            BTreeMap::from([(
                "nvpart32766".to_string(),
                BTreeSet::from(["nvl1g1".into(), "nvl1g2".into(), "nvl2g1".into()])
            )]),
            "GPU 4 is in no partition and GPU 99 is not cabled"
        );
        assert_eq!(plan.interfaces.len(), 4);
        assert!(bridge(32766).len() <= 15);
    }

    #[test]
    fn a_fresh_switch_creates_bridges_and_attaches_links() {
        let plan = plan(&[partition(1, &[1, 3])], &ports());
        let observed = Observed {
            links: ports().into_values().map(|name| (name, None)).collect(),
            bridges: BTreeSet::new(),
        };
        let steps = reconcile(&plan, &observed);
        assert_eq!(
            steps,
            vec![
                Step::CreateBridge("nvpart1".into()),
                Step::Attach {
                    interface: "nvl1g1".into(),
                    bridge: "nvpart1".into()
                },
                Step::Attach {
                    interface: "nvl2g1".into(),
                    bridge: "nvpart1".into()
                },
            ]
        );
    }

    #[test]
    fn moving_a_gpu_detaches_before_attaching_and_drops_empty_bridges() {
        let observed = Observed {
            links: ports()
                .into_values()
                .map(|name| (name, Some("nvpart32766".into())))
                .collect(),
            bridges: BTreeSet::from(["nvpart32766".into()]),
        };
        let plan = plan(&[partition(1, &[1, 3]), partition(2, &[2, 4])], &ports());
        let steps = reconcile(&plan, &observed);
        let first_attach = steps
            .iter()
            .position(|step| matches!(step, Step::Attach { .. }))
            .unwrap();
        assert_eq!(
            steps[..first_attach]
                .iter()
                .filter(|step| matches!(step, Step::Detach { .. }))
                .count(),
            4,
            "{steps:?}"
        );
        assert!(steps.contains(&Step::DeleteBridge("nvpart32766".into())));
    }

    #[test]
    fn a_converged_switch_needs_no_steps() {
        let plan = plan(&[partition(1, &[1])], &ports());
        let observed = Observed {
            links: plan
                .interfaces
                .iter()
                .map(|name| {
                    (
                        name.clone(),
                        (name == "nvl1g1").then(|| "nvpart1".to_string()),
                    )
                })
                .collect(),
            bridges: BTreeSet::from(["nvpart1".into()]),
        };
        assert_eq!(reconcile(&plan, &observed), Vec::new());
    }

    #[test]
    fn ip_json_is_read_for_managed_links_and_partition_bridges_only() {
        let links: Vec<Link> = serde_json::from_str(
            r#"[{"ifname":"lo"},
                {"ifname":"enp0s1","address":"52:54:00:00:00:01"},
                {"ifname":"nvl1g1","address":"02:aa:00:00:00:01","master":"nvpart1"},
                {"ifname":"nvl1g2","address":"02:aa:00:00:00:02"},
                {"ifname":"nvl1.101","linkinfo":{"info_kind":"vlan"}},
                {"ifname":"nvpart1","linkinfo":{"info_kind":"bridge"}},
                {"ifname":"br-other","linkinfo":{"info_kind":"bridge"}}]"#,
        )
        .unwrap();
        assert_eq!(
            observed(&links, &ports()),
            Observed {
                links: BTreeMap::from([
                    ("nvl1g1".into(), Some("nvpart1".into())),
                    ("nvl1g2".into(), None),
                ]),
                bridges: BTreeSet::from(["nvpart1".into()]),
            }
        );
    }

    #[test]
    fn each_gpu_has_its_own_link() {
        let links = [
            GpuLink {
                tray_index: 4,
                module_id: 1,
                uid: 10,
                mac: "02:aa:00:00:00:04".into(),
            },
            GpuLink {
                tray_index: 4,
                module_id: 4,
                uid: 11,
                mac: "02:aa:00:00:00:05".into(),
            },
        ];
        assert_eq!(
            gpu_ports(&links),
            BTreeMap::from([(10, "nvl4g1".into()), (11, "nvl4g4".into())])
        );
    }

    #[test]
    fn steps_render_as_ip_commands() {
        assert_eq!(
            Step::CreateBridge("nvpart1".into())
                .ip_arguments()
                .join(" "),
            "link add nvpart1 up type bridge"
        );
        assert_eq!(
            Step::Attach {
                interface: "nvl1g1".into(),
                bridge: "nvpart1".into()
            }
            .ip_arguments()
            .join(" "),
            "link set nvl1g1 master nvpart1 up"
        );
    }
}
