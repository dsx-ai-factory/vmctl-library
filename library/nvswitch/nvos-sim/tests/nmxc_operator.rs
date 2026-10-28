// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! `nmxc` on the switch reaches the NMX controller through its operator
//! socket, which does not depend on how NMX-C's network port is secured.

use std::os::unix::fs::PermissionsExt;
use std::sync::Arc;

use nmxc_mock::{SimComputeNode, SimGpu};
use nvos_sim::listeners;
use nvos_sim::nmxc::Controller;
use nvos_sim::nmxc_client;
use nvos_sim::site::Site;
use nvos_sim::store::Store;
use tokio::sync::watch;

const GPU_A: u64 = 0x0a00_0000_0000_0101;
const GPU_B: u64 = 0x0a00_0000_0000_0102;

fn site() -> Site {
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
            gpus: vec![
                SimGpu {
                    uid: GPU_A,
                    module_id: 1,
                },
                SimGpu {
                    uid: GPU_B,
                    module_id: 2,
                },
            ],
        }],
        tray_links: Vec::new(),
    }
}

#[tokio::test]
async fn nmxc_manages_partitions_over_the_operator_socket() {
    let state = tempfile::tempdir().unwrap();
    let run = tempfile::tempdir().unwrap();
    let socket = run.path().join("nvos-sim/nmxc.sock");
    let store = Arc::new(Store::open(state.path()).unwrap());
    let controller = Arc::new(Controller::start(&site(), store).await.unwrap());
    let listener = listeners::bind_nmxc_local(&socket).unwrap();
    assert_eq!(
        std::fs::metadata(&socket).unwrap().permissions().mode() & 0o777,
        0o600
    );
    let (stop, stopping) = watch::channel(false);
    let server = tokio::spawn(listeners::serve_nmxc_local(listener, controller, stopping));
    let endpoint = format!("unix:{}", socket.display());
    let run_nmxc = |words: &[&str]| {
        let endpoint = endpoint.clone();
        let words: Vec<String> = words.iter().map(|word| word.to_string()).collect();
        async move { nmxc_client::run(&endpoint, &words).await }
    };

    // A factory switch holds every GPU in the default partition.
    let deleted = run_nmxc(&["delete", "32766"]).await;
    assert_eq!(deleted.exit_code, 0, "{}", deleted.stderr);
    let created = run_nmxc(&["create", "pair", "0x0a00000000000101", "0x0a00000000000102"]).await;
    assert_eq!(created.exit_code, 0, "{}", created.stderr);
    let listed = run_nmxc(&["list"]).await;
    assert_eq!(listed.exit_code, 0, "{}", listed.stderr);
    assert!(
        listed
            .stdout
            .lines()
            .any(|line| line.ends_with("\tpair\t0x0a00000000000101,0x0a00000000000102")),
        "{}",
        listed.stdout
    );

    stop.send_replace(true);
    server.await.unwrap().unwrap();
}
