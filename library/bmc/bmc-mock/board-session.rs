// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

impl LibvirtSession {
    pub async fn board_policy_ready(&mut self) -> Result<bool, ActionError> {
        self.request(|reply| SessionRequest::BoardPolicyReady { reply })
            .await
    }

    pub async fn board_cycle(&mut self, wait: std::time::Duration) -> Result<(), ActionError> {
        self.request(|reply| SessionRequest::BoardCycle { wait, reply })
            .await?
    }
}

impl LibvirtBackend {
    fn record_board_completion(&mut self, status: std::process::ExitStatus) {
        if status.success() || status.code() == Some(7) {
            self.boot_pending = Some(BootKind::Cold);
            self.board_boot_pending = true;
            if let Some(state) = self.bmc_state.upgrade() {
                state.record_power_command_completed(ResourceResetType::FullPowerCycle);
            }
        }
    }

    fn poll_board_completion(&mut self) -> bool {
        let Some(child) = self.board_child.as_mut() else {
            return true;
        };
        match child.try_wait() {
            Ok(Some(status)) => {
                self.board_child = None;
                self.record_board_completion(status);
                if !status.success() {
                    tracing::warn!(%status, "late board cycle reported failure");
                }
                true
            }
            Ok(None) => false,
            Err(error) => {
                tracing::warn!(%error, "could not observe board cycle completion");
                false
            }
        }
    }

    async fn board_policy_ready(&mut self) -> bool {
        if self.board_child.is_some() || self.board_boot_pending {
            self.refresh_power_state().await;
        }
        self.board_child.is_none() && !self.board_boot_pending
    }

    async fn board_cycle(&mut self, wait: std::time::Duration) -> Result<(), ActionError> {
        if !self.board_policy_ready().await {
            return Err(ActionError::Internal(eyre::eyre!(
                "previous board cycle awaits completion"
            )));
        }
        self.reapply_effective_boot_order().await?;
        let child = tokio::process::Command::new(&self.config.virsh_path)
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
        let child = self.board_child.insert(child);
        let status = tokio::time::timeout(wait, child.wait())
            .await
            .map_err(|_| {
                ActionError::Internal(eyre::eyre!("board cycle acknowledgement timed out"))
            })?
            .map_err(|error| ActionError::Internal(error.into()))?;
        self.board_child = None;
        self.record_board_completion(status);
        self.refresh_power_state().await;
        if !status.success() {
            return Err(ActionError::Internal(eyre::eyre!(
                "board cycle failed ({status})"
            )));
        }
        Ok(())
    }
}
