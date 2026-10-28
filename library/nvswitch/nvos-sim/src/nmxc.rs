// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! The NMX controller (NMX-C) of the switch tray.
//!
//! Partition and inventory RPCs are NICo's own NMX-C mock, unchanged. This
//! layer adds what a controller on a real tray also does: it keeps its
//! partitions and static configuration across restarts, publishes partition
//! membership to the NVLink data path, and serves the static configuration
//! RMS writes when it configures the fabric manager.

use std::future::Future;
use std::sync::Arc;

use libnmxc::nmxc_model as nmx;
use libnmxc::nmxc_model::nmx_controller_server::NmxController;
use nmxc_mock::{NmxcMock, NmxcMockConfig, StaticInventory};
use tokio::sync::{Mutex, watch};
use tonic::{Request, Response, Status};
use uuid::Uuid;

use crate::site::Site;
use crate::static_config::{self, StaticConfigError};
use crate::store::{PartitionRecord, Store, StoreError};

type RpcResult<T> = std::result::Result<Response<T>, Status>;

/// A failure inside the controller, as opposed to a request it rejects.
#[derive(Debug, thiserror::Error)]
pub enum ControllerError {
    #[error("NMX-C failed an internal {operation} request\n  system error: {source}")]
    Internal {
        operation: &'static str,
        #[source]
        source: Status,
    },
    #[error(
        "NMX-C rejected a saved partition while restoring switch state\n  partition id: {id}\n  partition name: {name}\n  return code: {code:?}\n  hint: the domain inventory no longer contains the partition's GPUs; restore the inventory or remove the switch state"
    )]
    Restore {
        id: u32,
        name: String,
        code: nmx::StReturnCode,
    },
    #[error(transparent)]
    Store(#[from] StoreError),
}

/// NMX-C with durable state.
pub struct Controller {
    inner: NmxcMock,
    store: Arc<Store>,
    domain_uuid: Uuid,
    app_version: String,
    /// Serializes partition changes so each is recorded before the next.
    mutation: Mutex<()>,
    partitions: watch::Sender<Vec<PartitionRecord>>,
    static_config: watch::Sender<static_config::ConfigFiles>,
}

impl Controller {
    /// Starts the controller for `site`, restoring the partitions `store`
    /// holds.
    pub async fn start(site: &Site, store: Arc<Store>) -> Result<Self, ControllerError> {
        let config = NmxcMockConfig {
            version_string: format!("nvos-sim/{}", env!("CARGO_PKG_VERSION")),
            ..NmxcMockConfig::default()
        };
        let app_version = config.version_string.clone();
        let inventory = StaticInventory::new(Arc::from(vec![site.domain()]));
        let saved = store.snapshot().nmxc;
        let controller = Self {
            inner: NmxcMock::new(Arc::new(inventory), config),
            store,
            domain_uuid: site.domain_uuid,
            app_version,
            mutation: Mutex::new(()),
            partitions: watch::Sender::new(Vec::new()),
            static_config: watch::Sender::new(saved.static_config),
        };
        if let Some(partitions) = saved.partitions {
            controller.restore(&partitions).await?;
        }
        controller.partitions.send_replace(controller.list().await?);
        Ok(controller)
    }

    /// Partition membership, updated after every change.
    pub fn partitions(&self) -> watch::Receiver<Vec<PartitionRecord>> {
        self.partitions.subscribe()
    }

    /// Static configuration, updated after every accepted write.
    pub fn static_config(&self) -> watch::Receiver<static_config::ConfigFiles> {
        self.static_config.subscribe()
    }

    /// Replaces the boot-time partitions with the saved ones, keeping their
    /// IDs and names.
    async fn restore(&self, partitions: &[PartitionRecord]) -> Result<(), ControllerError> {
        for current in self.list().await? {
            let request = nmx::DeletePartitionRequest {
                partition_id: Some(nmx::PartitionId {
                    partition_id: current.id,
                }),
                ..Default::default()
            };
            let response = self
                .inner
                .delete_partition(Request::new(request))
                .await
                .map_err(|source| ControllerError::Internal {
                    operation: "delete partition",
                    source,
                })?
                .into_inner();
            check_restore(&current, response.server_header.as_ref())?;
        }
        for saved in partitions {
            let request = nmx::CreatePartitionRequest {
                name: saved.name.clone(),
                partition_id: Some(nmx::PartitionId {
                    partition_id: saved.id,
                }),
                gpu_resource_id: saved
                    .gpu_uids
                    .iter()
                    .map(|uid| nmx::GpuResourceId {
                        resource_id: Some(nmx::gpu_resource_id::ResourceId::GpuUid(*uid)),
                    })
                    .collect(),
                ..Default::default()
            };
            let response = self
                .inner
                .create_partition(Request::new(request))
                .await
                .map_err(|source| ControllerError::Internal {
                    operation: "create partition",
                    source,
                })?
                .into_inner();
            check_restore(saved, response.server_header.as_ref())?;
        }
        Ok(())
    }

    /// Every partition, ordered by ID.
    async fn list(&self) -> Result<Vec<PartitionRecord>, ControllerError> {
        let response = self
            .inner
            .get_partition_info_list(Request::new(nmx::GetPartitionInfoListRequest::default()))
            .await
            .map_err(|source| ControllerError::Internal {
                operation: "list partitions",
                source,
            })?
            .into_inner();
        let mut partitions: Vec<PartitionRecord> = response
            .partition_info_list
            .into_iter()
            .map(|partition| PartitionRecord {
                id: partition.partition_id.map_or(0, |id| id.partition_id),
                name: partition.name,
                gpu_uids: partition.gpu_uid_list,
            })
            .collect();
        partitions.sort_by_key(|partition| partition.id);
        Ok(partitions)
    }

    /// Runs a partition change, then records and publishes the result. The
    /// change is recorded whatever its return code, since a rejected request
    /// leaves the partitions as they were and recording them is a no-op.
    async fn mutate<T>(&self, change: impl Future<Output = RpcResult<T>>) -> RpcResult<T> {
        let _serialized = self.mutation.lock().await;
        let response = change.await?;
        let recorded = async {
            let partitions = self.list().await?;
            self.store
                .update(|state| state.nmxc.partitions = Some(partitions.clone()))?;
            self.partitions.send_replace(partitions);
            Ok::<(), ControllerError>(())
        };
        if let Err(error) = recorded.await {
            tracing::error!(%error, "NMX-C could not record a partition change");
            return Err(Status::internal(
                "the switch could not save its partition state",
            ));
        }
        Ok(response)
    }

    fn header(&self, return_code: nmx::StReturnCode) -> nmx::ServerHeader {
        nmx::ServerHeader {
            domain_uuid: self.domain_uuid.to_string(),
            app_uuid: String::new(),
            app_ver: self.app_version.clone(),
            return_code: return_code as i32,
        }
    }
}

fn check_restore(
    partition: &PartitionRecord,
    header: Option<&nmx::ServerHeader>,
) -> Result<(), ControllerError> {
    let code = header
        .and_then(|header| nmx::StReturnCode::try_from(header.return_code).ok())
        .unwrap_or(nmx::StReturnCode::NmxStUndefined);
    if code == nmx::StReturnCode::NmxStSuccess {
        return Ok(());
    }
    Err(ControllerError::Restore {
        id: partition.id,
        name: partition.name.clone(),
        code,
    })
}

/// Emits the `NmxController` impl: the methods written out here, plus a
/// delegation to NICo's mock for each listed RPC.
///
/// The attribute is emitted by the macro, not placed around an invocation:
/// attribute macros expand before function-like macros in their body, so
/// `async_trait` would never see the generated methods.
macro_rules! nmx_controller_impl {
    (
        own { $($own:tt)* }
        delegated { $($method:ident($request:ident) -> $response:ident,)* }
    ) => {
        #[tonic::async_trait]
        impl NmxController for Controller {
            $($own)*

            $(
                async fn $method(
                    &self,
                    request: Request<nmx::$request>,
                ) -> RpcResult<nmx::$response> {
                    self.inner.$method(request).await
                }
            )*
        }
    };
}

nmx_controller_impl! {
    own {
        type SubscribeStream = <NmxcMock as NmxController>::SubscribeStream;

        async fn subscribe(
            &self,
            request: Request<nmx::SubscribeRequest>,
        ) -> RpcResult<Self::SubscribeStream> {
            self.inner.subscribe(request).await
        }

        async fn create_partition(
            &self,
            request: Request<nmx::CreatePartitionRequest>,
        ) -> RpcResult<nmx::CreatePartitionResponse> {
            self.mutate(self.inner.create_partition(request)).await
        }

        async fn delete_partition(
            &self,
            request: Request<nmx::DeletePartitionRequest>,
        ) -> RpcResult<nmx::DeletePartitionResponse> {
            self.mutate(self.inner.delete_partition(request)).await
        }

        async fn add_gpus_to_partition(
            &self,
            request: Request<nmx::UpdatePartitionRequest>,
        ) -> RpcResult<nmx::UpdatePartitionResponse> {
            self.mutate(self.inner.add_gpus_to_partition(request)).await
        }

        async fn remove_gpus_from_partition(
            &self,
            request: Request<nmx::UpdatePartitionRequest>,
        ) -> RpcResult<nmx::UpdatePartitionResponse> {
            self.mutate(self.inner.remove_gpus_from_partition(request)).await
        }

        async fn get_static_config(
            &self,
            request: Request<nmx::GetStaticConfigRequest>,
        ) -> RpcResult<nmx::StaticConfigResponse> {
            use nmx::get_static_config_request::ConfigRequest;
            use nmx::static_config::Config;

            let files = self.static_config.borrow().clone();
            let config = match request.into_inner().config_request {
                Some(ConfigRequest::ConfigKeys(keys)) => {
                    Config::ConfigKeyVals(static_config::key_values(&files, &keys.config_key))
                }
                Some(ConfigRequest::ConfigFiles(names)) => Config::ConfigFileContents(
                    static_config::file_contents(&files, &names.config_file),
                ),
                None => {
                    tracing::warn!("NMX-C rejected a static configuration read that names nothing");
                    return Ok(Response::new(nmx::StaticConfigResponse {
                        server_header: Some(self.header(nmx::StReturnCode::NmxStBadparam)),
                        static_config: None,
                    }));
                }
            };
            Ok(Response::new(nmx::StaticConfigResponse {
                server_header: Some(self.header(nmx::StReturnCode::NmxStSuccess)),
                static_config: Some(nmx::StaticConfig {
                    context: None,
                    config: Some(config),
                }),
            }))
        }

        async fn set_static_config(
            &self,
            request: Request<nmx::SetStaticConfigRequest>,
        ) -> RpcResult<nmx::ReturnCode> {
            let config = request.into_inner().static_config.unwrap_or_default();
            let written = self.store.update(|state| {
                static_config::apply(&mut state.nmxc.static_config, &config)
                    .map(|()| state.nmxc.static_config.clone())
            });
            let code = match written {
                Ok(Ok(files)) => {
                    self.static_config.send_replace(files);
                    nmx::StReturnCode::NmxStSuccess
                }
                Ok(Err(rejected)) => {
                    tracing::warn!(error = %rejected, "NMX-C rejected a static configuration write");
                    StaticConfigError::return_code(&rejected)
                }
                Err(error) => {
                    tracing::error!(%error, "NMX-C could not save static configuration");
                    return Err(Status::internal(
                        "the switch could not save its static configuration",
                    ));
                }
            };
            Ok(Response::new(nmx::ReturnCode {
                server_header: Some(self.header(code)),
            }))
        }
    }

    delegated {
        hello(ClientHello) -> ServerHello,
        factory_reset(FactoryResetRequest) -> ReturnCode,
        get_admin_state(GetAdminStateRequest) -> GetAdminStateResponse,
        set_admin_state(SetAdminStateRequest) -> SetAdminStateResponse,
        get_domain_properties(GetDomainPropertiesRequest) -> DomainProperties,
        get_domain_state_info(GetDomainStateInfoRequest) -> DomainStateInfo,
        get_topology_info(GetTopologyInfoRequest) -> FmTopologyInfo,
        get_compute_node_count(GetComputeNodeCountRequest) -> GetComputeNodeCountResponse,
        get_compute_node_location_list(GetComputeNodeLocationListRequest) -> GetComputeNodeLocationListResponse,
        get_compute_node_info_list(GetComputeNodeInfoListRequest) -> GetComputeNodeInfoListResponse,
        get_gpu_info_list(GetGpuInfoListRequest) -> GetGpuInfoListResponse,
        get_switch_node_count(GetSwitchNodeCountRequest) -> GetSwitchNodeCountResponse,
        get_switch_node_location_list(GetSwitchNodeLocationListRequest) -> GetSwitchNodeLocationListResponse,
        get_switch_node_info_list(GetSwitchNodeInfoListRequest) -> GetSwitchNodeInfoListResponse,
        get_switch_info_list(GetSwitchInfoListRequest) -> GetSwitchInfoListResponse,
        get_partition_count(GetPartitionCountRequest) -> GetPartitionCountResponse,
        get_partition_id_list(GetPartitionIdListRequest) -> GetPartitionIdListResponse,
        get_partition_info_list(GetPartitionInfoListRequest) -> GetPartitionInfoListResponse,
        get_conn_count(GetConnCountRequest) -> GetConnCountResponse,
        get_conn_info_list(GetConnInfoListRequest) -> GetConnInfoListResponse,
        get_conn_info_combined(GetConnInfoCombinedRequest) -> ConnInfoCombined,
        get_state_report(GetStateReportRequest) -> GetStateReportResponse,
    }
}
