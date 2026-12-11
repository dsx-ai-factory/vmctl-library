// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

const BOARD_CYCLE_WATCH_LIMIT: std::time::Duration = std::time::Duration::from_secs(300);
pub const BOARD_CYCLE_RETRY_WINDOW: std::time::Duration = std::time::Duration::from_secs(65);

struct BoardCycleChild {
    process: tokio::process::Child,
    deadline: tokio::time::Instant,
    /// `LibvirtBackend::power_commands` when the cycle started.
    power_commands: u64,
}

/// A board cycle that has ended.
///
/// The backend remembers the last one, successful or failed, and answers a
/// repeated cycle request with it instead of cycling again, for
/// `BOARD_CYCLE_RETRY_WINDOW` and only while it has run no other host power
/// command since that cycle started. A request that failed before the board
/// device was asked to cycle is not a cycle and is not remembered. The
/// backend runs its operations one at a time, so the order in which it ran them
/// decides this, not the order in which the requests arrived.
#[derive(Clone, Copy, Debug)]
pub struct BoardCycleCompletion {
    pub status: std::process::ExitStatus,
    pub observed_at: std::time::Instant,
    /// How many other host power commands the backend had run when the cycle
    /// started.
    pub power_commands: u64,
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

    /// Cycles the board, or answers with the remembered cycle while a cycle
    /// request is still that cycle's retry; see [`BoardCycleCompletion`].
    pub async fn board_cycle(
        &mut self,
        wait: std::time::Duration,
    ) -> Result<BoardCycleOutcome, ActionError> {
        self.request(|reply| SessionRequest::BoardCycle { wait, reply })
            .await?
    }

    /// Whether a cycle request would now be answered with the remembered
    /// cycle, whether that cycle succeeded or failed.
    pub async fn board_cycle_remembered(&mut self) -> Result<bool, ActionError> {
        self.request(|reply| SessionRequest::BoardCycleRemembered { reply })
            .await
    }

    /// Tells the backend that the power command this session last sent, which
    /// failed, is known not to have run. A failed power command counts as run
    /// otherwise, because it may have changed the host's power.
    pub async fn power_command_did_not_run(&mut self) -> Result<(), ActionError> {
        self.request(|reply| SessionRequest::PowerCommandDidNotRun { reply })
            .await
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

    /// Counts a host power command, other than a board cycle, that the
    /// backend has just run. A failed one counts too: it may have changed the
    /// host's power.
    fn record_power_command(&mut self, failed: bool) {
        self.power_commands += 1;
        self.last_power_command_failed = failed;
    }

    /// Takes back the count of the last power command, which failed, on the
    /// word of the session that sent it. Nothing else has run since: the
    /// session holds the backend.
    fn power_command_did_not_run(&mut self) {
        if std::mem::take(&mut self.last_power_command_failed) {
            self.power_commands -= 1;
        }
    }

    /// The remembered cycle, while a cycle request is still its retry.
    fn remembered_board_cycle(&self) -> Option<BoardCycleCompletion> {
        self.board_completion.filter(|cycle| {
            cycle.observed_at.elapsed() < BOARD_CYCLE_RETRY_WINDOW
                && cycle.power_commands == self.power_commands
        })
    }

    async fn poll_board_completion(&mut self) {
        let Some(child) = self.board_child.as_mut() else {
            return;
        };
        match child.process.try_wait() {
            Ok(Some(status)) => {
                self.board_completion = Some(BoardCycleCompletion {
                    status,
                    observed_at: std::time::Instant::now(),
                    power_commands: child.power_commands,
                });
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
    ) -> Result<BoardCycleOutcome, ActionError> {
        if !self.board_policy_ready().await {
            return Ok(BoardCycleOutcome::InProgress);
        }
        if let Some(completion) = self.remembered_board_cycle() {
            return Ok(BoardCycleOutcome::Completed(completion));
        }
        self.reapply_effective_boot_order().await?;
        let process = tokio::process::Command::new(&self.config.virsh_path)
            .args([
                "--connect",
                &self.config.uri,
                "board-full-power-cycle",
                &self.config.domain,
            ])
            .env("VM_BMC_TRACK_BOARD_CYCLE", "1")
            .kill_on_drop(true)
            .spawn()
            .map_err(|error| ActionError::Internal(error.into()))?;
        let deadline = tokio::time::Instant::now() + BOARD_CYCLE_WATCH_LIMIT;
        let child = self.board_child.insert(BoardCycleChild {
            process,
            deadline,
            power_commands: self.power_commands,
        });
        let Ok(result) =
            tokio::time::timeout(wait.min(BOARD_CYCLE_WATCH_LIMIT), child.process.wait()).await
        else {
            return Ok(BoardCycleOutcome::AcknowledgementTimedOut);
        };
        self.board_child = None;
        let status = result.map_err(|error| ActionError::Internal(error.into()))?;
        let completion = BoardCycleCompletion {
            status,
            observed_at: std::time::Instant::now(),
            power_commands: self.power_commands,
        };
        self.board_completion = Some(completion);
        self.record_board_completion(status).await;
        self.refresh_power_state().await;
        Ok(BoardCycleOutcome::Completed(completion))
    }
}
