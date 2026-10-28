// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! `nmxc`: an operator client for the tray's NMX controller.
//!
//! NVOS exposes partitions only through NMX-C; fabric managers such as NICo
//! are its clients. This command speaks the same gRPC API to the local
//! controller, so partitions can be inspected and changed on the switch
//! without a fabric manager:
//!
//! ```text
//! nmxc list
//! nmxc create <name> <gpu-uid>...
//! nmxc delete <partition-id>
//! ```
//!
//! It connects to the controller's operator socket, which stays plaintext
//! when a fabric manager secures NMX-C's network port, or to `NMXC_ENDPOINT`:
//! `unix:<path>` or an `http://` URL.

use libnmxc::nmxc_model as nmx;
use libnmxc::nmxc_model::nmx_controller_client::NmxControllerClient;
use tonic::transport::{Channel, Endpoint};

/// Where the switch's NMX controller serves operators.
pub const DEFAULT_SOCKET: &str = "/run/nvos-sim/nmxc.sock";

/// What `nmxc` printed and how it exited.
pub struct Outcome {
    pub exit_code: u8,
    pub stdout: String,
    pub stderr: String,
}

/// Runs `nmxc <arguments>` against the controller at `endpoint`.
pub async fn run(endpoint: &str, arguments: &[String]) -> Outcome {
    match execute(endpoint, arguments).await {
        Ok(stdout) => Outcome {
            exit_code: 0,
            stdout,
            stderr: String::new(),
        },
        Err(message) => Outcome {
            exit_code: 1,
            stdout: String::new(),
            stderr: format!("Error: {message}\n"),
        },
    }
}

async fn execute(endpoint: &str, arguments: &[String]) -> Result<String, String> {
    let words: Vec<&str> = arguments.iter().map(String::as_str).collect();
    let request = match words.as_slice() {
        ["list"] => Request::List,
        ["create", name, uids @ ..] if !uids.is_empty() => Request::Create {
            name: name.to_string(),
            uids: uids
                .iter()
                .map(|uid| parse_uid(uid))
                .collect::<Result<_, _>>()?,
        },
        ["delete", id] => Request::Delete(
            id.parse()
                .map_err(|_| format!("partition id {id} is not a number"))?,
        ),
        _ => {
            return Err(
                "usage: nmxc list | nmxc create <name> <gpu-uid>... | nmxc delete <partition-id>"
                    .into(),
            );
        }
    };
    let mut client = NmxControllerClient::new(
        connect(endpoint)
            .await
            .map_err(|error| format!("cannot reach NMX-C at {endpoint}: {error}"))?,
    );
    match request {
        Request::List => {
            let response = client
                .get_partition_info_list(nmx::GetPartitionInfoListRequest::default())
                .await
                .map_err(|status| status.message().to_string())?
                .into_inner();
            check(response.server_header.as_ref())?;
            let mut lines = String::new();
            for partition in response.partition_info_list {
                let id = partition.partition_id.map_or(0, |id| id.partition_id);
                let uids: Vec<String> = partition
                    .gpu_uid_list
                    .iter()
                    .map(|uid| format!("{uid:#018x}"))
                    .collect();
                lines.push_str(&format!("{id}\t{}\t{}\n", partition.name, uids.join(",")));
            }
            Ok(lines)
        }
        Request::Create { name, uids } => {
            let response = client
                .create_partition(nmx::CreatePartitionRequest {
                    name,
                    gpu_resource_id: uids
                        .into_iter()
                        .map(|uid| nmx::GpuResourceId {
                            resource_id: Some(nmx::gpu_resource_id::ResourceId::GpuUid(uid)),
                        })
                        .collect(),
                    ..Default::default()
                })
                .await
                .map_err(|status| status.message().to_string())?
                .into_inner();
            check(response.server_header.as_ref())?;
            let id = response.partition_id.map_or(0, |id| id.partition_id);
            Ok(format!("{id}\n"))
        }
        Request::Delete(id) => {
            let response = client
                .delete_partition(nmx::DeletePartitionRequest {
                    partition_id: Some(nmx::PartitionId { partition_id: id }),
                    ..Default::default()
                })
                .await
                .map_err(|status| status.message().to_string())?
                .into_inner();
            check(response.server_header.as_ref())?;
            Ok(String::new())
        }
    }
}

enum Request {
    List,
    Create { name: String, uids: Vec<u64> },
    Delete(u32),
}

fn parse_uid(text: &str) -> Result<u64, String> {
    let parsed = match text.strip_prefix("0x") {
        Some(hex) => u64::from_str_radix(hex, 16),
        None => text.parse(),
    };
    parsed.map_err(|_| format!("GPU uid {text} is neither 0x-prefixed hexadecimal nor decimal"))
}

fn check(header: Option<&nmx::ServerHeader>) -> Result<(), String> {
    let code = header
        .and_then(|header| nmx::StReturnCode::try_from(header.return_code).ok())
        .unwrap_or(nmx::StReturnCode::NmxStUndefined);
    if code == nmx::StReturnCode::NmxStSuccess {
        Ok(())
    } else {
        Err(format!("NMX-C returned {}", code.as_str_name()))
    }
}

/// Connects to `unix:<path>` or an `http://` URL.
async fn connect(endpoint: &str) -> Result<Channel, tonic::transport::Error> {
    let Some(path) = endpoint.strip_prefix("unix:") else {
        return Endpoint::from_shared(endpoint.to_string())?.connect().await;
    };
    let path = path.to_string();
    // The URI only satisfies the endpoint; the connector picks the socket.
    Endpoint::from_static("http://nmxc.local")
        .connect_with_connector(tower::service_fn(move |_| {
            let path = path.clone();
            async move {
                tokio::net::UnixStream::connect(path)
                    .await
                    .map(hyper_util::rt::TokioIo::new)
            }
        }))
        .await
}
