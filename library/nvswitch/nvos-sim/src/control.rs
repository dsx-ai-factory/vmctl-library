// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! The local control socket.
//!
//! Commands run in an SSH session on the switch, `nv` and the login wrapper,
//! reach the NVOS daemon through a Unix socket: one JSON request line, one
//! JSON response line per connection.

use std::io::{BufRead, BufReader, Write};
use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};
use std::sync::Arc;

use serde::{Deserialize, Serialize};
use tokio::io::{AsyncBufReadExt, AsyncReadExt, AsyncWriteExt};
use tokio::net::UnixListener;

use crate::cli::{self, Outcome};
use crate::nvos::Nvos;

/// Where the daemon listens.
pub const DEFAULT_SOCKET: &str = "/run/nvos-sim/control.sock";
const MAX_REQUEST_BYTES: u64 = 1 << 20;

#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(tag = "request", rename_all = "snake_case")]
pub enum Request {
    /// Run `nv` with these arguments.
    Nv { arguments: Vec<String> },
    /// Whether `user` must change its password at login.
    LoginState { user: String },
    /// The forced password change of an expired login.
    ChangePassword { user: String, password: String },
}

#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(tag = "response", rename_all = "snake_case")]
pub enum Response {
    Nv { outcome: Outcome },
    LoginState { expired: bool },
    PasswordChanged,
    Refused { message: String },
}

/// A failure to reach the daemon.
#[derive(Debug, thiserror::Error)]
pub enum ControlError {
    #[error("cannot reach the NVOS daemon\n  control socket: {path}\n  system error: {source}")]
    Connect {
        path: PathBuf,
        #[source]
        source: std::io::Error,
    },
    #[error("NVOS daemon connection failed\n  control socket: {path}\n  system error: {source}")]
    Exchange {
        path: PathBuf,
        #[source]
        source: std::io::Error,
    },
    #[error(
        "NVOS daemon sent an invalid response\n  control socket: {path}\n  system error: {source}"
    )]
    Protocol {
        path: PathBuf,
        #[source]
        source: serde_json::Error,
    },
    #[error(
        "cannot listen on the control socket\n  control socket: {path}\n  system error: {source}"
    )]
    Listen {
        path: PathBuf,
        #[source]
        source: std::io::Error,
    },
}

/// Sends one request to the daemon at `socket`.
pub fn call(socket: &Path, request: &Request) -> Result<Response, ControlError> {
    let exchange = |source| ControlError::Exchange {
        path: socket.to_path_buf(),
        source,
    };
    let mut stream = std::os::unix::net::UnixStream::connect(socket).map_err(|source| {
        ControlError::Connect {
            path: socket.to_path_buf(),
            source,
        }
    })?;
    let mut line = serde_json::to_vec(request).map_err(|source| ControlError::Protocol {
        path: socket.to_path_buf(),
        source,
    })?;
    line.push(b'\n');
    stream.write_all(&line).map_err(exchange)?;
    stream
        .shutdown(std::net::Shutdown::Write)
        .map_err(exchange)?;
    let mut response = String::new();
    BufReader::new(stream)
        .read_line(&mut response)
        .map_err(exchange)?;
    serde_json::from_str(&response).map_err(|source| ControlError::Protocol {
        path: socket.to_path_buf(),
        source,
    })
}

/// Binds the control socket at `path`, replacing a stale one. Sessions of
/// any local user may connect: on the switch those are its operators.
pub fn bind(path: &Path) -> Result<UnixListener, ControlError> {
    let listen = |source| ControlError::Listen {
        path: path.to_path_buf(),
        source,
    };
    match std::fs::remove_file(path) {
        Ok(()) => {}
        Err(error) if error.kind() == std::io::ErrorKind::NotFound => {}
        Err(source) => return Err(listen(source)),
    }
    let listener = UnixListener::bind(path).map_err(listen)?;
    std::fs::set_permissions(path, std::fs::Permissions::from_mode(0o666)).map_err(listen)?;
    Ok(listener)
}

/// Serves requests on `listener` for as long as the daemon runs.
pub async fn serve(listener: UnixListener, nvos: Arc<Nvos>) {
    loop {
        let stream = match listener.accept().await {
            Ok((stream, _)) => stream,
            Err(error) => {
                tracing::warn!(%error, "control socket accept failed");
                continue;
            }
        };
        let nvos = Arc::clone(&nvos);
        tokio::spawn(async move {
            if let Err(error) = handle(stream, &nvos).await {
                tracing::warn!(%error, "control socket request failed");
            }
        });
    }
}

async fn handle(stream: tokio::net::UnixStream, nvos: &Nvos) -> std::io::Result<()> {
    let (reader, mut writer) = stream.into_split();
    let mut line = String::new();
    tokio::io::BufReader::new(reader.take(MAX_REQUEST_BYTES))
        .read_line(&mut line)
        .await?;
    let response = match serde_json::from_str::<Request>(&line) {
        Ok(request) => respond(nvos, request),
        Err(error) => Response::Refused {
            message: format!("invalid request: {error}"),
        },
    };
    let mut bytes = serde_json::to_vec(&response).map_err(std::io::Error::other)?;
    bytes.push(b'\n');
    writer.write_all(&bytes).await?;
    writer.shutdown().await
}

fn respond(nvos: &Nvos, request: Request) -> Response {
    match request {
        Request::Nv { arguments } => Response::Nv {
            outcome: cli::run(nvos, &arguments),
        },
        Request::LoginState { user } => Response::LoginState {
            expired: nvos.password_expired(&user),
        },
        Request::ChangePassword { user, password } => {
            match nvos.change_password(&user, &password) {
                Ok(()) => Response::PasswordChanged,
                Err(error) => Response::Refused {
                    message: error.to_string(),
                },
            }
        }
    }
}
