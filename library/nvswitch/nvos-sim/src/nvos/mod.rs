// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! The simulated NVOS: configuration, revisions, actions, accounts, cluster
//! applications and certificates of one switch tray.
//!
//! NVUE and the `nv` command both drive this state machine. It publishes what
//! the NVUE and NMX-C listeners must serve, so a committed change to their
//! certificates or exposure takes effect on the next connection.
//!
//! Operational state changes before the change is reported complete: a
//! client that reads back right after a revision reports `applied`, or an
//! action reports `action_success`, already sees the new state.

pub mod accounts;
pub mod certs;
pub mod record;
pub mod tree;

use std::collections::BTreeMap;
use std::sync::{Arc, Mutex, MutexGuard, PoisonError};
use std::time::Duration;

use base64::Engine;
use serde_json::{Map, Value, json};
use tokio::sync::watch;

use self::accounts::{Accounts, Refusal};
use self::record::{
    CLUSTER_APPS, Encryption, Manager, ManagerState, NvosRecord, SELF_SIGNED, StoredCaCertificate,
    StoredCertificate,
};
use crate::site::Site;
use crate::static_config::ConfigFiles;
use crate::store::{PartitionRecord, Store, StoreError};

/// The NVOS release the simulated tray reports.
pub const PRODUCT_RELEASE: &str = "25.02.4463";
const NMX_CONTROLLER: &str = "nmx-controller";
const NO_CONFIG_DIFF: &str = "config apply executed with no config diff";
const CLUSTER_NOT_ENABLED: &str = "cluster is not enabled";

/// How long NVOS takes to finish asynchronous work.
#[derive(Clone, Copy, Debug)]
pub struct Timing {
    /// From a revision apply request to its commit.
    pub apply: Duration,
    /// From an action request to its outcome.
    pub action: Duration,
}

impl Default for Timing {
    fn default() -> Self {
        Self {
            apply: Duration::from_millis(300),
            action: Duration::from_millis(300),
        }
    }
}

/// The TLS identity the NVUE listener serves.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct NvueTls {
    pub chain_pem: String,
    pub key_pem: String,
    /// When set, clients must present a certificate this CA issued.
    pub client_ca_pem: Option<String>,
}

/// How the NMX-C gRPC port is exposed.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum NmxcExposure {
    /// The port is closed: the cluster or the manager is disabled.
    Closed,
    /// The port is open. `serving` is false while the controller
    /// application is stopped, and RPCs then answer `UNAVAILABLE`.
    Open {
        serving: bool,
        security: GrpcSecurity,
    },
}

/// Transport security of an exposed gRPC port.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum GrpcSecurity {
    Plaintext,
    Tls {
        chain_pem: String,
        key_pem: String,
    },
    Mtls {
        chain_pem: String,
        key_pem: String,
        client_ca_pem: String,
    },
}

/// What NVOS reads from the NMX controller.
pub struct ControllerViews {
    pub static_config: watch::Receiver<ConfigFiles>,
    pub partitions: watch::Receiver<Vec<PartitionRecord>>,
}

/// Which configuration a read addresses, from NVUE's `rev` parameter.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum View {
    Operational,
    Applied,
    Revision(u64),
}

/// A request NVOS refuses, or a failure to keep its state.
#[derive(Debug, thiserror::Error)]
pub enum NvosError {
    #[error("{0} does not exist")]
    NotFound(String),
    #[error("{0}")]
    BadRequest(String),
    #[error(transparent)]
    Store(#[from] StoreError),
}

/// What a revision is doing.
#[derive(Clone, Debug, PartialEq, Eq)]
enum RevisionState {
    Pending,
    Applying,
    Applied,
    NoDiff,
    Failed(String),
}

#[derive(Clone, Debug)]
struct Revision {
    tree: Value,
    /// Password changes by user. Passwords are write-only, so they are kept
    /// beside the tree rather than in it.
    passwords: BTreeMap<String, String>,
    state: RevisionState,
}

#[derive(Clone, Debug, PartialEq, Eq)]
enum ActionState {
    Running,
    Succeeded(String),
    Failed(String),
}

/// The work an action performs.
#[derive(Clone, Debug)]
enum Operation {
    AppRun {
        app: String,
        run: bool,
    },
    ManagerState {
        app: String,
        state: ManagerState,
    },
    ManagerCertificate {
        app: String,
        id: String,
    },
    ManagerCaCertificate {
        app: String,
        id: String,
    },
    ManagerEncryption {
        app: String,
        mode: Encryption,
    },
    ImportCaCertificate {
        id: String,
        uri: String,
    },
    ImportCertificate {
        id: String,
        public_uri: String,
        private_uri: String,
    },
}

#[derive(Clone, Copy, Debug, Default)]
struct AppRun {
    running: bool,
    /// Once the cluster first starts an application, NVUE lists it.
    ever_ran: bool,
}

struct Core {
    applied: Value,
    record: NvosRecord,
    apps: BTreeMap<String, AppRun>,
    revisions: BTreeMap<u64, Revision>,
    next_revision: u64,
    actions: BTreeMap<u64, ActionState>,
    next_action: u64,
    /// The revision `nv set`/`nv unset` stage into until `nv config apply`.
    cli_revision: Option<u64>,
}

/// The NVOS of one switch tray.
pub struct Nvos {
    core: Mutex<Core>,
    store: Arc<Store>,
    site: Site,
    timing: Timing,
    self_signed: (String, String),
    topology: watch::Receiver<ConfigFiles>,
    partitions: watch::Receiver<Vec<PartitionRecord>>,
    nvue_tls: watch::Sender<NvueTls>,
    nmxc: watch::Sender<NmxcExposure>,
    accounts: watch::Sender<Accounts>,
    applying: tokio::sync::Mutex<()>,
}

impl Nvos {
    /// Boots NVOS from the saved state in `store`, or as a factory-fresh
    /// switch with `factory_accounts` when there is none. The NMX
    /// controller's static configuration decides whether its control plane
    /// is configured, and its partitions are what `sdn partition` shows.
    pub fn boot(
        site: Site,
        store: Arc<Store>,
        factory_accounts: Accounts,
        controller: ControllerViews,
        timing: Timing,
    ) -> Result<Arc<Self>, NvosError> {
        let record = match store.snapshot().nvos {
            Some(record) => record,
            None => {
                let record = NvosRecord::factory(factory_accounts);
                store.update(|state| state.nvos = Some(record.clone()))?;
                record
            }
        };
        let hostname = hostname(&site);
        let rcgen::CertifiedKey { cert, signing_key } =
            rcgen::generate_simple_self_signed(vec![hostname]).map_err(|error| {
                NvosError::BadRequest(format!(
                    "cannot create the self-signed certificate: {error}"
                ))
            })?;
        let self_signed = (cert.pem(), signing_key.serialize_pem());
        let applied = record.startup.clone();
        let enabled = cluster_enabled(&applied);
        let apps = CLUSTER_APPS
            .iter()
            .map(|app| {
                (
                    app.to_string(),
                    AppRun {
                        running: enabled,
                        ever_ran: enabled,
                    },
                )
            })
            .collect();
        let core = Core {
            applied,
            record,
            apps,
            revisions: BTreeMap::new(),
            next_revision: 1,
            actions: BTreeMap::new(),
            next_action: 1,
            cli_revision: None,
        };
        let nvue_tls = watch::Sender::new(nvue_tls(&core, &self_signed));
        let nmxc = watch::Sender::new(nmxc_exposure(&core));
        let accounts = watch::Sender::new(core.record.accounts.clone());
        Ok(Arc::new(Self {
            core: Mutex::new(core),
            store,
            site,
            timing,
            self_signed,
            topology: controller.static_config,
            partitions: controller.partitions,
            nvue_tls,
            nmxc,
            accounts,
            applying: tokio::sync::Mutex::new(()),
        }))
    }

    /// The TLS identity the NVUE listener must serve.
    pub fn nvue_tls(&self) -> watch::Receiver<NvueTls> {
        self.nvue_tls.subscribe()
    }

    /// How the NMX-C port must be exposed.
    pub fn nmxc_exposure(&self) -> watch::Receiver<NmxcExposure> {
        self.nmxc.subscribe()
    }

    /// The accounts, updated after every change.
    pub fn accounts(&self) -> watch::Receiver<Accounts> {
        self.accounts.subscribe()
    }

    /// Checks NVUE or SSH password credentials.
    pub fn authenticate(&self, user: &str, password: &str) -> Result<(), Refusal> {
        self.lock().record.accounts.check(user, password)
    }

    /// Whether `user` must change its password before using NVUE.
    pub fn password_expired(&self, user: &str) -> bool {
        self.lock().record.accounts.is_expired(user)
    }

    /// Changes a password outside a revision, as the forced change at an
    /// expired SSH login does.
    pub fn change_password(&self, user: &str, password: &str) -> Result<(), NvosError> {
        let mut core = self.lock();
        let mut accounts = core.record.accounts.clone();
        accounts
            .set_password(user, password)
            .map_err(|error| NvosError::BadRequest(error.to_string()))?;
        self.persist(&mut core, |record| record.accounts = accounts)?;
        Ok(())
    }

    // ----- Reads -------------------------------------------------------

    /// The resource at `path` as `view` sees it.
    pub fn show(&self, path: &[String], view: View) -> Result<Value, NvosError> {
        let core = self.lock();
        let parts: Vec<&str> = path.iter().map(String::as_str).collect();
        let tree = match view {
            View::Operational | View::Applied => &core.applied,
            View::Revision(id) => {
                &core
                    .revisions
                    .get(&id)
                    .ok_or_else(|| NvosError::NotFound(format!("revision {id}")))?
                    .tree
            }
        };
        let not_found = || NvosError::NotFound(format!("/{}", path.join("/")));
        match parts.as_slice() {
            ["system"] => Ok(self.system_info()),
            ["platform"] => Ok(self.platform_info()),
            ["platform", "chassis-location"] => Ok(self.chassis_location()),
            ["system", "image"] => Ok(json!({
                "current": "partition1",
                "next": "partition1",
                "partition1": {"build-id": format!("nvos-{PRODUCT_RELEASE}")},
                "partition2": {"build-id": ""},
            })),
            ["system", "image", "files"] => Ok(json!({})),
            ["system", "security", "certificate"] => Ok(Value::Object(
                core.record
                    .certificates
                    .keys()
                    .filter_map(|id| Some((id.clone(), certificate_view(&core, id)?)))
                    .collect(),
            )),
            ["system", "security", "certificate", id] => {
                certificate_view(&core, id).ok_or_else(not_found)
            }
            ["system", "security", "ca-certificate"] => Ok(Value::Object(
                core.record
                    .ca_certificates
                    .keys()
                    .filter_map(|id| Some((id.clone(), ca_certificate_view(&core, id)?)))
                    .collect(),
            )),
            ["system", "security", "ca-certificate", id] => {
                ca_certificate_view(&core, id).ok_or_else(not_found)
            }
            ["cluster"] if view == View::Operational => Ok(self.cluster_view(&core)),
            ["sdn", "partition"] => Ok(self.partitions_view()),
            ["cluster", "apps"] => Ok(Value::Object(
                CLUSTER_APPS
                    .iter()
                    .filter_map(|app| Some((app.to_string(), self.app_view(&core, app)?)))
                    .collect(),
            )),
            ["cluster", "apps", app] => self.app_view(&core, app).ok_or_else(not_found),
            ["cluster", "apps", app, "manager"] => manager_view(&core, app).ok_or_else(not_found),
            ["cluster", "apps", app, "manager", leaf] => manager_view(&core, app)
                .and_then(|manager| manager.get(*leaf).cloned())
                .map(|value| json!({ *leaf: value }))
                .ok_or_else(not_found),
            _ => tree::get(tree, path).cloned().ok_or_else(not_found),
        }
    }

    fn system_info(&self) -> Value {
        json!({
            "hostname": hostname(&self.site),
            "product-name": "nvos",
            "product-release": PRODUCT_RELEASE,
            "version": {"product-release": PRODUCT_RELEASE},
            "status": "System is ready",
            "health": {"status": "OK"},
            "contact": null,
            "location": null,
            "date-time": {"timezone": "Etc/UTC"},
        })
    }

    /// `nv show sdn partition`, in NVOS's shape: `num-gpus` is a string.
    fn partitions_view(&self) -> Value {
        Value::Object(
            self.partitions
                .borrow()
                .iter()
                .map(|partition| {
                    (
                        partition.id.to_string(),
                        json!({
                            "health": "healthy",
                            "mcast-limit": 1024,
                            "name": partition.name,
                            "num-gpus": partition.gpu_uids.len().to_string(),
                            "partition-type": "gpuuid_based",
                            "resiliency-mode": "full_bandwidth",
                        }),
                    )
                })
                .collect(),
        )
    }

    fn platform_info(&self) -> Value {
        json!({
            "product-name": "N5400_LD",
            "system-type": "N5400_LD",
            "part-number": "920-9K36F-00RE-7C0",
            "serial-number": self.site.switch_serial,
            "asic-count": self.site.asics,
        })
    }

    fn chassis_location(&self) -> Value {
        json!({
            "chassis-sn": self.site.chassis_serial,
            "slot-number": self.site.slot_number.to_string(),
            "topology-id": self.site.topology_id.to_string(),
            "tray-index": self.site.tray_index.to_string(),
        })
    }

    fn cluster_view(&self, core: &Core) -> Value {
        let enabled = cluster_enabled(&core.applied);
        let controller_running = core.apps.get(NMX_CONTROLLER).is_some_and(|run| run.running);
        let connection = match (enabled, controller_running) {
            (true, true) => "up",
            (true, false) => "down",
            (false, _) => "n/a",
        };
        json!({
            "state": if enabled { "enabled" } else { "disabled" },
            "nmxc-conn": {"state": connection},
        })
    }

    fn app_view(&self, core: &Core, app: &str) -> Option<Value> {
        let run = core.apps.get(app)?;
        if !run.ever_ran {
            return None;
        }
        let manager = manager_view(core, app)?;
        let (app_id, app_version, capabilities, components) = if app == NMX_CONTROLLER {
            (
                "nmx-c-nvos",
                "4.21.156",
                "sm, gfm, fib, gw-api",
                "sm:2025.10.18, gfm:580.173.04, fib:4.21.156",
            )
        } else {
            ("nmx-t-nvos", "1.4.6", "telemetry", "nmx-t:1.4.6")
        };
        let (state, status, reason, addition) = if !run.running {
            (
                "stop",
                "stopped",
                "stopped by user",
                "CONTROL_PLANE_STATE_STOPPED",
            )
        } else if app != NMX_CONTROLLER {
            ("start", "ok", "", "")
        } else if self.topology_configured() {
            ("start", "ok", "", "CONTROL_PLANE_STATE_CONFIGURED")
        } else {
            (
                "start",
                "not ok",
                "GFM: UNINITIALIZED",
                "CONTROL_PLANE_STATE_UNCONFIGURED",
            )
        };
        Some(json!({
            "state": state,
            "status": status,
            "reason": reason,
            "addition-info": addition,
            "app-id": app_id,
            "app-ver": app_version,
            "capabilities": capabilities,
            "components-ver": components,
            "manager": manager,
        }))
    }

    fn topology_configured(&self) -> bool {
        self.topology
            .borrow()
            .get("fm_config")
            .and_then(|file| file.get("MNNVL_TOPOLOGY"))
            .is_some_and(|topology| !topology.trim().is_empty())
    }

    // ----- Revisions ---------------------------------------------------

    /// Starts a revision from the applied configuration.
    pub fn create_revision(&self) -> u64 {
        let mut core = self.lock();
        new_revision(&mut core)
    }

    /// The revision's state as NVUE reports it.
    pub fn revision_status(&self, id: u64) -> Result<Value, NvosError> {
        let core = self.lock();
        let revision = core
            .revisions
            .get(&id)
            .ok_or_else(|| NvosError::NotFound(format!("revision {id}")))?;
        Ok(revision_status(&revision.state))
    }

    /// Merge-patches `body` into the revision at `path`.
    pub fn stage_patch(&self, id: u64, path: &[String], body: &Value) -> Result<(), NvosError> {
        let mut core = self.lock();
        let accounts = core.record.accounts.clone();
        let revision = pending_revision(&mut core, id)?;
        let mut body = body.clone();
        if let ["system", "aaa", "user", user] = path
            .iter()
            .map(String::as_str)
            .collect::<Vec<_>>()
            .as_slice()
            && let Some(encoded) = body.as_object_mut().and_then(|map| map.remove("password"))
        {
            let password = decode_password(&encoded)?;
            if !accounts.contains(user) {
                return Err(NvosError::BadRequest(format!("user {user} does not exist")));
            }
            revision.passwords.insert(user.to_string(), password);
        }
        if body.as_object().is_none_or(|map| !map.is_empty()) {
            tree::merge_at(&mut revision.tree, path, &body);
        }
        Ok(())
    }

    /// Removes the subtree at `path` from the revision.
    pub fn stage_delete(&self, id: u64, path: &[String]) -> Result<(), NvosError> {
        let mut core = self.lock();
        let revision = pending_revision(&mut core, id)?;
        tree::remove_at(&mut revision.tree, path);
        Ok(())
    }

    /// Starts applying a revision; it commits after the apply delay.
    pub fn apply_revision(self: &Arc<Self>, id: u64) -> Result<(), NvosError> {
        {
            let mut core = self.lock();
            let revision = core
                .revisions
                .get_mut(&id)
                .ok_or_else(|| NvosError::NotFound(format!("revision {id}")))?;
            match revision.state {
                RevisionState::Pending => revision.state = RevisionState::Applying,
                RevisionState::Applying => return Ok(()),
                _ => {
                    return Err(NvosError::BadRequest(format!(
                        "revision {id} has already been applied"
                    )));
                }
            }
        }
        let nvos = Arc::clone(self);
        tokio::spawn(async move {
            let _serialized = nvos.applying.lock().await;
            tokio::time::sleep(nvos.timing.apply).await;
            nvos.commit(id);
        });
        Ok(())
    }

    /// Discards a revision.
    pub fn discard_revision(&self, id: u64) -> Result<(), NvosError> {
        let mut core = self.lock();
        core.revisions
            .remove(&id)
            .map(drop)
            .ok_or_else(|| NvosError::NotFound(format!("revision {id}")))
    }

    /// Saves the applied configuration as the startup configuration.
    pub fn save(&self) -> Result<(), NvosError> {
        let mut core = self.lock();
        let applied = core.applied.clone();
        self.persist(&mut core, |record| record.startup = applied)?;
        Ok(())
    }

    /// Commits a revision that is being applied.
    fn commit(&self, id: u64) {
        let mut core = self.lock();
        let Some(revision) = core.revisions.get(&id).cloned() else {
            return;
        };
        let outcome = self.commit_locked(&mut core, &revision);
        if let Some(stored) = core.revisions.get_mut(&id) {
            stored.state = outcome;
        }
    }

    fn commit_locked(&self, core: &mut Core, revision: &Revision) -> RevisionState {
        if revision.tree == core.applied && revision.passwords.is_empty() {
            return RevisionState::NoDiff;
        }
        if let Err(reason) = validate(core, &revision.tree) {
            tracing::warn!(%reason, "NVOS rejected a configuration revision");
            return RevisionState::Failed(reason);
        }
        let mut accounts = core.record.accounts.clone();
        for (user, password) in &revision.passwords {
            if let Err(error) = accounts.set_password(user, password) {
                return RevisionState::Failed(error.to_string());
            }
        }
        let was_enabled = cluster_enabled(&core.applied);
        let now_enabled = cluster_enabled(&revision.tree);
        let mut managers = core.record.managers.clone();
        if was_enabled && !now_enabled {
            for manager in managers.values_mut() {
                manager.state = ManagerState::Disabled;
            }
        }
        if let Err(error) = self.persist(core, |record| {
            record.accounts = accounts;
            record.managers = managers;
        }) {
            tracing::error!(%error, "NVOS could not save a configuration change");
            return RevisionState::Failed("the switch could not save its state".into());
        }
        core.applied = revision.tree.clone();
        if was_enabled != now_enabled {
            for run in core.apps.values_mut() {
                run.running = now_enabled;
                run.ever_ran |= now_enabled;
            }
        }
        self.publish(core);
        RevisionState::Applied
    }

    // ----- Actions -----------------------------------------------------

    /// Starts the action `verb` on `path`. The action reports its outcome
    /// after the action delay.
    pub fn start_action(
        self: &Arc<Self>,
        path: &[String],
        verb: &str,
        parameters: &Value,
    ) -> Result<u64, NvosError> {
        let operation = operation(path, verb, parameters)?;
        let id = {
            let mut core = self.lock();
            let id = core.next_action;
            core.next_action += 1;
            core.actions.insert(id, ActionState::Running);
            id
        };
        let nvos = Arc::clone(self);
        tokio::spawn(async move {
            tokio::time::sleep(nvos.timing.action).await;
            let outcome = match nvos.perform(&operation) {
                Ok(status) => ActionState::Succeeded(status),
                Err(message) => {
                    tracing::warn!(%message, ?operation, "NVOS action failed");
                    ActionState::Failed(message)
                }
            };
            nvos.lock().actions.insert(id, outcome);
        });
        Ok(id)
    }

    /// An action's state as NVUE reports it.
    pub fn action_status(&self, id: u64) -> Result<Value, NvosError> {
        let core = self.lock();
        let state = core
            .actions
            .get(&id)
            .ok_or_else(|| NvosError::NotFound(format!("action {id}")))?;
        Ok(match state {
            ActionState::Running => json!({
                "state": "action_running", "status": "running", "detail": "",
                "issue": [], "percentage": 50, "http-status": 200,
            }),
            ActionState::Succeeded(status) => json!({
                "state": "action_success", "status": status, "detail": "",
                "issue": [], "percentage": 100, "http-status": 200,
            }),
            ActionState::Failed(message) => json!({
                "state": "action_error", "status": "failed", "detail": "",
                "issue": [{
                    "code": "generic", "data": {"msg": message},
                    "message": message, "severity": "error",
                }],
                "percentage": 100, "http-status": 200,
            }),
        })
    }

    /// Performs an action's work now. `Ok` carries the status text.
    fn perform(&self, operation: &Operation) -> Result<String, String> {
        let mut core = self.lock();
        let result = self.perform_locked(&mut core, operation);
        if result.is_ok() {
            self.publish(&core);
        }
        result
    }

    fn perform_locked(&self, core: &mut Core, operation: &Operation) -> Result<String, String> {
        let require_cluster = |core: &Core| {
            if cluster_enabled(&core.applied) {
                Ok(())
            } else {
                Err(CLUSTER_NOT_ENABLED.to_string())
            }
        };
        match operation {
            Operation::AppRun { app, run } => {
                require_cluster(core)?;
                let state = core.apps.entry(app.clone()).or_default();
                state.running = *run;
                state.ever_ran = true;
                Ok(if *run { "started" } else { "stopped" }.into())
            }
            Operation::ManagerState { app, state } => {
                require_cluster(core)?;
                self.update_manager(core, app, |manager| {
                    manager.state = *state;
                    Ok(())
                })?;
                Ok(format!("manager {}", state.as_str()))
            }
            Operation::ManagerCertificate { app, id } => {
                if !core.record.certificates.contains_key(id) {
                    return Err(format!("certificate {id} does not exist"));
                }
                self.update_manager(core, app, |manager| {
                    manager.certificate = id.clone();
                    Ok(())
                })?;
                Ok(format!("certificate {id} bound"))
            }
            Operation::ManagerCaCertificate { app, id } => {
                if !core.record.ca_certificates.contains_key(id) {
                    return Err(format!("ca-certificate {id} does not exist"));
                }
                self.update_manager(core, app, |manager| {
                    manager.ca_certificate = id.clone();
                    Ok(())
                })?;
                Ok(format!("ca-certificate {id} bound"))
            }
            Operation::ManagerEncryption { app, mode } => {
                let mode = *mode;
                self.update_manager(core, app, |manager| {
                    if mode != Encryption::Disabled && manager.certificate.is_empty() {
                        return Err("bind a certificate before enabling encryption".into());
                    }
                    if mode == Encryption::Mtls && manager.ca_certificate.is_empty() {
                        return Err("bind a ca-certificate before enabling mtls".into());
                    }
                    manager.encryption = mode;
                    Ok(())
                })?;
                Ok(format!("encryption {}", mode.as_str()))
            }
            Operation::ImportCaCertificate { id, uri } => {
                let pem = certs::read_uri(uri).map_err(|error| error.to_string())?;
                certs::inspect(&pem, uri).map_err(|error| error.to_string())?;
                let stored = StoredCaCertificate { pem };
                self.persist(core, |record| {
                    record.ca_certificates.insert(id.clone(), stored);
                })
                .map_err(|error| error.to_string())?;
                Ok(format!("ca-certificate {id} imported"))
            }
            Operation::ImportCertificate {
                id,
                public_uri,
                private_uri,
            } => {
                let chain_pem = certs::read_uri(public_uri).map_err(|error| error.to_string())?;
                let key_pem = certs::read_uri(private_uri).map_err(|error| error.to_string())?;
                certs::inspect(&chain_pem, public_uri).map_err(|error| error.to_string())?;
                certs::check_private_key(&key_pem, private_uri)
                    .map_err(|error| error.to_string())?;
                let stored = StoredCertificate { chain_pem, key_pem };
                self.persist(core, |record| {
                    record.certificates.insert(id.clone(), stored);
                })
                .map_err(|error| error.to_string())?;
                Ok(format!("certificate {id} imported"))
            }
        }
    }

    fn update_manager(
        &self,
        core: &mut Core,
        app: &str,
        change: impl FnOnce(&mut Manager) -> Result<(), String>,
    ) -> Result<(), String> {
        let mut manager = core
            .record
            .managers
            .get(app)
            .cloned()
            .ok_or_else(|| format!("cluster application {app} does not exist"))?;
        change(&mut manager)?;
        self.persist(core, |record| {
            record.managers.insert(app.to_string(), manager);
        })
        .map_err(|error| error.to_string())
    }

    // ----- The nv command ----------------------------------------------

    /// `nv unset <path>`: stages the removal in the command's revision.
    pub fn cli_unset(&self, path: &[String]) -> Result<(), NvosError> {
        let mut core = self.lock();
        let id = cli_revision(&mut core);
        let revision = pending_revision(&mut core, id)?;
        tree::remove_at(&mut revision.tree, path);
        Ok(())
    }

    /// `nv set <path> <value>`: stages the value in the command's revision.
    pub fn cli_set(&self, path: &[String], value: Value) -> Result<(), NvosError> {
        let mut core = self.lock();
        let id = cli_revision(&mut core);
        let revision = pending_revision(&mut core, id)?;
        let (leaf, parent) = path
            .split_last()
            .ok_or_else(|| NvosError::BadRequest("nv set needs a path".into()))?;
        tree::merge_at(&mut revision.tree, parent, &json!({ leaf.clone(): value }));
        Ok(())
    }

    /// `nv config apply`: applies the command's revision now. Returns the
    /// message the command prints.
    pub fn cli_apply(&self) -> Result<String, NvosError> {
        let mut core = self.lock();
        let Some(id) = core.cli_revision.take() else {
            return Ok(format!("Warning: {NO_CONFIG_DIFF}"));
        };
        let Some(revision) = core.revisions.get(&id).cloned() else {
            return Ok(format!("Warning: {NO_CONFIG_DIFF}"));
        };
        let outcome = self.commit_locked(&mut core, &revision);
        if let Some(stored) = core.revisions.get_mut(&id) {
            stored.state = outcome.clone();
        }
        match outcome {
            RevisionState::Applied => Ok("applied".into()),
            RevisionState::NoDiff => Ok(format!("Warning: {NO_CONFIG_DIFF}")),
            RevisionState::Failed(reason) => Err(NvosError::BadRequest(reason)),
            RevisionState::Pending | RevisionState::Applying => {
                unreachable!("a commit decides the revision's outcome")
            }
        }
    }

    /// `nv action restore|update cluster apps <app> manager encryption`.
    pub fn cli_set_encryption(&self, app: &str, mode: Encryption) -> Result<String, NvosError> {
        let mut core = self.lock();
        if !cluster_enabled(&core.applied) {
            return Err(NvosError::BadRequest(CLUSTER_NOT_ENABLED.into()));
        }
        let result = self.perform_locked(
            &mut core,
            &Operation::ManagerEncryption {
                app: app.to_string(),
                mode,
            },
        );
        match result {
            Ok(status) => {
                self.publish(&core);
                Ok(status)
            }
            Err(message) => Err(NvosError::BadRequest(message)),
        }
    }

    // ----- Internals ---------------------------------------------------

    fn lock(&self) -> MutexGuard<'_, Core> {
        self.core.lock().unwrap_or_else(PoisonError::into_inner)
    }

    /// Changes the durable record and saves it; on failure nothing changes.
    fn persist(
        &self,
        core: &mut Core,
        change: impl FnOnce(&mut NvosRecord),
    ) -> Result<(), StoreError> {
        let mut record = core.record.clone();
        change(&mut record);
        self.store
            .update(|state| state.nvos = Some(record.clone()))?;
        let accounts = record.accounts.clone();
        core.record = record;
        self.accounts.send_if_modified(|current| {
            let changed = *current != accounts;
            *current = accounts;
            changed
        });
        Ok(())
    }

    fn publish(&self, core: &Core) {
        let tls = nvue_tls(core, &self.self_signed);
        self.nvue_tls.send_if_modified(|current| {
            let changed = *current != tls;
            *current = tls;
            changed
        });
        let exposure = nmxc_exposure(core);
        self.nmxc.send_if_modified(|current| {
            let changed = *current != exposure;
            *current = exposure;
            changed
        });
    }
}

fn hostname(site: &Site) -> String {
    format!("nvos-{}", site.switch_serial.to_ascii_lowercase())
}

fn cluster_enabled(tree: &Value) -> bool {
    tree::get(tree, &tree::segments("/cluster/state")).and_then(Value::as_str) == Some("enabled")
}

fn new_revision(core: &mut Core) -> u64 {
    let id = core.next_revision;
    core.next_revision += 1;
    core.revisions.insert(
        id,
        Revision {
            tree: core.applied.clone(),
            passwords: BTreeMap::new(),
            state: RevisionState::Pending,
        },
    );
    id
}

fn cli_revision(core: &mut Core) -> u64 {
    if let Some(id) = core.cli_revision
        && core
            .revisions
            .get(&id)
            .is_some_and(|revision| revision.state == RevisionState::Pending)
    {
        return id;
    }
    let id = new_revision(core);
    core.cli_revision = Some(id);
    id
}

fn pending_revision(core: &mut Core, id: u64) -> Result<&mut Revision, NvosError> {
    let revision = core
        .revisions
        .get_mut(&id)
        .ok_or_else(|| NvosError::NotFound(format!("revision {id}")))?;
    if revision.state != RevisionState::Pending {
        return Err(NvosError::BadRequest(format!(
            "revision {id} is no longer pending"
        )));
    }
    Ok(revision)
}

/// The revision status NVUE reports, flat, as RMS reads it.
fn revision_status(state: &RevisionState) -> Value {
    let (state, progress, issue) = match state {
        RevisionState::Pending => ("pending", "", Value::Object(Map::new())),
        RevisionState::Applying => ("apply", "applying", Value::Object(Map::new())),
        RevisionState::Applied => ("applied", "applied", Value::Object(Map::new())),
        RevisionState::NoDiff => (
            "invalid",
            "",
            json!({"0": {"message": NO_CONFIG_DIFF, "severity": "info"}}),
        ),
        RevisionState::Failed(reason) => (
            "failed",
            "",
            json!({"0": {"message": reason, "severity": "error"}}),
        ),
    };
    json!({"state": state, "transition": {"issue": issue, "progress": progress}})
}

/// The response to `POST /revision`: the new revision keyed by its id.
pub fn created_revision(id: u64) -> Value {
    json!({ id.to_string(): revision_status(&RevisionState::Pending) })
}

fn decode_password(encoded: &Value) -> Result<String, NvosError> {
    let text = encoded
        .as_str()
        .ok_or_else(|| NvosError::BadRequest("password must be a base64 string".into()))?;
    let bytes = base64::engine::general_purpose::STANDARD
        .decode(text)
        .map_err(|_| NvosError::BadRequest("password must be base64 encoded".into()))?;
    String::from_utf8(bytes)
        .map_err(|_| NvosError::BadRequest("password must be UTF-8 text".into()))
}

/// Checks a configuration tree before it is committed.
fn validate(core: &Core, tree: &Value) -> Result<(), String> {
    let text = |path: &str| tree::get(tree, &tree::segments(path)).and_then(Value::as_str);
    match text("/cluster/state") {
        Some("enabled" | "disabled") | None => {}
        Some(other) => return Err(format!("'{other}' is not one of ['enabled', 'disabled']")),
    }
    for service in ["api", "gnmi-server"] {
        if let Some(id) = text(&format!("/system/{service}/certificate"))
            && id != SELF_SIGNED
            && !core.record.certificates.contains_key(id)
        {
            return Err(format!("certificate {id} does not exist"));
        }
        if let Some(id) = text(&format!("/system/{service}/mtls/ca-certificate"))
            && !core.record.ca_certificates.contains_key(id)
        {
            return Err(format!("ca-certificate {id} does not exist"));
        }
    }
    Ok(())
}

fn manager_view(core: &Core, app: &str) -> Option<Value> {
    let manager = core.record.managers.get(app)?;
    let port = if app == NMX_CONTROLLER { 9370 } else { 9352 };
    Some(json!({
        "state": manager.state.as_str(),
        "encryption": manager.encryption.as_str(),
        "certificate": manager.certificate,
        "ca-certificate": manager.ca_certificate,
        "port": port,
    }))
}

/// The services a certificate is installed for, as RMS checks them.
fn installed_for(core: &Core, id: &str) -> Vec<String> {
    let bound = |path: &str| {
        tree::get(&core.applied, &tree::segments(path)).and_then(Value::as_str) == Some(id)
    };
    let mut installed = Vec::new();
    if bound("/system/api/certificate") {
        installed.push("nvue-rest-api".to_string());
    }
    if bound("/system/gnmi-server/certificate") {
        installed.push("gnmi-server".to_string());
    }
    for (app, manager) in &core.record.managers {
        if manager.certificate == id {
            installed.push(app.clone());
        }
    }
    installed
}

fn certificate_view(core: &Core, id: &str) -> Option<Value> {
    let stored = core.record.certificates.get(id)?;
    let info = certs::inspect(&stored.chain_pem, id).ok()?;
    Some(json!({
        "type": "entity",
        "subject": info.subject,
        "issuer": info.issuer,
        "valid-from": info.valid_from,
        "valid-to": info.valid_to,
        "installed": installed_for(core, id),
    }))
}

fn ca_certificate_view(core: &Core, id: &str) -> Option<Value> {
    let stored = core.record.ca_certificates.get(id)?;
    let info = certs::inspect(&stored.pem, id).ok()?;
    Some(json!({
        "subject": info.subject,
        "issuer": info.issuer,
        "valid-from": info.valid_from,
        "valid-to": info.valid_to,
    }))
}

fn nvue_tls(core: &Core, self_signed: &(String, String)) -> NvueTls {
    let text = |path: &str| tree::get(&core.applied, &tree::segments(path)).and_then(Value::as_str);
    let (chain_pem, key_pem) = match text("/system/api/certificate")
        .filter(|id| *id != SELF_SIGNED)
        .and_then(|id| core.record.certificates.get(id))
    {
        Some(stored) => (stored.chain_pem.clone(), stored.key_pem.clone()),
        None => self_signed.clone(),
    };
    let client_ca_pem = text("/system/api/mtls/ca-certificate")
        .and_then(|id| core.record.ca_certificates.get(id))
        .map(|stored| stored.pem.clone());
    NvueTls {
        chain_pem,
        key_pem,
        client_ca_pem,
    }
}

fn nmxc_exposure(core: &Core) -> NmxcExposure {
    let Some(manager) = core.record.managers.get(NMX_CONTROLLER) else {
        return NmxcExposure::Closed;
    };
    if !cluster_enabled(&core.applied) || manager.state != ManagerState::Enabled {
        return NmxcExposure::Closed;
    }
    let certificate = core.record.certificates.get(&manager.certificate);
    let ca = core.record.ca_certificates.get(&manager.ca_certificate);
    let security = match (manager.encryption, certificate, ca) {
        (Encryption::Tls, Some(certificate), _) => GrpcSecurity::Tls {
            chain_pem: certificate.chain_pem.clone(),
            key_pem: certificate.key_pem.clone(),
        },
        (Encryption::Mtls, Some(certificate), Some(ca)) => GrpcSecurity::Mtls {
            chain_pem: certificate.chain_pem.clone(),
            key_pem: certificate.key_pem.clone(),
            client_ca_pem: ca.pem.clone(),
        },
        _ => GrpcSecurity::Plaintext,
    };
    NmxcExposure::Open {
        serving: core.apps.get(NMX_CONTROLLER).is_some_and(|run| run.running),
        security,
    }
}

/// Maps an NVUE action request to the work it performs.
fn operation(path: &[String], verb: &str, parameters: &Value) -> Result<Operation, NvosError> {
    let parts: Vec<&str> = path.iter().map(String::as_str).collect();
    let parameter = |name: &str| -> Result<String, NvosError> {
        parameters
            .get(name)
            .and_then(Value::as_str)
            .map(str::to_string)
            .ok_or_else(|| NvosError::BadRequest(format!("{verb} requires the {name} parameter")))
    };
    let app = |name: &str| -> Result<String, NvosError> {
        if CLUSTER_APPS.contains(&name) {
            Ok(name.to_string())
        } else {
            Err(NvosError::NotFound(format!("cluster application {name}")))
        }
    };
    match (parts.as_slice(), verb) {
        (["cluster", "apps", name], "@start" | "@stop") => Ok(Operation::AppRun {
            app: app(name)?,
            run: verb == "@start",
        }),
        (["cluster", "apps", name, "manager"], "@update") => {
            let state = match parameter("state")?.as_str() {
                "enabled" => ManagerState::Enabled,
                "disabled" => ManagerState::Disabled,
                other => {
                    return Err(NvosError::BadRequest(format!(
                        "'{other}' is not one of ['enabled', 'disabled']"
                    )));
                }
            };
            Ok(Operation::ManagerState {
                app: app(name)?,
                state,
            })
        }
        (["cluster", "apps", name, "manager", "certificate"], "@update") => {
            Ok(Operation::ManagerCertificate {
                app: app(name)?,
                id: parameter("cert-id")?,
            })
        }
        (["cluster", "apps", name, "manager", "ca-certificate"], "@update") => {
            Ok(Operation::ManagerCaCertificate {
                app: app(name)?,
                id: parameter("cacert-id")?,
            })
        }
        (["cluster", "apps", name, "manager", "encryption"], "@update") => {
            let mode = parameter("mode")?;
            let mode = Encryption::parse(&mode).ok_or_else(|| {
                NvosError::BadRequest(format!(
                    "'{mode}' is not one of ['disabled', 'tls', 'mtls']"
                ))
            })?;
            Ok(Operation::ManagerEncryption {
                app: app(name)?,
                mode,
            })
        }
        (["system", "security", "ca-certificate", id], "@import") => {
            Ok(Operation::ImportCaCertificate {
                id: certificate_id(id)?,
                uri: parameter("uri")?,
            })
        }
        (["system", "security", "certificate", id], "@import") => {
            Ok(Operation::ImportCertificate {
                id: certificate_id(id)?,
                public_uri: parameter("uri-public-key")?,
                private_uri: parameter("uri-private-key")?,
            })
        }
        _ => Err(NvosError::NotFound(format!(
            "action {verb} on /{}",
            path.join("/")
        ))),
    }
}

fn certificate_id(id: &str) -> Result<String, NvosError> {
    if !id.is_empty()
        && id
            .chars()
            .all(|c| c.is_ascii_alphanumeric() || c == '-' || c == '_')
    {
        Ok(id.to_string())
    } else {
        Err(NvosError::BadRequest(format!(
            "invalid certificate id {id:?}"
        )))
    }
}
