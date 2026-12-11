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
        .board_cycle(Duration::from_millis(50))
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

pub(super) const BOARD_CYCLE: &str = "board-full-power-cycle";

pub(super) fn count(log: &[String], command: &str) -> usize {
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
/// runs nothing. This is deliberate, for clients that repeat a request whose
/// reply they lost; OpenBMC runs a second cycle for a repeated request. Once the BMC has accepted another host power request, the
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
/// runs it after the cycle. Honouring both requests in this order is
/// deliberate; OpenBMC drops a power request made during a forced cycle. The cycle is not disturbed and requests that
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
        .board_cycle(Duration::from_millis(50))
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
        .board_cycle(Duration::from_millis(50))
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
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    // The guest shuts the host down after the cycle. The host is off, so the
    // backend refuses a restart.
    std::fs::write(bmc.directory.path().join("power"), "shut off\n").unwrap();
    tokio::time::timeout(Duration::from_secs(12), async {
        while bmc.request("GET", &system, json!({})).await.1["PowerState"] != "Off" {
            drop(bmc.bmc.callbacks.session().await.unwrap());
        }
    })
    .await
    .unwrap();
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

/// The backend decides whether a cycle request is a retry from the order in
/// which it ran its power commands. A media boot's reset that it ran before a
/// cycle, although the reset ended after the cycle was requested, does not end
/// that cycle's retries.
#[tokio::test]
async fn a_power_command_run_before_a_queued_board_cycle_leaves_its_retries() {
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
    let hold = bmc.directory.path().join("hold-reset");
    std::fs::write(&hold, "").unwrap();
    let boot_path = format!("{drive}/Actions/Oem/VM.BootOnce");
    let boot = bmc.request(
        "POST",
        &boot_path,
        json!({"Image": IMAGE, "MediaId": "media-1"}),
    );
    let queued = async {
        bmc.wait_for_command(0, &["reset"]).await;
        let queued = cycle();
        tokio::pin!(queued);
        assert!(
            tokio::time::timeout(Duration::from_millis(200), &mut queued)
                .await
                .is_err(),
            "the cycle waits for the reset"
        );
        assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1);
        std::fs::remove_file(&hold).unwrap();
        queued.await
    };
    let (boot, queued) = tokio::join!(boot, queued);
    assert_eq!(boot.0, StatusCode::OK, "{}", boot.1);
    assert_eq!(queued.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2, "a retry joins");
    bmc.stop().await;
}

/// The same for a Redfish reset that the backend still runs when the cycle is
/// requested.
#[tokio::test]
async fn a_reset_run_before_a_queued_board_cycle_leaves_its_retries() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let reset = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    let hold = bmc.directory.path().join("hold-reset");
    std::fs::write(&hold, "").unwrap();
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceRestart"}))
        .await;
    assert!(status.is_success(), "{status}");
    bmc.wait_for_command(0, &["reset"]).await;
    let queued = async {
        let queued = cycle();
        tokio::pin!(queued);
        assert!(
            tokio::time::timeout(Duration::from_millis(200), &mut queued)
                .await
                .is_err(),
            "the cycle waits for the reset"
        );
        std::fs::remove_file(&hold).unwrap();
        queued.await
    };
    assert_eq!(queued.await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2, "a retry joins");
    bmc.stop().await;
}

/// A restart that the BMC accepts while a cycle runs is run by the backend
/// after the cycle, however early it was accepted: the cycle then has no
/// retries. Here it comes through bmc-mock's IPMI stand-in.
#[tokio::test]
async fn an_ipmi_restart_run_after_a_board_cycle_ends_its_retries() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let reset = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    let hold = bmc.directory.path().join("hold-board");
    std::fs::write(&hold, "").unwrap();
    let during = async {
        bmc.wait_for_command(0, &[BOARD_CYCLE]).await;
        let (status, body) = bmc
            .request("POST", "/ipmi", json!({"action": "chassis_power_reset"}))
            .await;
        assert_eq!((status, &body["success"]), (StatusCode::OK, &json!(true)));
        assert_eq!(count(&bmc.log(), "reset"), 0);
        let session = bmc.bmc.callbacks.session();
        tokio::pin!(session);
        assert!(
            tokio::time::timeout(Duration::from_millis(100), &mut session)
                .await
                .is_err(),
            "the backend is busy with the cycle"
        );
        std::fs::remove_file(&hold).unwrap();
    };
    let (first, ()) = tokio::join!(cycle(), during);
    assert_eq!(first.0, StatusCode::NO_CONTENT);
    bmc.wait_for_command(0, &["reset"]).await;
    let mut session = bmc.bmc.callbacks.session().await.unwrap();
    assert!(!session.board_cycle_remembered().await.unwrap());
    drop(session);
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    let mut session = bmc.bmc.callbacks.session().await.unwrap();
    assert!(session.board_cycle_remembered().await.unwrap());
    drop(session);
    bmc.stop().await;
}

/// A cycle request that fails before the board device is asked to cycle ran no
/// cycle. Nothing answers the next request with that failure: it reaches the
/// device.
#[tokio::test]
async fn a_board_cycle_request_that_failed_before_the_cycle_is_tried_again() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let reset = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    // The backend applies the boot order before it asks the device.
    let boot_order = bmc.directory.path().join("define-fails");
    std::fs::write(&boot_order, "").unwrap();
    assert_eq!(cycle().await.0, StatusCode::INTERNAL_SERVER_ERROR);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 0);
    std::fs::remove_file(&boot_order).unwrap();
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceRestart"}))
        .await;
    assert!(status.is_success(), "{status}");
    bmc.wait_for_command(0, &["reset"]).await;
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1);

    // The same without a host power request in between.
    std::fs::write(&boot_order, "").unwrap();
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceRestart"}))
        .await;
    assert!(status.is_success(), "{status}");
    assert_eq!(cycle().await.0, StatusCode::INTERNAL_SERVER_ERROR);
    std::fs::remove_file(&boot_order).unwrap();
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    bmc.stop().await;
}

/// A cycle that the board device fails is a cycle that ended: the backend
/// remembers it and answers its retries with the failure, until it runs
/// another host power command.
#[tokio::test]
async fn a_failed_board_cycle_answers_its_retries_until_another_power_command() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let reset = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    let fails = bmc.directory.path().join("board-full-power-cycle-fails");
    std::fs::write(&fails, "").unwrap();
    assert_eq!(cycle().await.0, StatusCode::INTERNAL_SERVER_ERROR);
    std::fs::remove_file(&fails).unwrap();
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1);
    assert_eq!(cycle().await.0, StatusCode::INTERNAL_SERVER_ERROR);
    assert_eq!(
        count(&bmc.log(), BOARD_CYCLE),
        1,
        "a retry gets the failure"
    );
    let mut session = bmc.bmc.callbacks.session().await.unwrap();
    assert!(session.board_cycle_remembered().await.unwrap());
    drop(session);
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceOff"}))
        .await;
    assert!(status.is_success(), "{status}");
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    bmc.stop().await;
}

/// The backend runs one power command at a time, so a forced request waits for
/// a graceful one that does not return and runs after it. This is the BMC's
/// current behaviour, recorded here on purpose; OpenBMC lets the forced request
/// pre-empt the graceful one.
#[tokio::test]
async fn a_forced_reset_waits_for_a_graceful_one_that_does_not_return() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let reset = format!("{}/Actions/ComputerSystem.Reset", bmc.system().await);
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    let hold = bmc.directory.path().join("hold-shutdown");
    std::fs::write(&hold, "").unwrap();
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "GracefulShutdown"}))
        .await;
    assert!(status.is_success(), "{status}");
    bmc.wait_for_command(0, &["shutdown"]).await;
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceOff"}))
        .await;
    assert!(status.is_success(), "{status}");
    tokio::time::sleep(Duration::from_millis(100)).await;
    assert_eq!(count(&bmc.log(), "destroy"), 0, "the power-off waits");
    std::fs::remove_file(&hold).unwrap();
    bmc.wait_for_command(0, &["destroy"]).await;
    // Both are host power commands: the cycle has no retries any more.
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 2);
    bmc.stop().await;
}

/// The backend counts the power commands it runs itself. A host that powers
/// off with no request to the BMC, as when the guest shuts down, runs none:
/// the remembered cycle still answers a cycle request although the host is
/// off behind it. This is the known limit of counting in the BMC. A count kept
/// by the VM daemon, which sees every power change of the domain, is meant to
/// close it, and this test's expectation then changes.
#[tokio::test]
async fn a_host_that_powers_off_by_itself_leaves_a_board_cycles_retries() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let cycle = || bmc.request("POST", &reset, json!({"ResetType": "FullPowerCycle"}));
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    std::fs::write(bmc.directory.path().join("power"), "shut off\n").unwrap();
    tokio::time::timeout(Duration::from_secs(12), async {
        while bmc.request("GET", &system, json!({})).await.1["PowerState"] != "Off" {
            drop(bmc.bmc.callbacks.session().await.unwrap());
        }
    })
    .await
    .unwrap();
    assert_eq!(cycle().await.0, StatusCode::NO_CONTENT);
    assert_eq!(count(&bmc.log(), BOARD_CYCLE), 1, "a retry joins");
    bmc.stop().await;
}

/// A board cycle starts the host: after one from a host that was off, the BMC
/// reports it on and takes a restart.
#[tokio::test]
async fn a_board_cycle_leaves_the_host_on() {
    let bmc = Fixture::start(&["--board-power"]).await;
    let system = bmc.system().await;
    let reset = format!("{system}/Actions/ComputerSystem.Reset");
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceOff"}))
        .await;
    assert!(status.is_success(), "{status}");
    bmc.wait_for_command(0, &["destroy"]).await;
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "FullPowerCycle"}))
        .await;
    assert_eq!(status, StatusCode::NO_CONTENT);
    let (_, state) = bmc.request("GET", &system, json!({})).await;
    assert_eq!(state["PowerState"], "On");
    let (status, _) = bmc
        .request("POST", &reset, json!({"ResetType": "ForceRestart"}))
        .await;
    assert!(status.is_success(), "{status}");
    bmc.stop().await;
}
