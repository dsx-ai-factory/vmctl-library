// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! NMX-C over gRPC, driven with the upstream client the way NICo and RMS
//! drive a tray's controller.

use std::path::Path;
use std::sync::Arc;

use libnmxc::nmxc_model as nmx;
use libnmxc::nmxc_model::nmx_controller_client::NmxControllerClient;
use libnmxc::nmxc_model::nmx_controller_server::NmxControllerServer;
use nmxc_mock::{SimComputeNode, SimGpu};
use nvos_sim::nmxc::Controller;
use nvos_sim::site::Site;
use nvos_sim::store::{PartitionRecord, Store};
use tokio::sync::oneshot;
use tokio_stream::wrappers::TcpListenerStream;
use tonic::transport::Channel;

const GPU_A: u64 = 0x0a00_0000_0000_0101;
const GPU_B: u64 = 0x0a00_0000_0000_0102;

fn site(gpus: &[u64]) -> Site {
    Site {
        chassis_serial: "RACK-1".into(),
        switch_serial: "SW-1".into(),
        slot_number: 19,
        tray_index: 0,
        topology_id: 0,
        asics: 2,
        domain_uuid: Site::default_domain_uuid("RACK-1"),
        compute_nodes: vec![SimComputeNode {
            chassis_serial: "RACK-1".into(),
            slot_number: 3,
            tray_index: 0,
            host_id: 1,
            gpus: gpus
                .iter()
                .enumerate()
                .map(|(index, uid)| SimGpu {
                    uid: *uid,
                    module_id: index as u32 + 1,
                })
                .collect(),
        }],
        tray_links: Vec::new(),
    }
}

/// A running controller and a client connected to it.
struct Running {
    client: NmxControllerClient<Channel>,
    controller: Arc<Controller>,
    stop: Option<oneshot::Sender<()>>,
    server: tokio::task::JoinHandle<()>,
}

impl Running {
    async fn start(site: &Site, state_dir: &Path) -> Self {
        let store = Arc::new(Store::open(state_dir).unwrap());
        let controller = Arc::new(Controller::start(site, store).await.unwrap());
        let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
        let address = listener.local_addr().unwrap();
        let (stop, stopped) = oneshot::channel();
        let served = Arc::clone(&controller);
        let server = tokio::spawn(async move {
            tonic::transport::Server::builder()
                .add_service(NmxControllerServer::from_arc(served))
                .serve_with_incoming_shutdown(TcpListenerStream::new(listener), async {
                    stopped.await.ok();
                })
                .await
                .unwrap();
        });
        let client = NmxControllerClient::connect(format!("http://{address}"))
            .await
            .unwrap();
        Self {
            client,
            controller,
            stop: Some(stop),
            server,
        }
    }

    async fn stop(mut self) {
        drop(self.client);
        self.stop.take().unwrap().send(()).unwrap();
        self.server.await.unwrap();
    }
}

fn succeeded(header: Option<nmx::ServerHeader>) -> nmx::ServerHeader {
    let header = header.expect("every NMX-C response carries a server header");
    assert_eq!(
        header.return_code,
        nmx::StReturnCode::NmxStSuccess as i32,
        "unexpected return code in {header:?}"
    );
    header
}

async fn partitions(client: &mut NmxControllerClient<Channel>) -> Vec<(u32, String, Vec<u64>)> {
    let response = client
        .get_partition_info_list(nmx::GetPartitionInfoListRequest::default())
        .await
        .unwrap()
        .into_inner();
    succeeded(response.server_header);
    let mut partitions: Vec<_> = response
        .partition_info_list
        .into_iter()
        .map(|p| (p.partition_id.unwrap().partition_id, p.name, p.gpu_uid_list))
        .collect();
    partitions.sort();
    partitions
}

fn create(name: &str, gpus: &[u64]) -> nmx::CreatePartitionRequest {
    nmx::CreatePartitionRequest {
        name: name.into(),
        gpu_resource_id: gpus
            .iter()
            .map(|uid| nmx::GpuResourceId {
                resource_id: Some(nmx::gpu_resource_id::ResourceId::GpuUid(*uid)),
            })
            .collect(),
        ..Default::default()
    }
}

#[tokio::test]
async fn hello_reports_the_tray_domain() {
    let state = tempfile::tempdir().unwrap();
    let site = site(&[GPU_A]);
    let mut running = Running::start(&site, state.path()).await;
    let hello = running
        .client
        .hello(nmx::ClientHello {
            gateway_id: "carbide".into(),
            major_version: nmx::ProtoMsgMajorVersion::ProtoMsgMajorVersion as i32,
            minor_version: nmx::ProtoMsgMinorVersion::ProtoMsgMinorVersion as i32,
        })
        .await
        .unwrap()
        .into_inner();
    let header = succeeded(hello.server_header);
    assert_eq!(header.domain_uuid, site.domain_uuid.to_string());
    running.stop().await;
}

#[tokio::test]
async fn partitions_survive_a_restart_with_their_ids() {
    let state = tempfile::tempdir().unwrap();
    let site = site(&[GPU_A, GPU_B]);

    let mut running = Running::start(&site, state.path()).await;
    assert_eq!(
        partitions(&mut running.client).await,
        vec![(32766, "Default".into(), vec![GPU_A, GPU_B])],
        "a factory-fresh tray boots with every GPU in the default partition"
    );
    let mut published = running.controller.partitions();
    let deleted = running
        .client
        .delete_partition(nmx::DeletePartitionRequest {
            partition_id: Some(nmx::PartitionId {
                partition_id: 32766,
            }),
            ..Default::default()
        })
        .await
        .unwrap()
        .into_inner();
    succeeded(deleted.server_header);
    for (name, gpu) in [("tray_partition_3", GPU_A), ("tenant", GPU_B)] {
        let created = running
            .client
            .create_partition(create(name, &[gpu]))
            .await
            .unwrap();
        succeeded(created.into_inner().server_header);
    }
    let expected = vec![
        (1, "tray_partition_3".to_string(), vec![GPU_A]),
        (2, "tenant".to_string(), vec![GPU_B]),
    ];
    assert_eq!(partitions(&mut running.client).await, expected);
    assert!(published.has_changed().unwrap());
    let records: Vec<_> = published
        .borrow_and_update()
        .iter()
        .map(|PartitionRecord { id, name, gpu_uids }| (*id, name.clone(), gpu_uids.clone()))
        .collect();
    assert_eq!(records, expected, "the data path sees what NMX-C reports");
    running.stop().await;

    let mut restarted = Running::start(&site, state.path()).await;
    assert_eq!(partitions(&mut restarted.client).await, expected);
    restarted.stop().await;
}

#[tokio::test]
async fn rejected_partition_change_keeps_the_saved_state() {
    let state = tempfile::tempdir().unwrap();
    let site = site(&[GPU_A]);
    let mut running = Running::start(&site, state.path()).await;
    let rejected = running
        .client
        .create_partition(create("second-home", &[GPU_A]))
        .await
        .unwrap()
        .into_inner();
    assert_eq!(
        rejected.server_header.unwrap().return_code,
        nmx::StReturnCode::NmxStResourceInUse as i32,
        "a GPU belongs to one partition at a time"
    );
    running.stop().await;
    let mut restarted = Running::start(&site, state.path()).await;
    assert_eq!(
        partitions(&mut restarted.client).await,
        vec![(32766, "Default".into(), vec![GPU_A])]
    );
    restarted.stop().await;
}

#[tokio::test]
async fn static_config_written_by_key_reads_back_as_a_file_after_restart() {
    let state = tempfile::tempdir().unwrap();
    let site = site(&[]);
    let mut running = Running::start(&site, state.path()).await;
    let written = running
        .client
        .set_static_config(nmx::SetStaticConfigRequest {
            gateway_id: "rack-manager-grpc-client".into(),
            static_config: Some(nmx::StaticConfig {
                context: None,
                config: Some(nmx::static_config::Config::ConfigKeyVals(
                    nmx::ConfigKeyVals {
                        config_key_val: vec![nmx::ConfigKeyVal {
                            config_file_name: "fm_config".into(),
                            key: "MNNVL_TOPOLOGY".into(),
                            value: "gb200_nvl72r1_c2g4_topology".into(),
                        }],
                    },
                )),
            }),
        })
        .await
        .unwrap()
        .into_inner();
    succeeded(written.server_header);
    running.stop().await;

    let mut restarted = Running::start(&site, state.path()).await;
    let read = restarted
        .client
        .get_static_config(nmx::GetStaticConfigRequest {
            gateway_id: "rack-manager-grpc-client".into(),
            context: None,
            config_request: Some(nmx::get_static_config_request::ConfigRequest::ConfigFiles(
                nmx::ConfigFiles {
                    config_file: vec![nmx::ConfigFile {
                        config_file_name: "fm_config".into(),
                    }],
                },
            )),
        })
        .await
        .unwrap()
        .into_inner();
    succeeded(read.server_header);
    let Some(nmx::static_config::Config::ConfigFileContents(contents)) =
        read.static_config.unwrap().config
    else {
        panic!("a file read answers with file contents");
    };
    assert_eq!(
        contents.config_file_content[0].config_file_content,
        "MNNVL_TOPOLOGY=gb200_nvl72r1_c2g4_topology\n"
    );
    restarted.stop().await;
}

#[tokio::test]
async fn restoring_a_partition_whose_gpu_left_the_domain_fails_with_guidance() {
    let state = tempfile::tempdir().unwrap();
    let store = Store::open(state.path()).unwrap();
    store
        .update(|state| {
            state.nmxc.partitions = Some(vec![PartitionRecord {
                id: 7,
                name: "tenant".into(),
                gpu_uids: vec![GPU_B],
            }])
        })
        .unwrap();
    drop(store);
    let store = Arc::new(Store::open(state.path()).unwrap());
    let error = match Controller::start(&site(&[GPU_A]), store).await {
        Ok(_) => panic!("a partition with an unknown GPU cannot be restored"),
        Err(error) => error,
    };
    assert_eq!(
        error.to_string(),
        "NMX-C rejected a saved partition while restoring switch state\n  partition id: 7\n  partition name: tenant\n  return code: NmxStBadparam\n  hint: the domain inventory no longer contains the partition's GPUs; restore the inventory or remove the switch state"
    );
}
