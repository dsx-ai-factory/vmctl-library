// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! The SSH login of NVOS users.
//!
//! sshd runs this as the forced command of every NVOS user. A user whose
//! password has expired must change it before doing anything else: an
//! interactive session gets NVOS's change dialogue, which asks only for the
//! new password, and a command is refused. Otherwise the command, the SFTP
//! subsystem or a login shell runs as requested.

use std::io::{BufRead, Write};
use std::os::unix::process::CommandExt;
use std::path::Path;
use std::process::{Command, ExitCode};

use crate::control::{self, Request, Response};

const SFTP_SERVER: &str = "/usr/lib/openssh/sftp-server";

/// Runs the login of `user`. `command` is the client's requested command
/// (`SSH_ORIGINAL_COMMAND`), if any.
pub fn run(socket: &Path, user: &str, command: Option<&str>) -> ExitCode {
    let expired = match control::call(
        socket,
        &Request::LoginState {
            user: user.to_string(),
        },
    ) {
        Ok(Response::LoginState { expired }) => expired,
        Ok(other) => {
            eprintln!("nvos-login: unexpected NVOS response: {other:?}");
            return ExitCode::FAILURE;
        }
        Err(error) => {
            eprintln!("nvos-login: {error}");
            return ExitCode::FAILURE;
        }
    };
    match (expired, command) {
        (true, Some(_)) => {
            eprintln!(
                "You are required to change your password immediately (administrator enforced)"
            );
            ExitCode::FAILURE
        }
        (true, None) => change_expired_password(socket, user),
        (false, Some(command)) if is_sftp(command) => exec(Command::new(SFTP_SERVER)),
        (false, Some(command)) => {
            let mut shell = Command::new("/bin/bash");
            shell.arg("-c").arg(command);
            exec(shell)
        }
        (false, None) => {
            let mut shell = Command::new("/bin/bash");
            shell.arg("-l");
            exec(shell)
        }
    }
}

fn is_sftp(command: &str) -> bool {
    command == "internal-sftp" || command.ends_with("/sftp-server")
}

fn exec(mut command: Command) -> ExitCode {
    let error = command.exec();
    eprintln!(
        "nvos-login: cannot start {:?}: {error}",
        command.get_program()
    );
    ExitCode::FAILURE
}

/// NVOS's forced change on the session's terminal.
fn change_expired_password(socket: &Path, user: &str) -> ExitCode {
    let stdin = std::io::stdin();
    match change_password_dialogue(socket, user, stdin.lock(), std::io::stdout()) {
        Ok(()) => ExitCode::SUCCESS,
        Err(DialogueEnd::Refused) => ExitCode::FAILURE,
        Err(DialogueEnd::Failed(message)) => {
            eprintln!("nvos-login: {message}");
            ExitCode::FAILURE
        }
    }
}

/// How a password change dialogue ended without a change.
#[derive(Debug, PartialEq, Eq)]
pub enum DialogueEnd {
    /// The user gave mismatched or rejected passwords, or left.
    Refused,
    /// The change could not be made.
    Failed(String),
}

/// NVOS's forced change: warn, ask for the new password twice, apply it.
/// Unlike `passwd`, it never asks for the current password.
pub fn change_password_dialogue(
    socket: &Path,
    user: &str,
    mut input: impl BufRead,
    mut output: impl Write,
) -> Result<(), DialogueEnd> {
    let mut say = |text: &str| -> Result<(), DialogueEnd> {
        output
            .write_all(text.as_bytes())
            .and_then(|()| output.flush())
            .map_err(|_| DialogueEnd::Refused)
    };
    let mut read = || -> Result<String, DialogueEnd> {
        let mut line = String::new();
        match input.read_line(&mut line) {
            Ok(0) | Err(_) => Err(DialogueEnd::Refused),
            Ok(_) => Ok(line.trim_end_matches(['\r', '\n']).to_string()),
        }
    };
    say(
        "WARNING: Your password has expired.\r\nYou must change your password now and login again!\r\nNew password: ",
    )?;
    let first = read()?;
    say("\r\nRetype new password: ")?;
    let second = read()?;
    if first != second {
        say(
            "\r\nSorry, passwords do not match.\r\npasswd: Authentication token manipulation error\r\npasswd: password unchanged\r\n",
        )?;
        return Err(DialogueEnd::Refused);
    }
    let request = Request::ChangePassword {
        user: user.to_string(),
        password: first,
    };
    match control::call(socket, &request) {
        Ok(Response::PasswordChanged) => say("\r\npasswd: password updated successfully\r\n"),
        Ok(Response::Refused { message }) => {
            say(&format!(
                "\r\nBAD PASSWORD: {message}\r\npasswd: password unchanged\r\n"
            ))?;
            Err(DialogueEnd::Refused)
        }
        Ok(other) => Err(DialogueEnd::Failed(format!(
            "unexpected NVOS response: {other:?}"
        ))),
        Err(error) => Err(DialogueEnd::Failed(error.to_string())),
    }
}
