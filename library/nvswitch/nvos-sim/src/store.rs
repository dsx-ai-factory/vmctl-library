// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! Durable switch state.
//!
//! NVOS keeps its applied configuration, certificates and NMX-C partitions
//! across reboots. The simulator keeps the equivalent in one JSON document,
//! replaced atomically on every change, so a VM restart presents the switch
//! as it was left.

use std::collections::BTreeMap;
use std::fs::{self, File};
use std::io::{self, Write};
use std::path::{Path, PathBuf};
use std::sync::{Mutex, MutexGuard, PoisonError};

use serde::{Deserialize, Serialize};

const STATE_FILE: &str = "state.json";

/// Everything the switch persists.
#[derive(Clone, Debug, Default, Deserialize, Serialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct State {
    #[serde(default)]
    pub nmxc: NmxcState,
    /// NVOS's own state; `None` until the switch first boots.
    #[serde(default)]
    pub nvos: Option<crate::nvos::record::NvosRecord>,
}

/// NMX-C's durable state.
#[derive(Clone, Debug, Default, Deserialize, Serialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct NmxcState {
    /// The partitions as last applied. `None` until the first partition
    /// change: a switch that never had one boots with the factory default
    /// partition.
    #[serde(default)]
    pub partitions: Option<Vec<PartitionRecord>>,
    /// Static configuration by file name, then key.
    #[serde(default)]
    pub static_config: BTreeMap<String, BTreeMap<String, String>>,
}

/// One NMX-C partition.
#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct PartitionRecord {
    pub id: u32,
    pub name: String,
    pub gpu_uids: Vec<u64>,
}

/// A failure to load or save the switch state.
#[derive(Debug, thiserror::Error)]
pub enum StoreError {
    #[error("cannot read switch state\n  state path: {path}\n  system error: {source}")]
    Read {
        path: PathBuf,
        #[source]
        source: io::Error,
    },
    #[error(
        "switch state is not valid\n  state path: {path}\n  system error: {source}\n  hint: restore the file or remove it to return the switch to factory state"
    )]
    Parse {
        path: PathBuf,
        #[source]
        source: serde_json::Error,
    },
    #[error("cannot save switch state\n  state path: {path}\n  system error: {source}")]
    Write {
        path: PathBuf,
        #[source]
        source: io::Error,
    },
}

/// The switch state and the file that holds it.
#[derive(Debug)]
pub struct Store {
    path: PathBuf,
    state: Mutex<State>,
}

impl Store {
    /// Opens the state kept in `directory`, or factory state when there is
    /// none yet.
    pub fn open(directory: &Path) -> Result<Self, StoreError> {
        let path = directory.join(STATE_FILE);
        let state = match fs::read(&path) {
            Ok(bytes) => serde_json::from_slice(&bytes).map_err(|source| StoreError::Parse {
                path: path.clone(),
                source,
            })?,
            Err(error) if error.kind() == io::ErrorKind::NotFound => State::default(),
            Err(source) => return Err(StoreError::Read { path, source }),
        };
        Ok(Self {
            path,
            state: Mutex::new(state),
        })
    }

    /// A copy of the current state.
    pub fn snapshot(&self) -> State {
        self.lock().clone()
    }

    /// Applies `change` and saves the result. When saving fails the change is
    /// discarded, so memory never runs ahead of what a restart would load.
    pub fn update<R>(&self, change: impl FnOnce(&mut State) -> R) -> Result<R, StoreError> {
        let mut state = self.lock();
        let mut next = state.clone();
        let result = change(&mut next);
        if next != *state {
            self.write(&next)?;
            *state = next;
        }
        Ok(result)
    }

    fn write(&self, state: &State) -> Result<(), StoreError> {
        let error = |source| StoreError::Write {
            path: self.path.clone(),
            source,
        };
        let directory = self
            .path
            .parent()
            .ok_or_else(|| error(io::Error::other("state path has no parent directory")))?;
        let temporary = self.path.with_extension("json.tmp");
        let mut bytes = serde_json::to_vec_pretty(state).map_err(|source| error(source.into()))?;
        bytes.push(b'\n');
        let mut file = File::create(&temporary).map_err(error)?;
        file.write_all(&bytes).map_err(error)?;
        file.sync_all().map_err(error)?;
        fs::rename(&temporary, &self.path).map_err(error)?;
        File::open(directory)
            .and_then(|directory| directory.sync_all())
            .map_err(error)
    }

    fn lock(&self) -> MutexGuard<'_, State> {
        self.state.lock().unwrap_or_else(PoisonError::into_inner)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn partition(id: u32) -> PartitionRecord {
        PartitionRecord {
            id,
            name: format!("p{id}"),
            gpu_uids: vec![u64::from(id)],
        }
    }

    #[test]
    fn missing_state_is_factory_state() {
        let directory = tempfile::tempdir().unwrap();
        let store = Store::open(directory.path()).unwrap();
        assert_eq!(store.snapshot(), State::default());
        assert!(!directory.path().join(STATE_FILE).exists());
    }

    #[test]
    fn changes_survive_reopening() {
        let directory = tempfile::tempdir().unwrap();
        let store = Store::open(directory.path()).unwrap();
        store
            .update(|state| state.nmxc.partitions = Some(vec![partition(1)]))
            .unwrap();
        let reopened = Store::open(directory.path()).unwrap();
        assert_eq!(
            reopened.snapshot().nmxc.partitions,
            Some(vec![partition(1)])
        );
    }

    #[test]
    fn failed_save_discards_the_change() {
        let directory = tempfile::tempdir().unwrap();
        let store = Store::open(&directory.path().join("missing")).unwrap();
        let error = store
            .update(|state| state.nmxc.partitions = Some(vec![partition(1)]))
            .unwrap_err();
        assert!(matches!(error, StoreError::Write { .. }), "{error}");
        assert_eq!(store.snapshot(), State::default());
    }

    #[test]
    fn corrupt_state_names_the_file_and_recovery() {
        let directory = tempfile::tempdir().unwrap();
        fs::write(directory.path().join(STATE_FILE), b"{not json").unwrap();
        let error = Store::open(directory.path()).unwrap_err();
        let rendered = error.to_string();
        assert!(
            rendered.starts_with("switch state is not valid\n  state path: "),
            "{rendered}"
        );
        assert!(rendered.ends_with(
            "\n  hint: restore the file or remove it to return the switch to factory state"
        ));
    }
}
