// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! The `nv` command, as an SSH session on the switch runs it.
//!
//! `nv set` and `nv unset` stage changes in the command's pending revision,
//! `nv config apply` applies it and `nv config save` saves the applied
//! configuration. The subset served is what fabric automation runs.

use serde::{Deserialize, Serialize};

use crate::nvos::record::Encryption;
use crate::nvos::{Nvos, View};

/// What an `nv` invocation printed and how it exited.
#[derive(Clone, Debug, Default, Deserialize, Serialize, PartialEq, Eq)]
pub struct Outcome {
    pub exit_code: i32,
    pub stdout: String,
    pub stderr: String,
}

impl Outcome {
    fn ok(stdout: impl Into<String>) -> Self {
        Self {
            exit_code: 0,
            stdout: stdout.into(),
            stderr: String::new(),
        }
    }

    fn error(message: impl std::fmt::Display) -> Self {
        Self {
            exit_code: 1,
            stdout: String::new(),
            stderr: format!("Error: {message}\n"),
        }
    }
}

/// Runs `nv <arguments>` against `nvos`.
pub fn run(nvos: &Nvos, arguments: &[String]) -> Outcome {
    let words: Vec<&str> = arguments.iter().map(String::as_str).collect();
    let path =
        |words: &[&str]| -> Vec<String> { words.iter().map(|word| word.to_string()).collect() };
    match words.as_slice() {
        ["show", rest @ ..] => {
            let rest: Vec<&str> = rest
                .iter()
                .copied()
                .take_while(|word| !word.starts_with('-'))
                .collect();
            match nvos.show(&path(&rest), View::Operational) {
                Ok(value) => Outcome::ok(format!(
                    "{}\n",
                    serde_json::to_string_pretty(&value).unwrap_or_else(|_| value.to_string())
                )),
                Err(error) => Outcome::error(error),
            }
        }
        ["unset", rest @ ..] if !rest.is_empty() => match nvos.cli_unset(&path(rest)) {
            Ok(()) => Outcome::ok(""),
            Err(error) => Outcome::error(error),
        },
        ["set", rest @ .., value] if !rest.is_empty() => {
            let value = serde_json::from_str(value)
                .unwrap_or_else(|_| serde_json::Value::String(value.to_string()));
            match nvos.cli_set(&path(rest), value) {
                Ok(()) => Outcome::ok(""),
                Err(error) => Outcome::error(error),
            }
        }
        ["config", "apply", options @ ..] if options.iter().all(|option| is_yes(option)) => {
            match nvos.cli_apply() {
                Ok(message) => Outcome::ok(format!("{message}\n")),
                Err(error) => Outcome::error(error),
            }
        }
        ["config", "save"] => match nvos.save() {
            Ok(()) => Outcome::ok("saved\n"),
            Err(error) => Outcome::error(error),
        },
        [
            "action",
            "restore",
            "cluster",
            "apps",
            app,
            "manager",
            "encryption",
        ] => encryption(nvos, app, Encryption::Disabled),
        [
            "action",
            "update",
            "cluster",
            "apps",
            app,
            "manager",
            "encryption",
            mode,
        ] => match Encryption::parse(mode) {
            Some(mode) => encryption(nvos, app, mode),
            None => Outcome::error(format!(
                "'{mode}' is not one of ['disabled', 'tls', 'mtls']"
            )),
        },
        _ => Outcome::error(format!("Invalid Command: nv {}", arguments.join(" "))),
    }
}

fn is_yes(option: &str) -> bool {
    matches!(option, "-y" | "--assume-yes")
}

fn encryption(nvos: &Nvos, app: &str, mode: Encryption) -> Outcome {
    match nvos.cli_set_encryption(app, mode) {
        Ok(status) => Outcome::ok(format!("{status}\n")),
        Err(error) => Outcome::error(error),
    }
}
