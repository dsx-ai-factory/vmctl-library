// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

const BOARD_CYCLE_WATCH_LIMIT: std::time::Duration = std::time::Duration::from_secs(300);
pub const BOARD_CYCLE_RETRY_WINDOW: std::time::Duration = std::time::Duration::from_secs(65);

struct BoardCycleChild {
    process: tokio::process::Child,
    deadline: tokio::time::Instant,
    /// Another host power command ran while this cycle was watched.
    followed_by_power_command: bool,
}

#[derive(Clone, Copy, Debug)]
pub struct BoardCycleCompletion {
    pub status: std::process::ExitStatus,
    pub observed_at: std::time::Instant,
    /// The target's power generation when the cycle ended: the vm daemon's
    /// count of the target's power transitions, which the shim reads once the
    /// board is on again and before it exits. `None` when the cycle failed,
    /// was not asked to report it, or the shim or the daemon cannot.
    pub power_generation: Option<i64>,
    /// The shim's report found the host not on: its power changed between
    /// the board's acknowledgement of the cycle and the shim's read, or is
    /// changing. The generation the shim read then includes that change and
    /// is not the cycle's, so `power_generation` is `None`, and the cycle
    /// must answer no later request: the host is not as the cycle left it.
    pub host_not_on: bool,
    /// The cycle was started by an earlier request that timed out, and this
    /// is its result handed to a later one. The host's power may have changed
    /// since the cycle ended; the caller checks before it answers with it.
    pub late: bool,
}

/// How long the backend reads a finished shim's report. The shim has exited,
/// so its one line is already in the pipe.
const BOARD_CYCLE_REPORT_WAIT: std::time::Duration = std::time::Duration::from_secs(2);

/// What a finished board cycle shim reported about the host's power.
#[derive(Clone, Copy, Default)]
struct BoardCycleReport {
    power_generation: Option<i64>,
    host_not_on: bool,
}

/// The report a finished board cycle shim printed, if it printed one. A cycle
/// that failed has no generation to compare later reads with.
///
/// The shim reads the daemon after the board acknowledged the cycle, so a
/// change to the host's power in between is in what it reads. The read is one
/// snapshot of power state and generation. A state other than `on` shows such
/// a change, and its generation is then not the cycle's. A change that leaves
/// the host on again is not visible here: its generation is taken as the
/// cycle's, and the host is on, as a cycle leaves it.
async fn board_cycle_report(
    process: &mut tokio::process::Child,
    status: std::process::ExitStatus,
) -> BoardCycleReport {
    let Some(report) = board_cycle_report_line(process, status).await else {
        return BoardCycleReport::default();
    };
    let Some(power_generation) = parse_power_generation(&report) else {
        return BoardCycleReport::default();
    };
    let on = serde_json::from_slice::<serde_json::Value>(&report)
        .ok()
        .is_some_and(|report| report.get("power_state") == Some(&serde_json::json!("on")));
    if on {
        BoardCycleReport {
            power_generation: Some(power_generation),
            host_not_on: false,
        }
    } else {
        tracing::warn!(
            power_generation,
            "the host was not on when the board cycle's power generation was read"
        );
        BoardCycleReport {
            power_generation: None,
            host_not_on: true,
        }
    }
}

async fn board_cycle_report_line(
    process: &mut tokio::process::Child,
    status: std::process::ExitStatus,
) -> Option<Vec<u8>> {
    use tokio::io::AsyncReadExt;
    let stdout = process.stdout.take()?;
    if !status.success() {
        return None;
    }
    // The report is one short line. Anything longer is not a report.
    let mut report = Vec::new();
    let mut line = stdout.take(4096);
    let read = line.read_to_end(&mut report);
    match tokio::time::timeout(BOARD_CYCLE_REPORT_WAIT, read).await {
        Ok(Ok(_)) => Some(report),
        Ok(Err(error)) => {
            tracing::warn!(%error, "could not read the board cycle's power generation");
            None
        }
        Err(_) => {
            tracing::warn!("the board cycle's power generation was not readable in time");
            None
        }
    }
}

/// The `power_generation` of the shim's `{"power_state":..,"power_generation":N}`
/// line. `None` for anything else, including a negative count.
pub fn parse_power_generation(report: &[u8]) -> Option<i64> {
    serde_json::from_slice::<serde_json::Value>(report)
        .ok()?
        .get("power_generation")?
        .as_i64()
        .filter(|generation| *generation >= 0)
}

#[derive(Debug)]
pub enum BoardCycleOutcome {
    Completed(BoardCycleCompletion),
    InProgress,
    AcknowledgementTimedOut,
}

impl LibvirtSession {
    pub async fn board_policy_ready(&mut self) -> Result<bool, ActionError> {
        self.request(|reply| SessionRequest::BoardPolicyReady { reply })
            .await
    }

    /// Runs a board cycle, or returns the result of one whose request timed
    /// out and that has since ended. With `report_power_generation` the shim
    /// is asked to print the target's power generation when the cycle ends;
    /// ask for it only from a shim that has the `power-generation` command.
    pub async fn board_cycle(
        &mut self,
        wait: std::time::Duration,
        report_power_generation: bool,
    ) -> Result<BoardCycleOutcome, ActionError> {
        self.request(|reply| SessionRequest::BoardCycle {
            wait,
            report_power_generation,
            reply,
        })
        .await?
    }
}

impl LibvirtBackend {
    async fn record_board_completion(&mut self, status: std::process::ExitStatus) {
        if !status.success() && status.code() != Some(7) {
            return;
        }
        // An acknowledgement proves the cold boot even if the host has
        // already been powered off again. Seed the next observation with On
        // so it can't count the same cold boot a second time.
        self.boot_pending = None;
        self.last_observed_power = Some(PowerState::On);
        if let Some(state) = self.bmc_state.upgrade() {
            state.record_power_command_completed(ResourceResetType::FullPowerCycle);
            state.on_event(&BmcEvent::PowerOn);
            state.on_boot_completed(true);
        }
        if let Err(error) = self.restore_boot_after_start().await {
            tracing::error!(domain = %self.config.domain, %error, "could not restore persistent boot order");
        }
    }

    /// Ends the retries of a board cycle whose request timed out. The backend
    /// calls it before it runs any other host power command, which makes the
    /// host's power differ from what that cycle left: a cycle that has ended
    /// is forgotten, and one still watched is not remembered when it ends. The
    /// next cycle request then runs a new cycle.
    async fn forget_board_completion(&mut self) {
        // A cycle that has already ended still counts its cold boot.
        self.poll_board_completion().await;
        self.late_board_completion = None;
        if let Some(child) = self.board_child.as_mut() {
            child.followed_by_power_command = true;
        }
    }

    async fn poll_board_completion(&mut self) {
        let Some(child) = self.board_child.as_mut() else {
            return;
        };
        match child.process.try_wait() {
            Ok(Some(status)) => {
                let report = board_cycle_report(&mut child.process, status).await;
                if !child.followed_by_power_command {
                    self.late_board_completion = Some(BoardCycleCompletion {
                        status,
                        observed_at: std::time::Instant::now(),
                        power_generation: report.power_generation,
                        host_not_on: report.host_not_on,
                        late: true,
                    });
                }
                self.board_child = None;
                self.record_board_completion(status).await;
                if !status.success() {
                    tracing::warn!(%status, "late board cycle reported failure");
                }
            }
            Ok(None) if tokio::time::Instant::now() >= child.deadline => {
                tracing::warn!("board cycle completion watch expired");
                self.board_child = None;
            }
            Ok(None) => {}
            Err(error) => {
                tracing::warn!(%error, "could not observe board cycle completion");
                self.board_child = None;
            }
        }
    }

    async fn board_policy_ready(&mut self) -> bool {
        self.poll_board_completion().await;
        self.board_child.is_none()
    }

    async fn board_cycle(
        &mut self,
        wait: std::time::Duration,
        report_power_generation: bool,
    ) -> Result<BoardCycleOutcome, ActionError> {
        if !self.board_policy_ready().await {
            return Ok(BoardCycleOutcome::InProgress);
        }
        // The late result answers one request. Its caller remembers it from
        // then on and decides about retries, also from the host's power
        // generation, which the backend does not follow.
        if let Some(completion) = self
            .late_board_completion
            .take()
            .filter(|result| result.observed_at.elapsed() < BOARD_CYCLE_RETRY_WINDOW)
        {
            return Ok(BoardCycleOutcome::Completed(completion));
        }
        self.reapply_effective_boot_order().await?;
        let mut command = tokio::process::Command::new(&self.config.virsh_path);
        command.args(["--connect", &self.config.uri, "board-full-power-cycle"]);
        if report_power_generation {
            // The shim prints the generation after the device reports the
            // board on and before it exits, so every later change to the
            // target's power is a change from the printed value.
            command
                .arg("--power-generation")
                .stdout(std::process::Stdio::piped());
        }
        let process = command
            .arg(&self.config.domain)
            .env("VM_BMC_TRACK_BOARD_CYCLE", "1")
            .kill_on_drop(true)
            .spawn()
            .map_err(|error| ActionError::Internal(error.into()))?;
        let deadline = tokio::time::Instant::now() + BOARD_CYCLE_WATCH_LIMIT;
        let child = self.board_child.insert(BoardCycleChild {
            process,
            deadline,
            followed_by_power_command: false,
        });
        let Ok(result) =
            tokio::time::timeout(wait.min(BOARD_CYCLE_WATCH_LIMIT), child.process.wait()).await
        else {
            return Ok(BoardCycleOutcome::AcknowledgementTimedOut);
        };
        let finished = self.board_child.take();
        let status = result.map_err(|error| ActionError::Internal(error.into()))?;
        let observed_at = std::time::Instant::now();
        let report = match finished {
            Some(mut child) => board_cycle_report(&mut child.process, status).await,
            None => BoardCycleReport::default(),
        };
        self.record_board_completion(status).await;
        self.refresh_power_state().await;
        Ok(BoardCycleOutcome::Completed(BoardCycleCompletion {
            status,
            observed_at,
            power_generation: report.power_generation,
            host_not_on: report.host_not_on,
            late: false,
        }))
    }
}
