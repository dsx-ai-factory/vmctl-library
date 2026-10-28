// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! Keeps the switch's Linux accounts in step with NVOS's.
//!
//! sshd authenticates against the system password database, so every NVOS
//! password change is written there too. A failed write is logged and
//! retried at the next change; NVUE keeps working either way.

use std::process::Stdio;

use tokio::io::AsyncWriteExt;
use tokio::process::Command;
use tokio::sync::watch;

use crate::nvos::accounts::Accounts;

/// Writes `accounts` now and after every change, until the sender is gone.
pub async fn sync(mut accounts: watch::Receiver<Accounts>) {
    loop {
        let current = accounts.borrow_and_update().clone();
        if let Err(error) = write(&current).await {
            tracing::warn!(%error, "cannot update system passwords for SSH logins");
        }
        if accounts.changed().await.is_err() {
            return;
        }
    }
}

async fn write(accounts: &Accounts) -> std::io::Result<()> {
    let mut lines = String::new();
    for (user, password) in accounts.credentials() {
        lines.push_str(&format!("{user}:{password}\n"));
    }
    let mut child = Command::new("chpasswd")
        .stdin(Stdio::piped())
        .stdout(Stdio::null())
        .stderr(Stdio::piped())
        .spawn()?;
    let mut stdin = child
        .stdin
        .take()
        .ok_or_else(|| std::io::Error::other("chpasswd has no stdin"))?;
    stdin.write_all(lines.as_bytes()).await?;
    drop(stdin);
    let output = child.wait_with_output().await?;
    if output.status.success() {
        Ok(())
    } else {
        Err(std::io::Error::other(format!(
            "chpasswd exited with {}: {}",
            output.status,
            String::from_utf8_lossy(&output.stderr).trim()
        )))
    }
}
