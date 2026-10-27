// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! `nv` and the SSH login over the control socket, as RMS's SSH sessions use
//! them.

use std::path::PathBuf;
use std::sync::Arc;
use std::time::Duration;

use nvos_sim::cli::Outcome;
use nvos_sim::control::{self, Request, Response};
use nvos_sim::login::{DialogueEnd, change_password_dialogue};
use nvos_sim::nvos::accounts::Accounts;
use nvos_sim::nvos::{ControllerViews, Nvos, Timing, View, tree};
use nvos_sim::site::Site;
use nvos_sim::static_config::ConfigFiles;
use nvos_sim::store::Store;
use serde_json::json;
use tokio::sync::watch;

struct Daemon {
    nvos: Arc<Nvos>,
    socket: PathBuf,
    _state: tempfile::TempDir,
    _topology: watch::Sender<ConfigFiles>,
}

/// Must run inside the test runtime: the control server is spawned on it.
fn daemon(accounts: Accounts) -> Daemon {
    let state = tempfile::tempdir().unwrap();
    let store = Arc::new(Store::open(state.path()).unwrap());
    let topology = watch::Sender::new(ConfigFiles::new());
    let site = Site {
        chassis_serial: "1".into(),
        switch_serial: "SW-1".into(),
        slot_number: 1,
        tray_index: 0,
        topology_id: 0,
        asics: 2,
        domain_uuid: Site::default_domain_uuid("1"),
        compute_nodes: Vec::new(),
        tray_links: Vec::new(),
    };
    let fast = Duration::from_millis(5);
    let nvos = Nvos::boot(
        site,
        store,
        accounts,
        ControllerViews {
            static_config: topology.subscribe(),
            partitions: watch::Sender::new(Vec::new()).subscribe(),
        },
        Timing {
            apply: fast,
            action: fast,
        },
    )
    .unwrap();
    let socket = state.path().join("control.sock");
    let listener = control::bind(&socket).unwrap();
    tokio::spawn(control::serve(listener, Arc::clone(&nvos)));
    Daemon {
        nvos,
        socket,
        _state: state,
        _topology: topology,
    }
}

async fn nv(daemon: &Daemon, command: &str) -> Outcome {
    let socket = daemon.socket.clone();
    let arguments = command.split_whitespace().map(str::to_string).collect();
    let response = tokio::task::spawn_blocking(move || {
        control::call(&socket, &Request::Nv { arguments }).unwrap()
    })
    .await
    .unwrap();
    match response {
        Response::Nv { outcome } => outcome,
        other => panic!("unexpected response {other:?}"),
    }
}

#[tokio::test]
async fn nv_unset_apply_and_save_change_the_configuration() {
    let daemon = daemon(Accounts::with_admin("pw", false));
    daemon
        .nvos
        .cli_set(&tree::segments("/cluster/state"), json!("enabled"))
        .unwrap();
    assert_eq!(nv(&daemon, "config apply --assume-yes").await.exit_code, 0);

    let unset = nv(&daemon, "unset system api mtls ca-certificate").await;
    assert_eq!(unset, Outcome::default());
    let applied = nv(&daemon, "config apply --assume-yes").await;
    assert_eq!(applied.exit_code, 0);
    assert_eq!(
        applied.stdout, "Warning: config apply executed with no config diff\n",
        "nothing was bound, so unsetting changes nothing"
    );
    let restored = nv(
        &daemon,
        "action restore cluster apps nmx-controller manager encryption",
    )
    .await;
    assert_eq!(
        (restored.exit_code, restored.stdout.as_str()),
        (0, "encryption disabled\n")
    );
    assert_eq!(nv(&daemon, "config save").await.stdout, "saved\n");
    assert_eq!(
        daemon
            .nvos
            .show(&tree::segments("/cluster/state"), View::Applied)
            .unwrap(),
        json!("enabled")
    );
}

#[tokio::test]
async fn nv_errors_carry_the_texts_automation_matches() {
    let daemon = daemon(Accounts::with_admin("pw", false));
    let restore = nv(
        &daemon,
        "action restore cluster apps nmx-controller manager encryption",
    )
    .await;
    assert_eq!(restore.exit_code, 1);
    assert_eq!(restore.stderr, "Error: cluster is not enabled\n");
    let invalid = nv(&daemon, "frobnicate").await;
    assert_eq!(invalid.exit_code, 1);
    assert_eq!(invalid.stderr, "Error: Invalid Command: nv frobnicate\n");
}

#[tokio::test]
async fn an_expired_login_changes_the_password_without_asking_for_the_old_one() {
    let daemon = daemon(Accounts::factory());
    let socket = daemon.socket.clone();
    let (result, transcript) = tokio::task::spawn_blocking(move || {
        let mut transcript = Vec::new();
        let state = control::call(
            &socket,
            &Request::LoginState {
                user: "admin".into(),
            },
        );
        assert_eq!(state.unwrap(), Response::LoginState { expired: true });
        let result = change_password_dialogue(
            &socket,
            "admin",
            // RMS answers each prompt with `<password>\r`; the PTY delivers a line.
            &b"S3cret!\r\nS3cret!\r\n"[..],
            &mut transcript,
        );
        (result, String::from_utf8(transcript).unwrap())
    })
    .await
    .unwrap();
    assert_eq!(result, Ok(()));
    assert_eq!(
        transcript,
        "WARNING: Your password has expired.\r\nYou must change your password now and login again!\r\nNew password: \r\nRetype new password: \r\npasswd: password updated successfully\r\n"
    );
    assert!(!transcript.to_lowercase().contains("current password"));
    assert_eq!(daemon.nvos.authenticate("admin", "S3cret!"), Ok(()));
    assert!(!daemon.nvos.password_expired("admin"));
}

#[tokio::test]
async fn mismatched_passwords_leave_the_account_expired() {
    let daemon = daemon(Accounts::factory());
    let socket = daemon.socket.clone();
    let (result, transcript) = tokio::task::spawn_blocking(move || {
        let mut transcript = Vec::new();
        let result =
            change_password_dialogue(&socket, "admin", &b"one\ntwo\n"[..], &mut transcript);
        (result, String::from_utf8(transcript).unwrap())
    })
    .await
    .unwrap();
    assert_eq!(result, Err(DialogueEnd::Refused));
    assert!(transcript.contains("passwd: Authentication token manipulation error"));
    assert!(daemon.nvos.password_expired("admin"));
}
