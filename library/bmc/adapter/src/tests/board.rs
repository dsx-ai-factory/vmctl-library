// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

use bmc_mock::libvirt::BoardCycleOutcome;

use super::*;

#[tokio::test]
async fn board_full_cycle_routes_only_the_attached_hosts_system() {
    let fixture = Fixture::start(&["--board-power"]).await;
    let path = format!("{}/Actions/ComputerSystem.Reset", fixture.system().await);
    let reset = json!({"ResetType":"FullPowerCycle"});
    assert_eq!(
        fixture
            .request(
                "POST",
                "/redfish/v1/Systems/missing/Actions/ComputerSystem.Reset",
                reset.clone()
            )
            .await
            .0,
        StatusCode::NOT_FOUND
    );
    assert_eq!(
        fixture.request("POST", &path, reset).await.0,
        StatusCode::NO_CONTENT
    );
    assert_eq!(
        fixture
            .log()
            .iter()
            .filter(|c| *c == "board-full-power-cycle")
            .count(),
        1
    );
    fixture.stop().await;
}

#[tokio::test]
async fn hpe_aux_retry_joins_cycle_and_logs_one_completion() {
    let fixture = Fixture::start(&[
        "--board-power",
        "--hardware-profile",
        "hpe_proliant_dl380a_gen11",
    ])
    .await;
    let system = fixture.system().await;
    let path = format!("{system}/Actions/Oem/Hpe/HpeComputerSystemExt.SystemReset");
    let hold = fixture.directory.path().join("hold-board");
    std::fs::write(&hold, "").unwrap();
    let aux = || fixture.request("POST", &path, json!({"ResetType":"AuxCycle"}));
    let release = async {
        fixture
            .wait_for_command(0, &["board-full-power-cycle"])
            .await;
        std::fs::remove_file(&hold).unwrap();
    };
    let (first, retry, ()) = tokio::join!(aux(), aux(), release);
    assert_eq!(
        (first.0, retry.0),
        (StatusCode::NO_CONTENT, StatusCode::NO_CONTENT)
    );
    assert_eq!(
        fixture
            .log()
            .iter()
            .filter(|cmd| *cmd == "board-full-power-cycle")
            .count(),
        1
    );
    assert_eq!(aux().await.0, StatusCode::NO_CONTENT);
    assert_eq!(
        fixture
            .log()
            .iter()
            .filter(|cmd| *cmd == "board-full-power-cycle")
            .count(),
        1
    );
    let (_, log) = fixture
        .request(
            "GET",
            "/redfish/v1/Managers/1/LogServices/IEL/Entries",
            json!({}),
        )
        .await;
    assert_eq!(
        log["Members"]
            .as_array()
            .unwrap()
            .iter()
            .filter(|e| e["Message"] == "Server reset.")
            .count(),
        1,
        "{log}"
    );
    let before = fixture.log().len();
    let (status, _) = fixture
        .request(
            "POST",
            &format!("{system}/Actions/ComputerSystem.Reset"),
            json!({"ResetType":"ForceRestart"}),
        )
        .await;
    assert!(status.is_success());
    fixture.wait_for_command(before, &["reset"]).await;
    let commands = fixture.log();
    let index = |cmd| commands[before..].iter().position(|c| c == cmd).unwrap();
    assert!(index("board-prepare-host-reset") < index("reset"));
    fixture.stop().await;
}

#[tokio::test]
async fn slow_board_cycle_consumes_cd_once_even_without_observed_off() {
    let fixture =
        Fixture::start(&["--board-power", "--hardware-profile", "dell_poweredge_r750"]).await;
    let system = fixture.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let (status, _) = fixture
        .request(
            "PATCH",
            &system,
            json!({
                "Boot":{"BootSourceOverrideEnabled":"Once","BootSourceOverrideTarget":"Cd"}
            }),
        )
        .await;
    assert!(status.is_success());
    let hold = fixture.directory.path().join("hold-board");
    let xml = fixture.directory.path().join("defined-xml");
    std::fs::write(&hold, "").unwrap();
    std::fs::write(&xml, "").unwrap();
    // domstate reports On for the entire test. Only the acknowledged cycle
    // tells the backend that a cold boot occurred.
    let release = async {
        fixture
            .wait_for_command(0, &["board-full-power-cycle"])
            .await;
        assert!(
            std::fs::read_to_string(&xml)
                .unwrap()
                .contains(r#"<boot dev="cdrom""#)
        );
        tokio::time::sleep(Duration::from_secs(32)).await;
        std::fs::remove_file(&hold).unwrap();
    };
    let (response, ()) = tokio::join!(
        fixture.request("POST", &reset, json!({"ResetType":"FullPowerCycle"})),
        release
    );
    assert_eq!(response.0, StatusCode::NO_CONTENT, "{response:?}");
    let (_, body) = fixture.request("GET", &system, json!({})).await;
    assert_eq!(body["Boot"]["BootSourceOverrideEnabled"], "Disabled");
    std::fs::write(&xml, "").unwrap();
    let before = fixture.log().len();
    let (status, _) = fixture
        .request("POST", &reset, json!({"ResetType":"ForceRestart"}))
        .await;
    assert!(status.is_success());
    fixture.wait_for_command(before, &["reset"]).await;
    assert!(
        !std::fs::read_to_string(xml)
            .unwrap()
            .contains(r#"<boot dev="cdrom""#)
    );
    fixture.stop().await;
}

#[tokio::test]
async fn failed_board_cycle_tracks_whether_host_booted() {
    for (failure, expected) in [
        ("board-full-power-cycle-fails", "Once"),
        ("aux-off-failed", "Disabled"),
    ] {
        let fixture =
            Fixture::start(&["--board-power", "--hardware-profile", "dell_poweredge_r750"]).await;
        let system = fixture.system().await;
        let (status, _) = fixture
            .request(
                "PATCH",
                &system,
                json!({
                    "Boot":{"BootSourceOverrideEnabled":"Once","BootSourceOverrideTarget":"Pxe"}
                }),
            )
            .await;
        assert!(status.is_success());
        std::fs::write(fixture.directory.path().join(failure), "").unwrap();
        let (status, _) = fixture
            .request(
                "POST",
                &format!("{system}/Actions/ComputerSystem.Reset"),
                json!({"ResetType":"FullPowerCycle"}),
            )
            .await;
        assert_eq!(status, StatusCode::INTERNAL_SERVER_ERROR);
        let (_, body) = fixture.request("GET", &system, json!({})).await;
        assert_eq!(body["Boot"]["BootSourceOverrideEnabled"], expected);
        fixture.stop().await;
    }
}

#[tokio::test]
async fn restart_waits_for_cycle_before_preparing_rails() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let path = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let hold = bmc.directory.path().join("hold-board");
    std::fs::write(&hold, "").unwrap();
    let restart = async {
        bmc.wait_for_command(0, &["board-full-power-cycle"]).await;
        let request = bmc.request("POST", &path, json!({"ResetType":"ForceRestart"}));
        tokio::pin!(request);
        assert!(
            tokio::time::timeout(Duration::from_millis(100), &mut request)
                .await
                .is_err()
        );
        assert!(
            !bmc.log()
                .iter()
                .any(|command| command == "board-prepare-host-reset")
        );
        std::fs::remove_file(hold).unwrap();
        request.await
    };
    let (cycle, restart) = tokio::join!(
        bmc.request("POST", &path, json!({"ResetType":"FullPowerCycle"})),
        restart
    );
    assert!(cycle.0.is_success() && restart.0.is_success());
    bmc.wait_for_command(0, &["reset"]).await;
    let before = bmc.log().len();
    let (off, _) = bmc
        .request("POST", &path, json!({"ResetType":"ForceOff"}))
        .await;
    assert!(off.is_success(), "{off}");
    bmc.wait_for_command(before, &["destroy"]).await;
    assert!(
        !bmc.log()[before..]
            .iter()
            .any(|cmd| cmd.starts_with("board-"))
    );
    let system = bmc.system().await;
    tokio::time::timeout(Duration::from_secs(12), async {
        loop {
            if bmc.request("GET", &system, json!({})).await.1["PowerState"] == "Off" {
                break;
            }
            tokio::time::sleep(Duration::from_millis(100)).await;
        }
    })
    .await
    .unwrap();
    let (status, _) = bmc.request("POST", &path, json!({"ResetType":"On"})).await;
    assert!(status.is_success(), "{status}");
    bmc.wait_for_command(before, &["start"]).await;
    let log = bmc.log();
    let commands = &log[before..];
    assert!(
        commands
            .iter()
            .position(|c| c == "board-prepare-host-reset")
            .unwrap()
            < commands.iter().position(|c| c == "start").unwrap()
    );
    bmc.stop().await;
}

#[tokio::test]
async fn a_boot_override_written_during_a_cycle_survives_completion() {
    let bmc = Fixture::start(&["--board-power", "--hardware-profile", "dell_poweredge_r750"]).await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let policy = |target| json!({"Boot":{"BootSourceOverrideEnabled":"Once","BootSourceOverrideTarget":target}});
    assert!(
        bmc.request("PATCH", &system, policy("Cd"))
            .await
            .0
            .is_success()
    );
    let hold = bmc.directory.path().join("hold-board");
    std::fs::write(&hold, "").unwrap();
    let update = async {
        bmc.wait_for_command(0, &["board-full-power-cycle"]).await;
        let unrelated_patch = bmc.request("PATCH", &system, json!({"AssetTag": "test"}));
        assert!(
            tokio::time::timeout(Duration::from_secs(2), unrelated_patch)
                .await
                .expect("a PATCH without boot settings must not wait for a cycle")
                .0
                .is_success()
        );
        let patch = bmc.request("PATCH", &system, policy("Pxe"));
        tokio::pin!(patch);
        assert!(
            tokio::time::timeout(Duration::from_millis(100), &mut patch)
                .await
                .is_err()
        );
        std::fs::remove_file(hold).unwrap();
        patch.await
    };
    let (cycle, patch) = tokio::join!(
        bmc.request("POST", &reset, json!({"ResetType":"FullPowerCycle"})),
        update
    );
    assert!(cycle.0.is_success() && patch.0.is_success());
    let (_, system) = bmc.request("GET", &system, json!({})).await;
    assert_eq!(system["Boot"]["BootSourceOverrideTarget"], "Pxe");
    assert_eq!(system["Boot"]["BootSourceOverrideEnabled"], "Once");
    bmc.stop().await;
}

#[tokio::test]
async fn a_timed_out_cycle_consumes_its_once_override_on_late_completion() {
    check_late_board_completion("running\n", "On").await;
}

#[tokio::test]
async fn a_late_cold_boot_releases_boot_policy_even_if_the_host_is_off() {
    check_late_board_completion("shut off\n", "Off").await;
}

async fn check_late_board_completion(domain_state: &str, power_state: &str) {
    let bmc = Fixture::start(&["--board-power", "--hardware-profile", "dell_poweredge_r750"]).await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let policy = |target| json!({"Boot":{"BootSourceOverrideEnabled":"Once","BootSourceOverrideTarget":target}});
    assert!(
        bmc.request("PATCH", &system, policy("Cd"))
            .await
            .0
            .is_success()
    );
    let hold = bmc.directory.path().join("hold-board");
    std::fs::write(&hold, "").unwrap();
    let outcome = bmc
        .bmc
        .callbacks
        .session()
        .await
        .unwrap()
        .board_cycle(Duration::from_millis(50), false)
        .await
        .unwrap();
    assert!(matches!(
        outcome,
        BoardCycleOutcome::AcknowledgementTimedOut
    ));
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "FullPowerCycle"}))
        .await;
    assert_eq!(status, StatusCode::INTERNAL_SERVER_ERROR);
    assert_eq!(
        bmc.request("PATCH", &system, policy("Pxe")).await.0,
        StatusCode::CONFLICT
    );
    assert!(
        bmc.request("PATCH", &system, json!({"AssetTag": "test"}))
            .await
            .0
            .is_success()
    );
    // The shim confirms the cold boot on exit. The next domain observation
    // may already reflect a ForceOff that followed that boot.
    std::fs::write(bmc.directory.path().join("power"), domain_state).unwrap();
    std::fs::remove_file(hold).unwrap();
    tokio::time::timeout(Duration::from_secs(10), async {
        loop {
            let (_, state) = bmc.request("GET", &system, json!({})).await;
            if state["Boot"]["BootSourceOverrideEnabled"] == "Disabled"
                && state["PowerState"] == power_state
            {
                break;
            }
            tokio::time::sleep(Duration::from_millis(50)).await;
        }
    })
    .await
    .expect("late cold boot must consume the applied override");
    assert!(
        bmc.request("PATCH", &system, policy("Pxe"))
            .await
            .0
            .is_success()
    );
    let (_, state) = bmc.request("GET", &system, json!({})).await;
    assert_eq!(state["Boot"]["BootSourceOverrideTarget"], "Pxe");
    assert_eq!(state["Boot"]["BootSourceOverrideEnabled"], "Once");
    // The provisional HTTP error must not hide the late result or cause a
    // second board cycle.
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "FullPowerCycle"}))
        .await;
    assert_eq!(status, StatusCode::NO_CONTENT);
    let (_, state) = bmc.request("GET", &system, json!({})).await;
    assert_eq!(state["Boot"]["BootSourceOverrideEnabled"], "Once");
    assert_eq!(
        bmc.log()
            .iter()
            .filter(|cmd| *cmd == "board-full-power-cycle")
            .count(),
        1
    );
    bmc.stop().await;
}

const BOARD_CYCLE: &str = "board-full-power-cycle";

fn count(log: &[String], command: &str) -> usize {
    log.iter().filter(|c| *c == command).count()
}

/// Waits until the backend no longer watches a board cycle whose request timed
/// out: it then lets the boot settings change.
async fn wait_for_late_board_cycle(bmc: &Fixture, system: &str) {
    let policy = json!({"Boot":{"BootSourceOverrideEnabled":"Disabled"}});
    tokio::time::timeout(Duration::from_secs(10), async {
        while bmc.request("PATCH", system, policy.clone()).await.0 == StatusCode::CONFLICT {
            tokio::time::sleep(Duration::from_millis(50)).await;
        }
    })
    .await
    .expect("the backend must see the late cycle end");
}

/// A cycle request shortly after a completed cycle is that cycle's retry and
/// runs nothing. Once the BMC has accepted another host power request, the
/// next cycle request is a new one: answering it from the earlier result would
/// leave the host off behind a reported cycle.
#[tokio::test]
async fn a_host_power_request_ends_the_board_cycle_retry_window() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let reset = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1, "a retry joins");
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceOff"}))
        .await;
    assert!(status.is_success(), "{status}");
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2, "a retry joins");
    bmc.stop().await;
}

#[tokio::test]
async fn a_host_power_request_ends_the_hpe_aux_cycle_retry_window() {
    let bmc = Fixture::start(&[
        "--board-power",
        "--hardware-profile",
        "hpe_proliant_dl380a_gen11",
    ])
    .await;
    let system = bmc.system().await;
    let path = format!("{system}/Actions/Oem/Hpe/HpeComputerSystemExt.SystemReset");
    let aux = || bmc.request("POST", &path, json!({"ResetType": "AuxCycle"}));
    assert_eq!(aux().await.0, StatusCode::NO_CONTENT);
    assert_eq!(aux().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1, "a retry joins");
    let (status, _) = bmc
        .request(
            "POST",
            &format!("{system}/Actions/ComputerSystem.Reset"),
            json!({"ResetType": "ForceOff"}),
        )
        .await;
    assert!(status.is_success(), "{status}");
    assert_eq!(aux().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    bmc.stop().await;
}

/// bmc-mock accepts a power-off at once while a cycle runs, and the backend
/// runs it after the cycle. The cycle is not disturbed and requests that
/// arrive while it runs still join it, but its result answers none after it.
#[tokio::test]
async fn a_host_power_request_during_a_board_cycle_ends_its_retries_when_it_ends() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let reset = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    let hold = bmc.directory.path().join("hold-board");
    std::fs::write(&hold, "").unwrap();
    let during = async {
        bmc.wait_for_command(0, &[BOARD_CYCLE]).await;
        let (off, _) = bmc
            .request("POST", &reset, json!({"ResetType": "ForceOff"}))
            .await;
        assert!(off.is_success(), "{off}");
        let retry = cycle();
        tokio::pin!(retry);
        assert!(
            tokio::time::timeout(Duration::from_millis(200), &mut retry)
                .await
                .is_err(),
            "a retry waits for the running cycle"
        );
        assert_eq!(count(&bmc.log(), "destroy"), 0);
        std::fs::remove_file(&hold).unwrap();
        retry.await
    };
    let (first, retry) = tokio::join!(cycle(), during);
    assert_eq!(
        (first.0, retry.0),
        (StatusCode::NO_CONTENT, StatusCode::NO_CONTENT)
    );
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1);
    bmc.wait_for_command(0, &["destroy"]).await;
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    bmc.stop().await;
}

/// The backend remembers a cycle that ended after its request timed out and
/// answers the next cycle request with it. A host power request in between
/// makes it forget that result, so the cycle request runs a new cycle.
#[tokio::test]
async fn a_late_board_cycle_result_is_forgotten_after_a_host_power_request() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let hold = bmc.directory.path().join("hold-board");
    std::fs::write(&hold, "").unwrap();
    let outcome = bmc
        .bmc
        .callbacks
        .session()
        .await
        .unwrap()
        .board_cycle(Duration::from_millis(50), false)
        .await
        .unwrap();
    assert!(matches!(
        outcome,
        BoardCycleOutcome::AcknowledgementTimedOut
    ));
    std::fs::remove_file(&hold).unwrap();
    wait_for_late_board_cycle(&bmc, &system).await;
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceOff"}))
        .await;
    assert!(status.is_success(), "{status}");
    let (status, body) = bmc
        .request("POST", &reset, json!({"ResetType": "FullPowerCycle"}))
        .await;
    assert_eq!(status, StatusCode::NO_CONTENT, "{body}");
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    bmc.stop().await;
}

/// A host power command that the backend runs while it still watches a cycle
/// whose request timed out does not stop the watch, but the late result then
/// answers no cycle request.
#[tokio::test]
async fn a_late_board_cycle_result_is_not_kept_after_a_host_power_request_during_it() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let hold = bmc.directory.path().join("hold-board");
    std::fs::write(&hold, "").unwrap();
    let outcome = bmc
        .bmc
        .callbacks
        .session()
        .await
        .unwrap()
        .board_cycle(Duration::from_millis(50), false)
        .await
        .unwrap();
    assert!(matches!(
        outcome,
        BoardCycleOutcome::AcknowledgementTimedOut
    ));
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceOff"}))
        .await;
    assert!(status.is_success(), "{status}");
    bmc.wait_for_command(0, &["destroy"]).await;
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "FullPowerCycle"}))
        .await;
    assert_eq!(
        status,
        StatusCode::INTERNAL_SERVER_ERROR,
        "the cycle still runs"
    );
    std::fs::remove_file(&hold).unwrap();
    wait_for_late_board_cycle(&bmc, &system).await;
    let (status, body) = bmc
        .request("POST", &reset, json!({"ResetType": "FullPowerCycle"}))
        .await;
    assert_eq!(status, StatusCode::NO_CONTENT, "{body}");
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    bmc.stop().await;
}

/// A media boot's start or reset is a host power request too, so it ends the
/// retry window. Inserting the medium sends none and leaves the window open.
#[tokio::test]
async fn a_media_boot_ends_the_board_cycle_retry_window() {
    let bmc = Fixture::start(&["--board-power", "--hardware-profile", "dell_poweredge_r750"]).await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let drive = format!("{system}/VirtualMedia/ConfigCd");
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    let (status, _) = bmc
        .request(
            "POST",
            &format!("{drive}/Actions/VirtualMedia.InsertMedia"),
            json!({"Image": IMAGE, "WriteProtected": true}),
        )
        .await;
    assert_eq!(status, StatusCode::NO_CONTENT);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1, "a retry joins");
    let (status, body) = bmc
        .request(
            "POST",
            &format!("{drive}/Actions/Oem/VM.BootOnce"),
            json!({"Image": IMAGE, "MediaId": "media-1"}),
        )
        .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    assert_eq!(count(&bmc.log(), "reset"), 1);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    bmc.stop().await;
}

/// A repeated request for a media boot the shim already accepted sends no
/// power command, so a cycle request after it is still the cycle's retry.
#[tokio::test]
async fn a_repeated_media_boot_leaves_the_board_cycle_retry_window_open() {
    let bmc = Fixture::start(&["--board-power", "--hardware-profile", "dell_poweredge_r750"]).await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let drive = format!("{system}/VirtualMedia/ConfigCd");
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    let (status, _) = bmc
        .request(
            "POST",
            &format!("{drive}/Actions/VirtualMedia.InsertMedia"),
            json!({"Image": IMAGE, "WriteProtected": true}),
        )
        .await;
    assert_eq!(status, StatusCode::NO_CONTENT);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    std::fs::write(
        bmc.directory.path().join("selection"),
        r#"{"attempt":{"media_id":"media-1","state":"started"}}"#,
    )
    .unwrap();
    let before = bmc.log().len();
    let (status, body) = bmc
        .request(
            "POST",
            &format!("{drive}/Actions/Oem/VM.BootOnce"),
            json!({"Image": IMAGE, "MediaId": "media-1"}),
        )
        .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let commands = bmc.log()[before..].to_vec();
    assert!(
        !commands.iter().any(|c| c == "reset" || c == "start"),
        "{commands:?}"
    );
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1, "a retry joins");
    bmc.stop().await;
}

/// bmc-mock's IPMI stand-in restarts the host without a Redfish reset. That
/// ends the retry window as well.
#[tokio::test]
async fn an_ipmi_chassis_reset_ends_the_board_cycle_retry_window() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let reset = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    let (status, body) = bmc
        .request("POST", "/ipmi", json!({"action": "bmc_cold_reset"}))
        .await;
    assert_eq!((status, &body["success"]), (StatusCode::OK, &json!(true)));
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1, "a retry joins");
    let before = bmc.log().len();
    let (status, body) = bmc
        .request("POST", "/ipmi", json!({"action": "chassis_power_reset"}))
        .await;
    assert_eq!((status, &body["success"]), (StatusCode::OK, &json!(true)));
    bmc.wait_for_command(before, &["reset"]).await;
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    bmc.stop().await;
}

/// A restart that bmc-mock's IPMI stand-in does not take, or that the backend
/// refuses, did not reach the host: a cycle request after it is still the
/// cycle's retry. The client gets bmc-mock's reply unchanged.
#[tokio::test]
async fn a_refused_ipmi_chassis_reset_leaves_the_board_cycle_retry_window_open() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    let restart = json!({"action": "chassis_power_reset"});
    // The host is off, so the backend refuses a restart.
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceOff"}))
        .await;
    assert!(status.is_success(), "{status}");
    tokio::time::timeout(Duration::from_secs(12), async {
        while bmc.request("GET", &system, json!({})).await.1["PowerState"] != "Off" {
            tokio::time::sleep(Duration::from_millis(100)).await;
        }
    })
    .await
    .unwrap();
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    let before = bmc.log().len();

    let unsupported = bmc
        .bmc
        .router
        .clone()
        .oneshot(
            Request::builder()
                .method("POST")
                .uri("/ipmi")
                .header("content-type", "text/plain")
                .body(Body::from(restart.to_string()))
                .unwrap(),
        )
        .await
        .unwrap();
    assert_eq!(unsupported.status(), StatusCode::UNSUPPORTED_MEDIA_TYPE);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1, "a retry joins");

    let (status, body) = bmc.request("POST", "/ipmi", restart).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(body["success"], false, "{body}");
    assert!(body["error"].is_string(), "{body}");
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1, "a retry joins");
    assert_eq!(count(&bmc.log()[before..], "reset"), 0);

    // A Redfish reset that bmc-mock refuses is the same.
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceOff"}))
        .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1, "a retry joins");
    bmc.stop().await;
}

/// A media boot whose reset the shim refuses did not reach the host and leaves
/// the retry window open. One whose outcome is unknown ends it: the host may
/// have been reset.
#[tokio::test]
async fn a_failed_media_boot_ends_the_board_cycle_retry_window_only_if_it_may_have_run() {
    for (failure, cycles) in [("reset-fails", 1), ("reset-uncertain", 2)] {
        let bmc =
            Fixture::start(&["--board-power", "--hardware-profile", "dell_poweredge_r750"]).await;
        let system = bmc.system().await;
        let reset = format!("{system}/Actions/ComputerSystem.Reset");
        let drive = format!("{system}/VirtualMedia/ConfigCd");
        let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
        assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
        let (status, _) = bmc
            .request(
                "POST",
                &format!("{drive}/Actions/VirtualMedia.InsertMedia"),
                json!({"Image": IMAGE, "WriteProtected": true}),
            )
            .await;
        assert_eq!(status, StatusCode::NO_CONTENT);
        std::fs::write(bmc.directory.path().join(failure), "").unwrap();
        let (status, body) = bmc
            .request(
                "POST",
                &format!("{drive}/Actions/Oem/VM.BootOnce"),
                json!({"Image": IMAGE, "MediaId": "media-1"}),
            )
            .await;
        assert_eq!(
            status,
            StatusCode::INTERNAL_SERVER_ERROR,
            "{failure}: {body}"
        );
        assert_eq!(count(&bmc.log(), "reset"), 1, "{failure}");
        assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
        assert_eq!(count(&bmc.log(), BOARD_CYCLE), cycles, "{failure}");
        bmc.stop().await;
    }
}

/// A reset the BMC answers with a server error is not a refusal: it may have
/// reached the host, so the next cycle request is not answered from the
/// earlier cycle. Here the backend has stopped, and the new cycle fails too.
#[tokio::test]
async fn a_reset_answered_with_a_server_error_ends_the_board_cycle_retry_window() {
    let mut bmc = Fixture::start(&["--board-power"]).await;
    let reset = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    bmc.bmc.callbacks.finish().await.unwrap();
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceOff"}))
        .await;
    assert_eq!(status, StatusCode::INTERNAL_SERVER_ERROR);
    assert_eq!(
        cycle().await.0,
        StatusCode::INTERNAL_SERVER_ERROR,
        "the earlier cycle's result is not reused"
    );
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1);
    bmc.stop.cancel();
    bmc.tasks.shutdown().await;
}

/// Starts a host BMC whose shim reports the host's power generation, in
/// `directory`, keeping its last cycle in `board-cycle.json` there.
async fn start_with_power_generation(directory: tempfile::TempDir) -> Fixture {
    let generation = directory.path().join("power-generation");
    if !generation.exists() {
        std::fs::write(&generation, "10\n").unwrap();
    }
    let record = directory.path().join("board-cycle.json");
    Fixture::start_in(
        directory,
        &[
            "--board-power",
            "--board-cycle-file",
            record.to_str().unwrap(),
        ],
    )
    .await
}

/// The host's power changes without this BMC: the vm daemon counts a
/// transition that no request to this BMC caused.
fn change_power_outside_the_bmc(bmc: &Fixture) {
    let generation = bmc.directory.path().join("power-generation");
    let current: i64 = std::fs::read_to_string(&generation)
        .unwrap()
        .trim()
        .parse()
        .unwrap();
    std::fs::write(generation, format!("{}\n", current + 2)).unwrap();
}

/// The BMC accepts no request when another party changes the host's power (a
/// `vm` command, another BMC, the guest powering itself off), so only the vm
/// daemon's power generation tells it that a finished cycle's result is stale.
#[tokio::test]
async fn a_power_change_outside_the_bmc_ends_the_board_cycle_retry_window() {
    let bmc = start_with_power_generation(tempfile::tempdir().unwrap()).await;
    let reset = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1, "a retry joins the cycle");
    change_power_outside_the_bmc(&bmc);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2, "a new cycle runs");
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(
        count(&bmc.log(), BOARD_CYCLE),
        2,
        "which has its own retries"
    );
    // A generation that cannot be read confirms nothing.
    let unreadable = bmc.directory.path().join("power-generation-fails");
    std::fs::write(&unreadable, "").unwrap();
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 3, "a new cycle runs");
    bmc.stop().await;
}

/// The same cycle request again after the BMC service restarted. The cycle is
/// answered from the one before the restart while the vm daemon reports the
/// generation that cycle ended at, and runs again once the host's power has
/// changed.
#[tokio::test]
async fn a_retry_after_a_bmc_restart_joins_the_board_cycle_at_an_unchanged_generation() {
    let bmc = start_with_power_generation(tempfile::tempdir().unwrap()).await;
    let reset = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let cycle = json!({"ResetType": "FullPowerCycle"});
    assert_eq!(
        bmc.request("POST", &reset, cycle.clone()).await.0,
        StatusCode::NO_CONTENT
    );
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1);

    let bmc = start_with_power_generation(bmc.stop().await).await;
    assert_eq!(
        bmc.request("POST", &reset, cycle.clone()).await.0,
        StatusCode::NO_CONTENT
    );
    assert_eq!(
        count(&bmc.log(), BOARD_CYCLE),
        1,
        "the retry joins the cycle that ran before the restart"
    );

    change_power_outside_the_bmc(&bmc);
    let bmc = start_with_power_generation(bmc.stop().await).await;
    assert_eq!(
        bmc.request("POST", &reset, cycle.clone()).await.0,
        StatusCode::NO_CONTENT
    );
    assert_eq!(
        count(&bmc.log(), BOARD_CYCLE),
        2,
        "the host's power changed while the BMC was down: a new cycle runs"
    );

    // A host power request the BMC accepted before the restart. The request
    // itself removes the kept cycle: the generation it advances is not what
    // this checks.
    let record = bmc.directory.path().join("board-cycle.json");
    assert!(record.exists(), "the cycle that just ran is kept");
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceRestart"}))
        .await;
    assert!(status.is_success(), "{status}");
    assert!(
        !record.exists(),
        "an accepted host power request removes the kept cycle"
    );
    let bmc = start_with_power_generation(bmc.stop().await).await;
    assert_eq!(
        bmc.request("POST", &reset, cycle).await.0,
        StatusCode::NO_CONTENT
    );
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 3);
    bmc.stop().await;
}

/// A shim or a vm daemon without the power generation: the cycle is remembered
/// as before, by the running service only, and a restart forgets it.
#[tokio::test]
async fn a_bmc_restart_forgets_a_board_cycle_that_ended_at_no_known_generation() {
    let directory = tempfile::tempdir().unwrap();
    let record = directory.path().join("board-cycle.json");
    let options = [
        "--board-power",
        "--board-cycle-file",
        record.to_str().unwrap(),
    ];
    let bmc = Fixture::start_in(directory, &options).await;
    let reset = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let cycle = json!({"ResetType": "FullPowerCycle"});
    for _ in 0..2 {
        assert_eq!(
            bmc.request("POST", &reset, cycle.clone()).await.0,
            StatusCode::NO_CONTENT
        );
    }
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1, "a retry joins as before");
    assert!(!record.exists(), "nothing is kept without a generation");
    assert_eq!(
        count(&bmc.log(), "power-generation"),
        1,
        "the generation is asked for once, before the cycle that ran: {:?}",
        bmc.log()
    );
    let bmc = Fixture::start_in(bmc.stop().await, &options).await;
    assert_eq!(
        bmc.request("POST", &reset, cycle).await.0,
        StatusCode::NO_CONTENT
    );
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2, "a new cycle runs");
    bmc.stop().await;
}

/// A cycle that ended after its request timed out carries the generation it
/// ended at as well: the backend reads the shim's report when it sees the
/// cycle end.
#[tokio::test]
async fn a_late_board_cycle_result_answers_only_at_the_generation_it_ended_at() {
    let bmc = start_with_power_generation(tempfile::tempdir().unwrap()).await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let hold = bmc.directory.path().join("hold-board");
    std::fs::write(&hold, "").unwrap();
    let outcome = bmc
        .bmc
        .callbacks
        .session()
        .await
        .unwrap()
        .board_cycle(Duration::from_millis(50), true)
        .await
        .unwrap();
    assert!(matches!(
        outcome,
        BoardCycleOutcome::AcknowledgementTimedOut
    ));
    std::fs::remove_file(&hold).unwrap();
    wait_for_late_board_cycle(&bmc, &system).await;
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(
        count(&bmc.log(), BOARD_CYCLE),
        1,
        "the late result answers the request and its retry"
    );
    assert!(
        bmc.directory.path().join("board-cycle.json").exists(),
        "the late cycle is kept with its generation"
    );
    change_power_outside_the_bmc(&bmc);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2, "a new cycle runs");
    bmc.stop().await;
}

/// The host's power changes after a timed-out cycle has ended and before the
/// first request that would be answered with its late result. That result is
/// stale like any other remembered cycle: the request runs a new cycle.
#[tokio::test]
async fn a_late_board_cycle_result_is_not_handed_out_after_a_power_change() {
    let bmc = start_with_power_generation(tempfile::tempdir().unwrap()).await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let hold = bmc.directory.path().join("hold-board");
    std::fs::write(&hold, "").unwrap();
    let outcome = bmc
        .bmc
        .callbacks
        .session()
        .await
        .unwrap()
        .board_cycle(Duration::from_millis(50), true)
        .await
        .unwrap();
    assert!(matches!(
        outcome,
        BoardCycleOutcome::AcknowledgementTimedOut
    ));
    std::fs::remove_file(&hold).unwrap();
    wait_for_late_board_cycle(&bmc, &system).await;
    change_power_outside_the_bmc(&bmc);
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(
        count(&bmc.log(), BOARD_CYCLE),
        2,
        "the late result is stale: the first request after it runs a new cycle"
    );
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2, "which its retry joins");
    bmc.stop().await;
}

/// The shim reads the generation after the board acknowledged the cycle. A
/// power-off that lands in between is in the generation the shim reports, so
/// that generation is not the cycle's: remembered with it, an immediate retry
/// would be answered from the cycle while the host is off. The report says
/// the host is not on, and such a cycle answers no later request.
#[tokio::test]
async fn a_cycle_whose_report_finds_the_host_off_answers_no_retry() {
    let bmc = start_with_power_generation(tempfile::tempdir().unwrap()).await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    let off = bmc.directory.path().join("off-after-board-cycle");
    std::fs::write(&off, "").unwrap();
    assert_eq!(
        cycle().await.0,
        StatusCode::NO_CONTENT,
        "the cycle itself completed"
    );
    assert!(
        !bmc.directory.path().join("board-cycle.json").exists(),
        "a cycle that left the host off by the time of its report is not kept"
    );
    // The stand-in's cycle leaves the domain state alone, where the device
    // starts the host: the next cycle's report finds the host on.
    let power_on = || std::fs::write(bmc.directory.path().join("power"), "running\n").unwrap();
    std::fs::remove_file(&off).unwrap();
    power_on();
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(
        count(&bmc.log(), BOARD_CYCLE),
        2,
        "the retry runs a new cycle: the host was off"
    );
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2, "which has its retries");

    // The same for a cycle that ended after its request timed out.
    std::fs::write(&off, "").unwrap();
    change_power_outside_the_bmc(&bmc);
    let hold = bmc.directory.path().join("hold-board");
    std::fs::write(&hold, "").unwrap();
    let outcome = bmc
        .bmc
        .callbacks
        .session()
        .await
        .unwrap()
        .board_cycle(Duration::from_millis(50), true)
        .await
        .unwrap();
    assert!(matches!(
        outcome,
        BoardCycleOutcome::AcknowledgementTimedOut
    ));
    std::fs::remove_file(&hold).unwrap();
    wait_for_late_board_cycle(&bmc, &system).await;
    std::fs::remove_file(&off).unwrap();
    power_on();
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 3);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(
        count(&bmc.log(), BOARD_CYCLE),
        4,
        "the late result is not handed out: the host was off at its report"
    );
    bmc.stop().await;
}

/// The kept cycle can be neither removed nor emptied: here its path is a
/// directory with a file in it, which fails for every user. A record left on
/// disk could answer a cycle request after a restart although the host's power
/// has changed, and nothing in memory outlives the restart to stop it. So the
/// BMC runs neither a cycle nor a host power request while that is so.
#[tokio::test]
async fn a_cycle_record_that_cannot_be_cleared_refuses_cycles_and_host_power_requests() {
    let directory = tempfile::tempdir().unwrap();
    std::fs::write(directory.path().join("power-generation"), "10\n").unwrap();
    let record = directory.path().join("board-cycle.json");
    std::fs::create_dir(&record).unwrap();
    std::fs::write(record.join("occupied"), "").unwrap();
    let bmc = Fixture::start_in(
        directory,
        &[
            "--board-power",
            "--board-cycle-file",
            record.to_str().unwrap(),
        ],
    )
    .await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    for kind in ["FullPowerCycle", "ForceRestart", "ForceOff"] {
        let (status, body) = bmc
            .request("POST", &reset, json!({"ResetType": kind}))
            .await;
        assert_eq!(status, StatusCode::INTERNAL_SERVER_ERROR, "{kind}: {body}");
        assert!(
            body["error"]["message"]
                .as_str()
                .is_some_and(|message| message.contains("can be neither removed")),
            "{kind}: {body}"
        );
    }
    let (status, body) = bmc
        .request("POST", "/ipmi", json!({"action": "chassis_power_reset"}))
        .await;
    assert_eq!(status, StatusCode::INTERNAL_SERVER_ERROR, "{body}");
    tokio::time::sleep(Duration::from_millis(200)).await;
    let changed_power: Vec<_> = bmc
        .log()
        .into_iter()
        .filter(|command| {
            [
                BOARD_CYCLE,
                "board-prepare-host-reset",
                "reset",
                "destroy",
                "start",
                "reboot",
                "shutdown",
            ]
            .contains(&command.as_str())
        })
        .collect();
    assert!(changed_power.is_empty(), "{changed_power:?}");
    // The request that changes nothing is still served.
    let (status, _) = bmc.request("GET", &system, json!({})).await;
    assert_eq!(status, StatusCode::OK);

    // Once the path can be cleared again, requests run as usual.
    std::fs::remove_dir_all(&record).unwrap();
    let (status, body) = bmc
        .request("POST", &reset, json!({"ResetType": "FullPowerCycle"}))
        .await;
    assert_eq!(status, StatusCode::NO_CONTENT, "{body}");
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1);
    assert!(record.is_file(), "the cycle is kept");
    bmc.stop().await;
}
