// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

//! The VM BMC's Redfish OEM extensions on bmc-mock's VirtualMedia resources.
//!
//! An inserted read-only medium reports its opaque identity as `Oem.VM.MediaId`
//! and advertises `#VM.BootOnce`. That action boots the controlled system once
//! from the exact medium the caller names by `Image` and `MediaId`.
//!
//! Optionally, an HPE BMC runs `GracefulRestart` as `ForceRestart`, as HPE iLO 5
//! firmware before 2.90 did; see `legacy_graceful_restart`.

use std::collections::BTreeMap;
use std::path::PathBuf;
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};

use axum::Router;
use axum::body::{Body, Bytes};
use axum::extract::{FromRequest, Json, MatchedPath, Path, Request, State};
use axum::http::{Method, StatusCode};
use axum::middleware::Next;
use axum::response::{IntoResponse, Response};
use axum::routing::post;
use bmc_mock::libvirt::{
    BOARD_CYCLE_RETRY_WINDOW, BoardCycleOutcome, LibvirtCallbacks, LibvirtSession,
    parse_power_generation,
};
use bmc_mock::{ActionError, BmcState, VirtualMediaContents};
use serde_json::json;

use crate::media;

const DEVICE_PATH: &str = "/redfish/v1/Systems/{system_id}/VirtualMedia/{device_id}";
const BOOT_ONCE_ACTION: &str = "Actions/Oem/VM.BootOnce";
const RESET_PATH: &str = "/redfish/v1/Systems/{system_id}/Actions/ComputerSystem.Reset";
/// Larger than any Reset request body; a larger one is rejected.
const RESET_BODY_LIMIT: usize = 64 * 1024;

const HPE_RESET_PATH: &str =
    "/redfish/v1/Systems/{system_id}/Actions/Oem/Hpe/HpeComputerSystemExt.SystemReset";
/// bmc-mock's IPMI stand-in. Its `chassis_power_reset` and `dpu_legacy_boot`
/// actions restart the host without a Redfish reset.
const IPMI_PATH: &str = "/ipmi";

type CycleResult = tokio::sync::watch::Receiver<Option<Result<(), String>>>;

struct Cycle {
    result: CycleResult,
    started: std::time::Instant,
    completed: Option<std::time::Instant>,
    /// The host's power generation when the cycle ended, if the shim reported
    /// it: the vm daemon's count of the host's power transitions, whoever
    /// asked for them. A cycle that ended at a known generation answers a
    /// repeated request only while the daemon still reports that generation.
    generation: Option<i64>,
}

/// How a board cycle ended.
struct CycleEnd {
    /// When the cycle was seen to end. `None` for a provisional answer: the
    /// next request asks the backend for the cycle's result.
    completed: Option<std::time::Instant>,
    /// The host's power generation the shim reported at the end of a
    /// successful cycle.
    generation: Option<i64>,
    result: Result<(), String>,
}

#[derive(Default)]
struct BoardRequests {
    boot_policy: tokio::sync::Mutex<()>,
    cycle: tokio::sync::Mutex<Option<Cycle>>,
    /// The host power requests other than board cycles that the BMC has
    /// taken up.
    host_power: std::sync::Mutex<HostPower>,
    /// Where the last successful cycle is kept across a restart of the BMC
    /// service; see `CycleRecord`.
    record: Option<PathBuf>,
}

/// A successful board cycle as it is kept on disk, so that a client's retry
/// still joins the cycle after the BMC service restarted in between.
///
/// Only a cycle that ended at a known power generation is kept: after a
/// restart the generation is the one thing that says whether the host's power
/// is still what the cycle left. The record is removed as soon as the BMC
/// takes up any other host power request or starts another cycle, so it never
/// outlives what the running service would have remembered.
struct CycleRecord {
    power_generation: i64,
    /// Wall-clock time the cycle was seen to end, in milliseconds since the
    /// Unix epoch. The retry window of a restored cycle is measured with the
    /// guest's clock, since no other clock spans a restart. A clock set back
    /// by less than the record's age makes the cycle look younger; the
    /// generation still has to match.
    completed_unix_ms: u64,
}

impl CycleRecord {
    fn load(path: &std::path::Path) -> Option<Self> {
        let bytes = match std::fs::read(path) {
            Ok(bytes) => bytes,
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => return None,
            Err(error) => {
                tracing::warn!(%error, path = %path.display(), "could not read the board cycle record");
                return None;
            }
        };
        let kept = serde_json::from_slice::<serde_json::Value>(&bytes)
            .ok()
            .and_then(|kept| {
                Some(Self {
                    power_generation: kept.get("power_generation")?.as_i64()?,
                    completed_unix_ms: kept.get("completed_unix_ms")?.as_u64()?,
                })
            });
        if kept.is_none() {
            tracing::warn!(path = %path.display(), "ignoring an unreadable board cycle record");
        }
        kept
    }

    /// Writes the record so that a reader sees the old file or the new one.
    ///
    /// The bytes are staged in a new file beside the record and renamed over
    /// it. The staging file is created exclusively under a name of its own, so
    /// staging never opens or truncates a file that is already there, whatever
    /// it is called. It is removed if the write fails. One left behind by a
    /// crash is never read: only the record's own path is.
    fn save(&self, path: &std::path::Path) -> std::io::Result<()> {
        use std::io::Write;
        let kept = json!({
            "power_generation": self.power_generation,
            "completed_unix_ms": self.completed_unix_ms,
        });
        let (staged, mut file) = Self::stage(path)?;
        let written = file
            .write_all(kept.to_string().as_bytes())
            .and_then(|()| file.sync_all())
            .and_then(|()| std::fs::rename(&staged, path));
        if written.is_err() {
            // Ours alone: it was created here and nothing else knows its name.
            std::fs::remove_file(&staged).ok();
        }
        written
    }

    /// Creates the staging file for `path` in its directory, which keeps the
    /// rename on one filesystem. Its name is short and does not contain the
    /// record's, so it fits wherever the record's name fits. It carries the
    /// process, the time and a count, and a name that is taken all the same
    /// is not reused: the next one is tried.
    fn stage(path: &std::path::Path) -> std::io::Result<(PathBuf, std::fs::File)> {
        static STAGED: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(0);
        if path.file_name().is_none() {
            return Err(std::io::Error::new(
                std::io::ErrorKind::InvalidInput,
                "the board cycle record path names no file",
            ));
        }
        let mut taken = None;
        for _ in 0..16 {
            let nanos = std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .map_or(0, |since| since.as_nanos());
            // At most 72 bytes: 15, and three numbers of at most 10, 39 and
            // 20 digits with their separators.
            let staged = format!(
                ".board-cycle.{}.{nanos}.{}.staging",
                std::process::id(),
                STAGED.fetch_add(1, Ordering::Relaxed)
            );
            let staged = path.with_file_name(staged);
            match std::fs::OpenOptions::new()
                .write(true)
                .create_new(true)
                .open(&staged)
            {
                Ok(file) => return Ok((staged, file)),
                Err(error) if error.kind() == std::io::ErrorKind::AlreadyExists => {
                    taken = Some(error);
                }
                Err(error) => return Err(error),
            }
        }
        Err(taken.unwrap_or_else(|| std::io::Error::other("no staging file name is free")))
    }

    /// How long ago the cycle ended, by the wall clock. `None` if the clock
    /// is before the recorded time.
    fn age(&self) -> Option<std::time::Duration> {
        let completed = std::time::UNIX_EPOCH
            .checked_add(std::time::Duration::from_millis(self.completed_unix_ms))?;
        std::time::SystemTime::now().duration_since(completed).ok()
    }
}

#[derive(Default)]
struct HostPower {
    /// Requests the BMC is passing on whose outcome is not known yet.
    pending: usize,
    /// When a request was last known to have reached the host, or to possibly
    /// have.
    last_accepted: Option<std::time::Instant>,
}

/// A host power request the BMC is passing on. Dropping it records the request
/// as accepted at that moment; `refused` records that it never reached the
/// host. A request whose handling is abandoned, by a disconnected client or a
/// panic, therefore counts as accepted: its outcome is unknown.
struct HostPowerNote<'a> {
    requests: &'a BoardRequests,
    refused: bool,
}

impl HostPowerNote<'_> {
    /// The request is known not to have reached the host. It leaves no trace:
    /// a cycle's retries are as they were before it.
    fn refused(mut self) {
        self.refused = true;
    }
}

impl Drop for HostPowerNote<'_> {
    fn drop(&mut self) {
        let mut host_power = self.requests.host_power();
        host_power.pending -= 1;
        if !self.refused {
            host_power.last_accepted = Some(std::time::Instant::now());
        }
    }
}

impl BoardRequests {
    fn host_power(&self) -> std::sync::MutexGuard<'_, HostPower> {
        // The state stays consistent if a holder panics: each update is one
        // assignment.
        self.host_power
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner)
    }

    /// Notes a host power request that is not a board cycle, right before the
    /// BMC passes it on. While its outcome is open the request counts, so it
    /// cannot reach the host while a cycle request still joins an earlier
    /// cycle. It is recorded as accepted when the outcome is known, not when
    /// it is noted: the backend runs an accepted request after a cycle that
    /// started in between, and that cycle's result must not answer later
    /// requests either.
    ///
    /// The kept cycle must not answer a retry after a restart either. It goes
    /// before the request is passed on, and is not written back if the request
    /// turns out to be refused: after a restart such a retry runs a new cycle,
    /// which is the safe side. If the kept cycle cannot be made unusable, the
    /// request must not be passed on: the error says why, and nothing is
    /// noted.
    fn note_host_power(&self) -> Result<HostPowerNote<'_>, String> {
        let mut host_power = self.host_power();
        self.forget_record()?;
        host_power.pending += 1;
        drop(host_power);
        Ok(HostPowerNote {
            requests: self,
            refused: false,
        })
    }

    /// Whether a host power request was accepted at or after `at`, or one is
    /// still being passed on.
    fn host_power_since(&self, at: std::time::Instant) -> bool {
        let host_power = self.host_power();
        host_power.pending > 0
            || host_power
                .last_accepted
                .is_some_and(|accepted| accepted >= at)
    }

    /// Whether a cycle still takes requests: it runs, or it ended within the
    /// retry window and the BMC has accepted no other host power request since
    /// it started. Such a request changes the host's power after the cycle, or
    /// after it started: bmc-mock accepts a request at once and the backend
    /// runs it when the cycle has ended. A cycle request that follows the
    /// ended cycle is then a new one.
    fn takes_requests(&self, cycle: &Cycle) -> bool {
        cycle.completed.is_none_or(|at| {
            at.elapsed() < BOARD_CYCLE_RETRY_WINDOW && !self.host_power_since(cycle.started)
        })
    }

    /// The requests of a BMC that keeps its last successful cycle in `record`
    /// across restarts. A cycle found there that is still within its retry
    /// window is remembered as if this service had run it.
    fn restoring(record: Option<PathBuf>) -> Self {
        let restored = record
            .as_deref()
            .and_then(CycleRecord::load)
            .and_then(|kept| {
                let age = kept.age().filter(|age| *age < BOARD_CYCLE_RETRY_WINDOW)?;
                // The cycle counts as started when it ended: every host power
                // request this service takes up is later than that.
                let completed = std::time::Instant::now().checked_sub(age)?;
                Some(Cycle {
                    result: tokio::sync::watch::channel(Some(Ok(()))).1,
                    started: completed,
                    completed: Some(completed),
                    generation: Some(kept.power_generation),
                })
            });
        let expired = restored.is_none();
        let requests = Self {
            cycle: tokio::sync::Mutex::new(restored),
            record,
            ..Self::default()
        };
        if expired {
            // Nothing was restored, and what is there is not a usable record
            // (none, an expired one, or not a record). A failure to clear it
            // is reported when a cycle or a host power request needs it gone.
            requests.forget_record().ok();
        }
        requests
    }

    /// Makes the kept cycle unusable after a restart, if there is one: the
    /// file is removed, or, if it cannot be removed, emptied, which a restart
    /// reads as no record.
    ///
    /// An error means a record may still be there to answer a cycle request
    /// after a restart. Nothing in memory outlives a restart, so the caller
    /// must then not do what would make that record stale: start another
    /// cycle, or pass on a host power request.
    fn forget_record(&self) -> Result<(), String> {
        let Some(path) = self.record.as_deref() else {
            return Ok(());
        };
        let removal = match std::fs::remove_file(path) {
            Ok(()) => return Ok(()),
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => return Ok(()),
            Err(error) => error,
        };
        // A file in a directory that takes no changes can often still be
        // written.
        match std::fs::File::create(path).and_then(|emptied| emptied.sync_all()) {
            Ok(()) => {
                tracing::warn!(error = %removal, path = %path.display(), "could not remove the board cycle record; emptied it instead");
                Ok(())
            }
            Err(error) => {
                tracing::error!(removal = %removal, %error, path = %path.display(), "the board cycle record can be neither removed nor emptied");
                Err(format!(
                    "the board cycle record {} can be neither removed ({removal}) nor emptied ({error})",
                    path.display()
                ))
            }
        }
    }

    /// Keeps a successful cycle that ended at a known generation, unless the
    /// BMC has taken up another host power request since the cycle started.
    /// The check and the write are one step for `note_host_power`, which
    /// removes the record under the same lock.
    fn keep_record(&self, cycle: &Cycle, result: &Result<(), String>) {
        let (Some(path), Some(power_generation), Ok(())) =
            (self.record.as_deref(), cycle.generation, result)
        else {
            return;
        };
        let host_power = self.host_power();
        if host_power.pending > 0
            || host_power
                .last_accepted
                .is_some_and(|accepted| accepted >= cycle.started)
        {
            return;
        }
        let age = cycle.completed.map(|at| at.elapsed()).unwrap_or_default();
        let completed = std::time::SystemTime::now()
            .checked_sub(age)
            .and_then(|at| at.duration_since(std::time::UNIX_EPOCH).ok());
        let Some(completed) = completed else {
            return;
        };
        let kept = CycleRecord {
            power_generation,
            completed_unix_ms: u64::try_from(completed.as_millis()).unwrap_or(u64::MAX),
        };
        // Written under the lock: a host power request noted from now on
        // removes the record after this write, not before it.
        if let Err(error) = kept.save(path) {
            tracing::warn!(%error, path = %path.display(), "could not keep the board cycle record");
        }
        drop(host_power);
    }

    /// Runs a board cycle, or joins the one that runs or that ended within
    /// its retry window.
    ///
    /// A cycle that ended at a known power generation answers the request only
    /// if `current_generation` still reads that generation: the vm daemon
    /// counts every change to the host's power, also those this BMC did not
    /// make, so an equal value says the host's power is what the cycle left.
    /// A generation that differs or cannot be read runs a new cycle. A cycle
    /// that ended without a reported generation (a shim or a daemon without
    /// it) is remembered as before, from this BMC's own requests alone.
    async fn cycle<Current>(
        self: &Arc<Self>,
        current_generation: impl FnOnce() -> Current,
        run: impl Future<Output = CycleEnd> + Send + 'static,
    ) -> Result<(), String>
    where
        Current: Future<Output = Option<i64>>,
    {
        let mut slot = self.cycle.lock().await;
        let mut joined = None;
        if let Some(active) = slot.as_ref().filter(|c| self.takes_requests(c)) {
            let unchanged = match (active.completed, active.generation) {
                (Some(_), Some(ended_at)) => {
                    let current = current_generation().await;
                    if current != Some(ended_at) {
                        tracing::info!(
                            ended_at,
                            ?current,
                            "the host's power generation is not the one the last board cycle ended at; running a new cycle"
                        );
                    }
                    // The read took time: the window may have ended, or a
                    // host power request may have been taken up meanwhile.
                    current == Some(ended_at) && self.takes_requests(active)
                }
                _ => true,
            };
            if unchanged {
                joined = Some(active.result.clone());
            }
        }
        let mut completion = if let Some(joined) = joined {
            joined
        } else {
            let (finished, waiting) = tokio::sync::watch::channel(None);
            // The cycle about to run makes the kept one stale, also if it
            // fails. Without this the cycle is not started.
            self.forget_record()?;
            *slot = Some(Cycle {
                result: waiting.clone(),
                started: std::time::Instant::now(),
                completed: None,
                generation: None,
            });
            let requests = self.clone();
            // A disconnected Redfish client must not cancel power restoration or logging.
            tokio::spawn(async move {
                let CycleEnd {
                    completed: completed_at,
                    generation,
                    result,
                } = match tokio::spawn(run).await {
                    Ok(end) => end,
                    Err(error) => {
                        tracing::warn!(%error, "board power cycle task ended unexpectedly");
                        CycleEnd {
                            completed: Some(std::time::Instant::now()),
                            generation: None,
                            result: Err("board power cycle task ended unexpectedly".to_owned()),
                        }
                    }
                };
                let mut slot = requests.cycle.lock().await;
                if let Some(at) = completed_at {
                    if let Some(cycle) = slot.as_mut() {
                        cycle.completed = Some(at);
                        cycle.generation = generation;
                        requests.keep_record(cycle, &result);
                    }
                    finished.send_replace(Some(result));
                } else {
                    finished.send_replace(Some(result));
                    // A pending response is provisional. The next request
                    // should ask the actor for the actual cycle result.
                    *slot = None;
                }
            });
            waiting
        };
        drop(slot);
        completion
            .wait_for(Option::is_some)
            .await
            .map_err(|e| e.to_string())?
            .clone()
            .expect("completion has a result")
    }
}

#[cfg(test)]
mod board_request_tests {
    use super::*;
    use std::time::{Duration, Instant};

    /// A cycle request to a BMC whose shim reports no power generation: the
    /// cycle ends at no known generation and none can be read.
    async fn cycle(
        requests: &Arc<BoardRequests>,
        run: impl Future<Output = (Option<Instant>, Result<(), String>)> + Send + 'static,
    ) -> Result<(), String> {
        requests
            .cycle(|| async { None }, async move {
                let (completed, result) = run.await;
                CycleEnd {
                    completed,
                    generation: None,
                    result,
                }
            })
            .await
    }

    /// A host whose power generation the tests set, and the cycles run on it.
    #[derive(Clone, Default)]
    struct Host {
        generation: Arc<std::sync::atomic::AtomicI64>,
        cycles: Arc<std::sync::atomic::AtomicUsize>,
        /// The daemon cannot be read.
        unreadable: Arc<AtomicBool>,
    }

    impl Host {
        fn cycles(&self) -> usize {
            self.cycles.load(Ordering::SeqCst)
        }

        /// Something other than this BMC changes the host's power.
        fn change_power(&self) {
            self.generation.fetch_add(2, Ordering::SeqCst);
        }

        /// A cycle request. A new cycle advances the generation, as the board
        /// device's off and on do, and ends at the value it leaves.
        async fn cycle(&self, requests: &Arc<BoardRequests>) -> Result<(), String> {
            let (reader, host) = (self.clone(), self.clone());
            requests
                .cycle(
                    || async move {
                        (!reader.unreadable.load(Ordering::SeqCst))
                            .then(|| reader.generation.load(Ordering::SeqCst))
                    },
                    async move {
                        host.cycles.fetch_add(1, Ordering::SeqCst);
                        CycleEnd {
                            completed: Some(Instant::now()),
                            generation: Some(host.generation.fetch_add(4, Ordering::SeqCst) + 4),
                            result: Ok(()),
                        }
                    },
                )
                .await
        }
    }

    #[tokio::test]
    async fn a_repeated_cycle_request_joins_only_at_the_generation_the_cycle_ended_at() {
        let requests = Arc::new(BoardRequests::default());
        let host = Host::default();
        assert!(host.cycle(&requests).await.is_ok());
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 1, "a retry joins at an unchanged generation");

        // The host's power changed without this BMC: a `vm` command, another
        // BMC, the guest powering itself off. The BMC took up no request, so
        // only the generation says the cycle's result is stale.
        host.change_power();
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 2, "a changed generation runs a new cycle");
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 2, "the new cycle has its own retries");

        // A generation that cannot be read confirms nothing.
        host.unreadable.store(true, Ordering::SeqCst);
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(
            host.cycles(),
            3,
            "an unreadable generation runs a new cycle"
        );
        host.unreadable.store(false, Ordering::SeqCst);
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 3);

        // The BMC's own requests and the retry window still end the retries
        // at an unchanged generation.
        drop(requests.note_host_power().unwrap());
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 4, "a host power request ends the retries");
        {
            let mut slot = requests.cycle.lock().await;
            slot.as_mut().unwrap().completed = Some(Instant::now() - BOARD_CYCLE_RETRY_WINDOW);
        }
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 5, "the retry window ends the retries");
    }

    #[tokio::test]
    async fn a_cycle_without_a_reported_generation_is_remembered_as_before() {
        // A shim or a daemon without the generation: the cycle ends at none.
        // The generation is then never read, and the BMC's own requests alone
        // decide, as they did before.
        let requests = Arc::new(BoardRequests::default());
        let unread = || async { panic!("no generation to compare with") };
        let ran = Arc::new(std::sync::atomic::AtomicUsize::new(0));
        let run = || {
            let ran = ran.clone();
            async move {
                ran.fetch_add(1, Ordering::SeqCst);
                CycleEnd {
                    completed: Some(Instant::now()),
                    generation: None,
                    result: Ok(()),
                }
            }
        };
        assert!(requests.cycle(unread, run()).await.is_ok());
        assert!(requests.cycle(unread, run()).await.is_ok());
        assert_eq!(ran.load(Ordering::SeqCst), 1, "a retry joins");
        drop(requests.note_host_power().unwrap());
        assert!(requests.cycle(unread, run()).await.is_ok());
        assert_eq!(ran.load(Ordering::SeqCst), 2, "a new cycle runs");
    }

    /// Keeping a cycle touches no file but the record. The record was once
    /// staged at its `.tmp` sibling, which truncated and then renamed away
    /// whatever was there: with the record at `accounts.json`, a BMC state
    /// file at `accounts.tmp`.
    #[tokio::test]
    async fn keeping_a_cycle_leaves_every_other_file_as_it_is() {
        let directory = tempfile::tempdir().unwrap();
        let record = directory.path().join("accounts.json");
        let sibling = directory.path().join("accounts.tmp");
        let accounts = b"{\"accounts\":\"kept byte for byte\"}\n";
        std::fs::write(&sibling, accounts).unwrap();
        let host = Host::default();
        let requests = restarted(&record);
        for cycles in 1..=3 {
            assert!(host.cycle(&requests).await.is_ok());
            assert_eq!(host.cycles(), cycles);
            assert_eq!(std::fs::read(&sibling).unwrap(), accounts);
            let kept = CycleRecord::load(&record).expect("the cycle is kept");
            assert_eq!(
                kept.power_generation,
                host.generation.load(Ordering::SeqCst)
            );
            assert!(kept.age().is_some_and(|age| age < Duration::from_secs(5)));
            let mut files: Vec<_> = std::fs::read_dir(directory.path())
                .unwrap()
                .map(|entry| entry.unwrap().file_name())
                .collect();
            files.sort();
            assert_eq!(
                files,
                ["accounts.json", "accounts.tmp"],
                "no staging file is left"
            );
            // The next request must run a new cycle, which writes again.
            host.change_power();
        }
        // The record restores the cycle after a restart.
        let kept = CycleRecord::load(&record).unwrap();
        CycleRecord {
            power_generation: host.generation.load(Ordering::SeqCst),
            ..kept
        }
        .save(&record)
        .unwrap();
        assert!(host.cycle(&restarted(&record)).await.is_ok());
        assert_eq!(host.cycles(), 3, "the kept cycle answers");
        assert_eq!(std::fs::read(&sibling).unwrap(), accounts);

        // A failed write removes its staging file and leaves the rest alone:
        // here the record's path is taken by a directory, so the rename fails.
        std::fs::remove_file(&record).unwrap();
        std::fs::create_dir(&record).unwrap();
        std::fs::write(record.join("occupied"), "").unwrap();
        assert!(kept.save(&record).is_err());
        let mut files: Vec<_> = std::fs::read_dir(directory.path())
            .unwrap()
            .map(|entry| entry.unwrap().file_name())
            .collect();
        files.sort();
        assert_eq!(files, ["accounts.json", "accounts.tmp"]);
        assert_eq!(std::fs::read(&sibling).unwrap(), accounts);
    }

    /// The staging file's name does not grow with the record's: a record
    /// whose name is as long as a file name may be is still kept.
    #[tokio::test]
    async fn a_record_with_the_longest_file_name_is_kept() {
        let directory = tempfile::tempdir().unwrap();
        let record = directory.path().join("r".repeat(255));
        if std::fs::write(&record, "").is_err() {
            eprintln!("skipped: this filesystem takes no 255-byte file name");
            return;
        }
        std::fs::remove_file(&record).unwrap();
        let host = Host::default();
        let requests = restarted(&record);
        assert!(host.cycle(&requests).await.is_ok());
        let kept = CycleRecord::load(&record).expect("the cycle is kept");
        assert_eq!(
            kept.power_generation,
            host.generation.load(Ordering::SeqCst)
        );
        assert!(host.cycle(&restarted(&record)).await.is_ok());
        assert_eq!(host.cycles(), 1, "and answers after a restart");
        assert_eq!(std::fs::read_dir(directory.path()).unwrap().count(), 1);
    }

    /// A staging file left by a crash is not a record, and its name is not
    /// reused.
    #[tokio::test]
    async fn a_leftover_staging_file_is_never_read_as_the_record() {
        let directory = tempfile::tempdir().unwrap();
        let record = directory.path().join("board-cycle.json");
        let (leftover, mut file) = CycleRecord::stage(&record).unwrap();
        std::io::Write::write_all(
            &mut file,
            json!({"power_generation": 0, "completed_unix_ms": u64::MAX / 4})
                .to_string()
                .as_bytes(),
        )
        .unwrap();
        drop(file);
        let before = std::fs::read(&leftover).unwrap();
        assert!(CycleRecord::load(&record).is_none());
        let host = Host::default();
        let requests = restarted(&record);
        assert!(requests.cycle.lock().await.is_none(), "nothing is restored");
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 1, "a cycle runs");
        assert_eq!(
            std::fs::read(&leftover).unwrap(),
            before,
            "and it is left alone"
        );
        assert!(CycleRecord::load(&record).is_some());
    }

    /// A record that can be neither removed nor emptied may answer after a
    /// restart, so neither a cycle nor a host power request goes ahead.
    #[tokio::test]
    async fn a_record_that_cannot_be_cleared_stops_cycles_and_host_power_requests() {
        let directory = tempfile::tempdir().unwrap();
        let record = directory.path().join("board-cycle.json");
        // A directory with a file in it: `remove_file` and `File::create`
        // both fail on it for every user, root included.
        std::fs::create_dir(&record).unwrap();
        std::fs::write(record.join("occupied"), "").unwrap();
        let host = Host::default();
        let requests = restarted(&record);
        let refused = host.cycle(&requests).await.unwrap_err();
        assert!(refused.contains("can be neither removed"), "{refused}");
        assert_eq!(host.cycles(), 0, "no cycle ran");
        assert!(requests.cycle.lock().await.is_none(), "none is remembered");
        let refused = requests.note_host_power().err().unwrap();
        assert!(refused.contains("can be neither removed"), "{refused}");
        assert_eq!(requests.host_power().pending, 0, "nothing is noted");
        assert!(requests.host_power().last_accepted.is_none());

        std::fs::remove_dir_all(&record).unwrap();
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 1);
        assert!(record.is_file());
    }

    /// A record that cannot be removed but can be written is emptied, and an
    /// empty record restores nothing.
    #[tokio::test]
    async fn a_record_that_cannot_be_removed_is_emptied() {
        use std::os::unix::fs::PermissionsExt;
        let directory = tempfile::tempdir().unwrap();
        let record = directory.path().join("board-cycle.json");
        let host = Host::default();
        let requests = restarted(&record);
        assert!(host.cycle(&requests).await.is_ok());
        assert!(record.metadata().unwrap().len() > 0);

        // A directory that takes no changes keeps the file from being
        // removed, except for a user who is not bound by permissions.
        let probe = directory.path().join("probe");
        std::fs::write(&probe, "").unwrap();
        let locked = std::fs::Permissions::from_mode(0o555);
        std::fs::set_permissions(directory.path(), locked).unwrap();
        let unlock = || {
            std::fs::set_permissions(directory.path(), std::fs::Permissions::from_mode(0o755))
                .unwrap();
        };
        if std::fs::remove_file(&probe).is_ok() {
            unlock();
            eprintln!("skipped: this user removes files from a read-only directory");
            return;
        }
        let noted = requests.note_host_power().map(drop);
        let emptied = record.metadata().map(|file| file.len());
        unlock();
        assert_eq!(noted, Ok(()), "the request goes ahead");
        assert_eq!(emptied.unwrap(), 0, "the record is emptied in place");
        let requests = restarted(&record);
        assert!(requests.cycle.lock().await.is_none(), "nothing is restored");
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 2, "a new cycle runs after the restart");
    }

    /// The BMC service as a restart leaves it: nothing in memory, the record
    /// file as the previous service left it.
    fn restarted(record: &std::path::Path) -> Arc<BoardRequests> {
        Arc::new(BoardRequests::restoring(Some(record.to_owned())))
    }

    #[tokio::test]
    async fn a_retry_after_a_restart_joins_the_cycle_at_an_unchanged_generation() {
        let directory = tempfile::tempdir().unwrap();
        let record = directory.path().join("board-cycle.json");
        let host = Host::default();

        let requests = restarted(&record);
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 1);
        assert!(record.exists(), "a successful cycle is kept");

        // The same request again after a restart, the host's power untouched.
        let requests = restarted(&record);
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(
            host.cycles(),
            1,
            "the retry joins the cycle before the restart"
        );
        let requests = restarted(&record);
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 1, "also after a second restart");

        // The host's power changed while the service was down.
        host.change_power();
        let requests = restarted(&record);
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 2, "a changed generation runs a new cycle");
        assert!(record.exists(), "and the new cycle is kept in its place");

        // The generation cannot be read after the restart.
        host.unreadable.store(true, Ordering::SeqCst);
        let requests = restarted(&record);
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(
            host.cycles(),
            3,
            "an unreadable generation runs a new cycle"
        );
        host.unreadable.store(false, Ordering::SeqCst);
    }

    #[tokio::test]
    async fn a_restart_restores_no_cycle_that_the_running_service_would_not_remember() {
        let directory = tempfile::tempdir().unwrap();
        let record = directory.path().join("board-cycle.json");
        let host = Host::default();

        // A host power request the BMC took up after the cycle. The record
        // goes when the request is noted, whatever its outcome turns out to
        // be: the service may not live to learn it.
        let requests = restarted(&record);
        assert!(host.cycle(&requests).await.is_ok());
        let note = requests.note_host_power().unwrap();
        assert!(
            !record.exists(),
            "an open host power request removes the record"
        );
        note.refused();
        assert!(!record.exists(), "a refused one does not bring it back");
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(
            host.cycles(),
            1,
            "the running service still joins: nothing reached the host"
        );
        let requests = restarted(&record);
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(
            host.cycles(),
            2,
            "after a restart the request runs a new cycle"
        );

        // A request taken up after the restart ends the restored cycle's
        // retries like any other.
        let requests = restarted(&record);
        drop(requests.note_host_power().unwrap());
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 3);

        // The retry window, measured across the restart.
        let aged = |age: Duration| {
            let completed = std::time::SystemTime::now() - age;
            CycleRecord {
                power_generation: host.generation.load(Ordering::SeqCst),
                completed_unix_ms: completed
                    .duration_since(std::time::UNIX_EPOCH)
                    .unwrap()
                    .as_millis() as u64,
            }
            .save(&record)
            .unwrap();
        };
        aged(BOARD_CYCLE_RETRY_WINDOW - Duration::from_secs(5));
        assert!(host.cycle(&restarted(&record)).await.is_ok());
        assert_eq!(host.cycles(), 3, "a cycle within its window is restored");
        aged(BOARD_CYCLE_RETRY_WINDOW);
        let requests = restarted(&record);
        assert!(!record.exists(), "an expired record is removed");
        assert!(host.cycle(&requests).await.is_ok());
        assert_eq!(host.cycles(), 4, "a cycle past its window is not");
        // A record from the future (the clock was set back) and one that is
        // not a record are ignored.
        CycleRecord {
            power_generation: host.generation.load(Ordering::SeqCst),
            completed_unix_ms: u64::MAX / 2,
        }
        .save(&record)
        .unwrap();
        assert!(host.cycle(&restarted(&record)).await.is_ok());
        assert_eq!(host.cycles(), 5);
        std::fs::write(&record, "not a record").unwrap();
        assert!(host.cycle(&restarted(&record)).await.is_ok());
        assert_eq!(host.cycles(), 6);

        // Only a successful cycle that ended at a known generation is kept.
        for (generation, result) in [
            (None, Ok(())),
            (Some(7), Err("board cycle failed".to_owned())),
        ] {
            let requests = restarted(&record);
            drop(requests.note_host_power().unwrap());
            let outcome = result.clone();
            let ended = requests
                .cycle(|| async { Some(7) }, async move {
                    CycleEnd {
                        completed: Some(Instant::now()),
                        generation,
                        result: outcome,
                    }
                })
                .await;
            assert_eq!(ended, result);
            assert!(!record.exists(), "{generation:?} {result:?}");
        }
    }

    #[tokio::test]
    async fn panicked_board_cycle_wakes_waiters_and_expires() {
        let requests = Arc::new(BoardRequests::default());
        let failed = tokio::time::timeout(
            Duration::from_secs(2),
            cycle(&requests, async { panic!("simulated board cycle panic") }),
        )
        .await
        .expect("the board cycle must report its panic to the caller");
        assert_eq!(
            failed,
            Err("board power cycle task ended unexpectedly".to_owned())
        );
        let retry = cycle(&requests, async { (Some(Instant::now()), Ok(())) }).await;
        assert_eq!(retry, failed);

        {
            let mut slot = requests.cycle.lock().await;
            slot.as_mut().unwrap().completed = Some(Instant::now() - BOARD_CYCLE_RETRY_WINDOW);
        }
        assert!(
            cycle(&requests, async { (Some(Instant::now()), Ok(())) })
                .await
                .is_ok()
        );
    }

    #[tokio::test]
    async fn a_host_power_request_ends_a_board_cycles_retries() {
        let requests = Arc::new(BoardRequests::default());
        let failing = || async { (Some(Instant::now()), Err("cycle failed".to_owned())) };
        let passing = || async { (Some(Instant::now()), Ok(())) };
        // A power request accepted before the cycle leaves its retries alone.
        drop(requests.note_host_power().unwrap());
        assert!(cycle(&requests, failing()).await.is_err());
        assert!(cycle(&requests, passing()).await.is_err(), "a retry joins");
        drop(requests.note_host_power().unwrap());
        assert!(
            cycle(&requests, passing()).await.is_ok(),
            "a new cycle runs"
        );

        // Refused power requests leave the retries alone, also when they
        // overlap and whatever order their outcomes arrive in.
        let (first, second) = (
            requests.note_host_power().unwrap(),
            requests.note_host_power().unwrap(),
        );
        first.refused();
        second.refused();
        assert!(cycle(&requests, failing()).await.is_ok(), "a retry joins");
        let (first, second) = (
            requests.note_host_power().unwrap(),
            requests.note_host_power().unwrap(),
        );
        second.refused();
        first.refused();
        assert!(cycle(&requests, failing()).await.is_ok(), "a retry joins");
        // An accepted request among them ends the retries.
        let (refused, accepted) = (
            requests.note_host_power().unwrap(),
            requests.note_host_power().unwrap(),
        );
        drop(accepted);
        refused.refused();
        assert!(
            cycle(&requests, failing()).await.is_err(),
            "a new cycle runs"
        );

        // A request counts while its outcome is open, and it is accepted when
        // the outcome is known: a cycle that started in between has no
        // retries afterwards, because the backend runs the request after it.
        let open = requests.note_host_power().unwrap();
        assert!(
            cycle(&requests, passing()).await.is_ok(),
            "a new cycle runs"
        );
        assert!(
            cycle(&requests, failing()).await.is_err(),
            "a new cycle runs"
        );
        drop(open);
        assert!(
            cycle(&requests, passing()).await.is_ok(),
            "a new cycle runs"
        );
        assert!(cycle(&requests, failing()).await.is_ok(), "a retry joins");

        // A request whose handling is abandoned counts as accepted, and does
        // not stay open.
        {
            let _abandoned = requests.note_host_power().unwrap();
        }
        assert!(
            cycle(&requests, failing()).await.is_err(),
            "a new cycle runs"
        );
        assert!(cycle(&requests, passing()).await.is_err(), "a retry joins");
        let abandoned = tokio::spawn({
            let requests = requests.clone();
            async move {
                let _note = requests.note_host_power().unwrap();
                panic!("simulated panic while a host power request is passed on");
            }
        });
        assert!(abandoned.await.is_err());
        assert!(
            cycle(&requests, passing()).await.is_ok(),
            "a new cycle runs"
        );
        assert!(cycle(&requests, failing()).await.is_ok(), "a retry joins");
        drop(requests.note_host_power().unwrap());
        assert!(
            cycle(&requests, passing()).await.is_ok(),
            "a new cycle runs"
        );

        // A power request accepted while a cycle runs: requests join the cycle
        // until it ends, and none after that.
        {
            let mut slot = requests.cycle.lock().await;
            slot.as_mut().unwrap().completed = Some(Instant::now() - BOARD_CYCLE_RETRY_WINDOW);
        }
        let (release, held) = tokio::sync::oneshot::channel::<()>();
        let running = tokio::spawn({
            let requests = requests.clone();
            async move {
                cycle(&requests, async {
                    held.await.ok();
                    (Some(Instant::now()), Err("cycle failed".to_owned()))
                })
                .await
            }
        });
        while requests
            .cycle
            .lock()
            .await
            .as_ref()
            .is_none_or(|cycle| cycle.completed.is_some())
        {
            tokio::task::yield_now().await;
        }
        drop(requests.note_host_power().unwrap());
        let joined = tokio::spawn({
            let requests = requests.clone();
            async move { cycle(&requests, async { (Some(Instant::now()), Ok(())) }).await }
        });
        tokio::time::sleep(Duration::from_millis(50)).await;
        release.send(()).unwrap();
        assert!(running.await.unwrap().is_err());
        assert!(
            joined.await.unwrap().is_err(),
            "a retry joins while it runs"
        );
        assert!(
            cycle(&requests, passing()).await.is_ok(),
            "a new cycle runs"
        );
    }
}

/// Where the extensions find the medium behind each drive.
pub(crate) struct VmMedia {
    pub(crate) callbacks: Arc<LibvirtCallbacks>,
    pub(crate) domain: String,
    pub(crate) virsh_path: std::path::PathBuf,
    pub(crate) uri: String,
    /// Redfish virtual-media device ID to libvirt target, as configured for the backend.
    pub(crate) targets: BTreeMap<String, String>,
}

impl VmMedia {
    async fn board_command(&self, command: &str) -> Result<(), String> {
        let output = tokio::process::Command::new(&self.virsh_path)
            .args(["--connect", &self.uri, command, &self.domain])
            .output()
            .await
            .map_err(|e| e.to_string())?;
        if output.status.success() {
            Ok(())
        } else {
            Err(format!(
                "{command} failed ({}): {}",
                output.status,
                String::from_utf8_lossy(&output.stderr)
            ))
        }
    }

    /// The host's power generation as the vm daemon reports it now, read
    /// through the backend so that it follows every power command the backend
    /// has already run. `None` if the shim or the daemon cannot report it.
    async fn power_generation(&self) -> Option<i64> {
        let mut session = self.callbacks.session().await.ok()?;
        power_generation(&mut session, &self.domain).await
    }

    fn target(&self, device_id: &str) -> Result<&str, ActionError> {
        self.targets
            .get(device_id)
            .map(String::as_str)
            .ok_or_else(|| {
                ActionError::BadRequest(eyre::eyre!(
                    "virtual media device {device_id} has no libvirt target"
                ))
            })
    }

    async fn identity(&self, device_id: &str) -> Result<Option<String>, ActionError> {
        let target = self.target(device_id)?;
        let mut session = self.callbacks.session().await?;
        media::inserted_identity(&mut session, &self.domain, target).await
    }

    async fn boot_once(
        &self,
        device_id: &str,
        media_id: &str,
        requests: &BoardRequests,
    ) -> Result<(), ActionError> {
        let target = self.target(device_id)?;
        let mut session = self.callbacks.session().await?;
        // The boot's start or reset is a host power request like a Redfish
        // reset. A repeated request for an accepted boot sends none, and one
        // the shim refused did not reach the host.
        media::boot_media_once(
            &mut session,
            &self.domain,
            target,
            media_id,
            || {
                requests
                    .note_host_power()
                    .map_err(|error| ActionError::Internal(eyre::eyre!(error)))
            },
            HostPowerNote::refused,
        )
        .await
    }
}

/// Reads the host's power generation with the shim's `power-generation`
/// command. A shim without the command, or a daemon that rejects the request,
/// fails it; that is `None`, as is a reply that is not the shim's report.
async fn power_generation(session: &mut LibvirtSession, domain: &str) -> Option<i64> {
    match session.virsh(["power-generation", domain]).await {
        Ok(output) => parse_power_generation(&output.stdout),
        Err(error) => {
            tracing::debug!(?error, "the host's power generation is not available");
            None
        }
    }
}

/// Adds the extensions to a bmc-mock machine router.
///
/// `legacy_graceful_restart` turns on the HPE iLO 5 restart emulation; it is
/// read per request, so it can be set once the BMC's vendor is known.
pub(crate) fn extend(
    router: Router<BmcState<LibvirtCallbacks>>,
    state: &BmcState<LibvirtCallbacks>,
    vm: Arc<VmMedia>,
    legacy_graceful_restart: Arc<AtomicBool>,
    board_attached: bool,
    board_cycle_record: Option<PathBuf>,
) -> Router<BmcState<LibvirtCallbacks>> {
    let requests = Arc::new(BoardRequests::restoring(
        board_cycle_record.filter(|_| board_attached),
    ));
    let action_vm = vm.clone();
    let action_requests = requests.clone();
    let board_vm = vm.clone();
    let board_state = state.clone();
    router
        .route(
            &format!("{DEVICE_PATH}/{BOOT_ONCE_ACTION}"),
            post(
                move |state: State<BmcState<LibvirtCallbacks>>,
                      path: Path<(String, String)>,
                      request: Json<serde_json::Value>| {
                    boot_once(
                        state,
                        path,
                        request,
                        action_vm.clone(),
                        action_requests.clone(),
                    )
                },
            ),
        )
        .layer(axum::middleware::from_fn_with_state(
            state.clone(),
            move |state: State<BmcState<LibvirtCallbacks>>, request: Request, next: Next| {
                report_identity(state, request, next, vm.clone())
            },
        ))
        .layer(axum::middleware::from_fn(
            move |request: Request, next: Next| {
                reset_layer(
                    request,
                    next,
                    legacy_graceful_restart.clone(),
                    board_attached,
                    board_state.clone(),
                    board_vm.clone(),
                    requests.clone(),
                )
            },
        ))
}

/// The `Vendor` the BMC's Redfish service root reports, if any.
pub(crate) async fn service_root_vendor(router: &axum::Router) -> Option<String> {
    use tower::ServiceExt;
    let request = Request::get("/redfish/v1").body(Body::empty()).ok()?;
    let response = router.clone().oneshot(request).await.ok()?;
    if response.status() != StatusCode::OK {
        return None;
    }
    let bytes = axum::body::to_bytes(response.into_body(), usize::MAX)
        .await
        .ok()?;
    let root: serde_json::Value = serde_json::from_slice(&bytes).ok()?;
    root.get("Vendor")?.as_str().map(str::to_owned)
}

/// Runs a `GracefulRestart` reset request as `ForceRestart` while `enabled`.
///
/// HPE iLO 5 firmware before 2.90 forced a restart for a Redfish
/// `GracefulRestart`; HPE documents that as a defect fixed in 2.90 (advisory
/// a00133982en_us), and current firmware restarts gracefully, which a host
/// without a running OS may never complete. Some controllers still send
/// `GracefulRestart` to HPE BMCs expecting the old behavior. Every other request
/// and reset type passes through unchanged.
async fn reset_layer(
    request: Request,
    next: Next,
    enabled: Arc<AtomicBool>,
    board_attached: bool,
    state: BmcState<LibvirtCallbacks>,
    vm: Arc<VmMedia>,
    requests: Arc<BoardRequests>,
) -> Response {
    if board_attached
        && request.method() == Method::PATCH
        && request
            .extensions()
            .get::<MatchedPath>()
            .is_some_and(|path| path.as_str() == "/redfish/v1/Systems/{system_id}")
    {
        let (parts, body) = request.into_parts();
        let bytes = match Bytes::from_request(Request::from_parts(parts.clone(), body), &()).await {
            Ok(bytes) => bytes,
            Err(error) => return error.into_response(),
        };
        let has_boot_settings = serde_json::from_slice::<serde_json::Value>(&bytes)
            .is_ok_and(|patch| patch.get("Boot").is_some());
        let request = Request::from_parts(parts, Body::from(bytes));
        if !has_boot_settings {
            return next.run(request).await;
        }
        let _policy = requests.boot_policy.lock().await;
        match async { vm.callbacks.session().await?.board_policy_ready().await }.await {
            Ok(true) => {}
            Ok(false) => {
                return redfish_error(StatusCode::CONFLICT, "board cycle awaits completion");
            }
            Err(error) => return backend_error(error, "checking board cycle completion"),
        }
        return next.run(request).await;
    }
    if board_attached
        && request.method() == Method::POST
        && request
            .extensions()
            .get::<MatchedPath>()
            .is_some_and(|path| path.as_str() == IPMI_PATH)
    {
        let (parts, body) = request.into_parts();
        let Ok(bytes) = axum::body::to_bytes(body, RESET_BODY_LIMIT).await else {
            return redfish_error(StatusCode::BAD_REQUEST, "could not read the IPMI request");
        };
        let restarts = serde_json::from_slice::<serde_json::Value>(&bytes).is_ok_and(|ipmi| {
            matches!(
                ipmi.get("action").and_then(serde_json::Value::as_str),
                Some("chassis_power_reset" | "dpu_legacy_boot")
            )
        });
        let request = Request::from_parts(parts, Body::from(bytes));
        if !restarts {
            return next.run(request).await;
        }
        let note = match requests.note_host_power() {
            Ok(note) => note,
            Err(error) => return redfish_error(StatusCode::INTERNAL_SERVER_ERROR, &error),
        };
        let (parts, body) = next.run(request).await.into_parts();
        // bmc-mock replies 200 with `"success": false` when the backend does
        // not take the restart, and with a client error status when the
        // request itself is unusable. Neither reached the host. Any other
        // reply, a server error or one that cannot be read, may follow a
        // restart that did, and counts as accepted like `"success": true`.
        let Ok(bytes) = axum::body::to_bytes(body, RESET_BODY_LIMIT).await else {
            return redfish_error(
                StatusCode::INTERNAL_SERVER_ERROR,
                "could not read the IPMI reply",
            );
        };
        let refused = parts.status.is_client_error()
            || (parts.status.is_success()
                && !serde_json::from_slice::<serde_json::Value>(&bytes)
                    .is_ok_and(|reply| reply.get("success") == Some(&json!(true))));
        if refused {
            note.refused();
        } else {
            drop(note);
        }
        return Response::from_parts(parts, Body::from(bytes));
    }
    let is_reset = request.method() == Method::POST
        && request
            .extensions()
            .get::<MatchedPath>()
            .is_some_and(|path| matches!(path.as_str(), RESET_PATH | HPE_RESET_PATH));
    if !is_reset || (!board_attached && !enabled.load(Ordering::Relaxed)) {
        return next.run(request).await;
    }
    let (mut parts, body) = request.into_parts();
    let Ok(mut bytes) = axum::body::to_bytes(body, RESET_BODY_LIMIT).await else {
        return redfish_error(StatusCode::BAD_REQUEST, "could not read the reset request");
    };
    let payload = serde_json::from_slice::<serde_json::Value>(&bytes);
    let kind = payload
        .as_ref()
        .ok()
        .and_then(|r| r.get("ResetType"))
        .and_then(|v| v.as_str());
    let hpe_aux = parts
        .extensions
        .get::<MatchedPath>()
        .is_some_and(|p| p.as_str() == HPE_RESET_PATH);
    let cycle = if hpe_aux {
        kind == Some("AuxCycle")
    } else {
        kind == Some("FullPowerCycle")
    };
    let restart = !hpe_aux
        && (matches!(kind, Some("ForceRestart" | "On" | "ForceOn"))
            || (enabled.load(Ordering::Relaxed) && kind == Some("GracefulRestart")));
    if board_attached && (cycle || restart) {
        let system = parts
            .uri
            .path()
            .strip_prefix("/redfish/v1/Systems/")
            .and_then(|s| s.split_once("/Actions/"))
            .map(|(id, _)| id);
        if system
            .and_then(|id| state.virtual_media_drive(id, "Cd"))
            .is_none()
        {
            return redfish_error(StatusCode::NOT_FOUND, "unknown host system");
        }
        if cycle {
            let policy = requests.clone();
            let reader = vm.clone();
            let result = requests
                .cycle(
                    || async move { reader.power_generation().await },
                    async move {
                        let _policy = policy.boot_policy.lock().await;
                        let completion = async {
                            let mut session = vm.callbacks.session().await?;
                            // Only a shim that reads the generation takes the
                            // cycle's reporting form; an older one would refuse
                            // the command. Without it the cycle runs as before.
                            let reports =
                                power_generation(&mut session, &vm.domain).await.is_some();
                            let wait = std::time::Duration::from_secs(180);
                            let outcome = session.board_cycle(wait, reports).await?;
                            // The result of an earlier request's cycle, which
                            // ended some time ago. It answers this request
                            // under the rule for any remembered cycle: only
                            // while the daemon still reports the generation
                            // it ended at. The read comes after the result,
                            // since the backend may have seen that cycle end
                            // only now. A generation that differs or cannot
                            // be read drops the result, which the backend has
                            // handed out for good, and runs a new cycle. A
                            // cycle this request ran is not compared: its
                            // generation is the newest there is.
                            if let BoardCycleOutcome::Completed(completion) = &outcome
                                && completion.late
                                && completion.host_not_on
                            {
                                // The host was already not on when that
                                // cycle's report was read.
                                return session.board_cycle(wait, reports).await;
                            }
                            if let BoardCycleOutcome::Completed(completion) = &outcome
                                && completion.late
                                && let Some(ended_at) = completion.power_generation
                            {
                                let current = power_generation(&mut session, &vm.domain).await;
                                if current != Some(ended_at) {
                                    tracing::info!(
                                        ended_at,
                                        ?current,
                                        "the host's power generation is not the one a late board cycle ended at; running a new cycle"
                                    );
                                    return session.board_cycle(wait, reports).await;
                                }
                            }
                            Ok(outcome)
                        }
                        .await;
                        let ended = |completed, generation, result| CycleEnd {
                            completed,
                            generation,
                            result,
                        };
                        match completion {
                            // The cycle completed, and the host's power has
                            // changed since: the request is answered, and
                            // the cycle is not remembered for a later one.
                            Ok(BoardCycleOutcome::Completed(completion))
                                if completion.status.success() && completion.host_not_on =>
                            {
                                ended(None, None, Ok(()))
                            }
                            Ok(BoardCycleOutcome::Completed(completion))
                                if completion.status.success() =>
                            {
                                ended(
                                    Some(completion.observed_at),
                                    completion.power_generation,
                                    Ok(()),
                                )
                            }
                            Ok(BoardCycleOutcome::Completed(completion)) => ended(
                                Some(completion.observed_at),
                                None,
                                Err(format!("board cycle failed ({})", completion.status)),
                            ),
                            Ok(BoardCycleOutcome::InProgress) => ended(
                                None,
                                None,
                                Err("previous board cycle awaits completion".to_owned()),
                            ),
                            Ok(BoardCycleOutcome::AcknowledgementTimedOut) => ended(
                                None,
                                None,
                                Err("board cycle acknowledgement timed out".to_owned()),
                            ),
                            Err(error) => ended(
                                Some(std::time::Instant::now()),
                                None,
                                Err(error.to_string()),
                            ),
                        }
                    },
                )
                .await;
            return match result {
                Ok(()) => StatusCode::NO_CONTENT.into_response(),
                Err(error) => redfish_error(StatusCode::INTERNAL_SERVER_ERROR, &error),
            };
        }
        // A kept cycle that cannot be made unusable refuses the request below.
        // Refuse it here, before the board is prepared for a reset that would
        // then not follow.
        if let Err(error) = requests.forget_record() {
            return redfish_error(StatusCode::INTERNAL_SERVER_ERROR, &error);
        }
        // The cycle uses the same libvirt actor. Wait for exclusive access
        // before touching the BAR so a reset cannot race a cycle in progress.
        let _session = match vm.callbacks.session().await {
            Ok(session) => session,
            Err(error) => return backend_error(error, "acquiring board for host power"),
        };
        if let Err(error) = vm.board_command("board-prepare-host-reset").await {
            return redfish_error(StatusCode::INTERNAL_SERVER_ERROR, &error);
        }
    }
    if let Ok(mut reset) = payload
        && enabled.load(Ordering::Relaxed)
        && reset.get("ResetType").and_then(serde_json::Value::as_str) == Some("GracefulRestart")
    {
        tracing::info!("running GracefulRestart as ForceRestart (HPE iLO 5 before 2.90)");
        reset["ResetType"] = json!("ForceRestart");
        bytes = reset.to_string().into();
        parts.headers.remove(axum::http::header::CONTENT_LENGTH);
    }
    // Any other host power request the BMC accepts ends the retries of a board
    // cycle: the host's power is no longer what that cycle left. A cycle that
    // still runs is not disturbed. Requests that arrive while it runs join it,
    // the backend runs the accepted request after it, and the cycle's result
    // then answers no later request. The backend forgets a late result the
    // same way when it runs the request. bmc-mock answers a reset it refuses
    // with a client error status, before it sends anything to the backend, and
    // that request leaves the retries alone. A server error is not a refusal:
    // the request may have reached the host, so it counts as accepted.
    let note = match (board_attached && !cycle)
        .then(|| requests.note_host_power())
        .transpose()
    {
        Ok(note) => note,
        Err(error) => return redfish_error(StatusCode::INTERNAL_SERVER_ERROR, &error),
    };
    let response = next
        .run(Request::from_parts(parts, Body::from(bytes)))
        .await;
    match note {
        Some(note) if response.status().is_client_error() => note.refused(),
        accepted => drop(accepted),
    }
    response
}

fn redfish_error(status: StatusCode, message: &str) -> Response {
    (
        status,
        Json(json!({"error": {"code": "Base.1.0.GeneralError", "message": message}})),
    )
        .into_response()
}

fn backend_error(error: ActionError, summary: &str) -> Response {
    match error {
        ActionError::BadRequest(error) => {
            redfish_error(StatusCode::BAD_REQUEST, &error.to_string())
        }
        ActionError::Internal(error) => {
            tracing::warn!(error = ?error, "{summary}");
            redfish_error(StatusCode::INTERNAL_SERVER_ERROR, summary)
        }
    }
}

fn boot_once_target(drive: &str) -> String {
    format!("{drive}/{BOOT_ONCE_ACTION}")
}

/// Adds the medium's identity to a VirtualMedia GET.
///
/// The drive's lock is held from before bmc-mock reads the contents until the
/// identity lookup ends, so no insert or eject can change the medium in
/// between. A drive with an operation in progress reports no identity instead
/// of delaying the GET until that operation, which may be a long download, ends.
async fn report_identity(
    State(state): State<BmcState<LibvirtCallbacks>>,
    request: Request,
    next: Next,
    vm: Arc<VmMedia>,
) -> Response {
    let is_drive = request
        .extensions()
        .get::<MatchedPath>()
        .is_some_and(|path| path.as_str() == DEVICE_PATH);
    if !is_drive || request.method() != Method::GET {
        return next.run(request).await;
    }
    let drive_path = request.uri().path().trim_end_matches('/').to_owned();
    let mut ids = drive_path
        .strip_prefix("/redfish/v1/Systems/")
        .unwrap_or_default()
        .split('/');
    let (Some(system_id), Some("VirtualMedia"), Some(device_id)) =
        (ids.next(), ids.next(), ids.next())
    else {
        return next.run(request).await;
    };
    let guard = state
        .virtual_media_drive(system_id, device_id)
        .and_then(|drive| drive.try_lock());
    let device_id = device_id.to_owned();
    let response = next.run(request).await;
    let Some(guard) = guard else {
        return response;
    };
    if response.status() != StatusCode::OK
        || !matches!(
            guard.contents(),
            VirtualMediaContents::Inserted {
                write_protected: true,
                ..
            }
        )
    {
        return response;
    }
    let media_id = match vm.identity(&device_id).await {
        Ok(Some(media_id)) => media_id,
        Ok(None) => return response,
        Err(error) => return backend_error(error, "virtual media identity failed"),
    };
    drop(guard);
    let (parts, body) = response.into_parts();
    let Ok(bytes) = axum::body::to_bytes(body, usize::MAX).await else {
        return redfish_error(
            StatusCode::INTERNAL_SERVER_ERROR,
            "could not read the drive",
        );
    };
    let Ok(mut body) = serde_json::from_slice::<serde_json::Value>(&bytes) else {
        return redfish_error(
            StatusCode::INTERNAL_SERVER_ERROR,
            "could not read the drive",
        );
    };
    body["Oem"]["VM"]["MediaId"] = json!(media_id);
    body["Actions"]["Oem"]["#VM.BootOnce"] = json!({"target": boot_once_target(&drive_path)});
    let mut response = (parts.status, Json(body)).into_response();
    for (name, value) in parts.headers.iter() {
        if name != axum::http::header::CONTENT_LENGTH {
            response.headers_mut().insert(name, value.clone());
        }
    }
    response
}

/// Boots the controlled system once from this drive's exact read-only medium.
///
/// The request names the image and the `MediaId` the drive reported. The drive's
/// lock is held until the backend replies, so an insert or eject cannot change
/// the medium between this check and the backend's own identity check.
async fn boot_once(
    State(state): State<BmcState<LibvirtCallbacks>>,
    Path((system_id, device_id)): Path<(String, String)>,
    Json(request): Json<serde_json::Value>,
    vm: Arc<VmMedia>,
    requests: Arc<BoardRequests>,
) -> Response {
    let Some(drive) = state.virtual_media_drive(&system_id, &device_id) else {
        return redfish_error(StatusCode::NOT_FOUND, "no such virtual media device");
    };
    let (Some(image), Some(media_id)) = (
        request.get("Image").and_then(serde_json::Value::as_str),
        request.get("MediaId").and_then(serde_json::Value::as_str),
    ) else {
        return redfish_error(StatusCode::BAD_REQUEST, "Image and MediaId must be strings");
    };
    if media_id.is_empty() {
        return redfish_error(StatusCode::BAD_REQUEST, "MediaId must not be empty");
    }
    let guard = drive.lock().await;
    let inserted = matches!(
        guard.contents(),
        VirtualMediaContents::Inserted { image: current, write_protected: true } if current == image
    );
    if !inserted {
        return redfish_error(
            StatusCode::BAD_REQUEST,
            "boot requires the exact inserted read-only image",
        );
    }
    let result = vm.boot_once(&device_id, media_id, &requests).await;
    drop(guard);
    match result {
        Ok(()) => Json(json!({"Image": image, "MediaId": media_id})).into_response(),
        Err(error) => backend_error(error, "virtual media boot failed"),
    }
}
