// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

//! Random orderings of board cycle requests and other host power requests,
//! checked against the backend's rule: a cycle request is answered with the
//! remembered cycle only while the backend has run no other host power command
//! since that cycle started.
//!
//! Each seed drives one BMC through a sequence of requests over HTTP. The shim
//! log tells what really ran, and in which order. After every step:
//!
//! - a cycle request that succeeded has a board cycle after the last host
//!   power command that had been sent to the shim when the request was made;
//! - the number of board cycles that ran is what the rule predicts, so no
//!   request is answered without a cycle it needs, and none runs a cycle it
//!   does not need;
//! - a cycle request fails only when the rule says so: it is the retry of a
//!   cycle that failed, or it failed itself.
//!
//! `VM_BMC_BOARD_ORDERING_SEEDS` (comma separated) and
//! `VM_BMC_BOARD_ORDERING_STEPS` replace the built-in seeds and length, to
//! reproduce a failure, which reports both and the steps it took.

use bmc_mock::libvirt::BOARD_CYCLE_RETRY_WINDOW;

use super::board::{BOARD_CYCLE, count};
use super::*;

const SEEDS: [u64; 16] = [1, 2, 3, 4, 5, 6, 7, 8, 13, 21, 34, 55, 89, 144, 233, 377];
const STEPS: usize = 60;

/// A linear congruential generator: reproducible and without a dependency.
struct Random(u64);

impl Random {
    fn below(&mut self, bound: u64) -> u64 {
        self.0 = self
            .0
            .wrapping_mul(6364136223846793005)
            .wrapping_add(1442695040888963407);
        (self.0 >> 33) % bound
    }

    fn chance(&mut self) -> bool {
        self.below(2) == 0
    }
}

/// What the backend's rule predicts, and what the shim stand-in does.
#[derive(Default)]
struct Model {
    /// The domain state the shim reports.
    on: bool,
    /// Host power commands the backend has run and counts.
    commands: u64,
    /// `commands` when the remembered cycle started, and whether that cycle
    /// succeeded.
    remembered: Option<(u64, bool)>,
    /// When the request that ran the remembered cycle was answered: no
    /// earlier than the cycle ended.
    answered: Option<std::time::Instant>,
    cycles: usize,
    /// Power commands in the shim log, counted or not.
    logged: BTreeMap<&'static str, usize>,
    inserted: bool,
}

impl Model {
    /// The remembered cycle's outcome, while a cycle request is its retry:
    /// nothing ran since it started.
    fn retried(&self) -> Option<bool> {
        self.remembered
            .filter(|(commands, _)| *commands == self.commands)
            .map(|(_, succeeded)| succeeded)
    }

    /// A cycle request, and whether it succeeds. A retry gets the remembered
    /// cycle's outcome. Otherwise `failure` decides: a request that fails
    /// before the board device is asked runs no cycle and leaves nothing
    /// behind, and a cycle that the device fails is remembered as failed.
    fn cycle_request(&mut self, failure: Option<&str>) -> bool {
        if let Some(succeeded) = self.retried() {
            return succeeded;
        }
        if failure == Some("define-fails") {
            return false;
        }
        self.cycles += 1;
        self.remembered = Some((self.commands, failure.is_none()));
        self.answered = Some(std::time::Instant::now());
        failure.is_none()
    }

    /// A cycle request that nothing makes fail.
    fn cycle(&mut self) -> bool {
        self.cycle_request(None)
    }

    /// The backend ran `command` and it took effect.
    fn command(&mut self, command: &'static str) {
        self.commands += 1;
        *self.logged.entry(command).or_default() += 1;
        match command {
            "destroy" => self.on = false,
            "start" => self.on = true,
            _ => {}
        }
    }

    /// The command a restart or a media boot sends in this power state.
    fn restart(&self) -> &'static str {
        if self.on { "reset" } else { "start" }
    }
}

fn is_power_command(command: &str) -> bool {
    matches!(command, "destroy" | "start" | "reset")
}

struct Run {
    bmc: Fixture,
    model: Model,
    random: Random,
    hpe: bool,
    system: String,
    /// Steps taken, for a failure report.
    steps: Vec<String>,
    /// A reset the BMC accepted may still wait in the backend.
    unsettled: bool,
    /// Log entries of power commands that are known not to have run.
    not_run: Vec<usize>,
}

type Outcome = Result<(), String>;

fn ensure(condition: bool, message: impl FnOnce() -> String) -> Outcome {
    if condition { Ok(()) } else { Err(message()) }
}

impl Run {
    fn control(&self, name: &str) -> std::path::PathBuf {
        self.bmc.directory.path().join(name)
    }

    fn reset_path(&self) -> String {
        format!("{}/Actions/ComputerSystem.Reset", self.system)
    }

    /// A cycle request: a Redfish `FullPowerCycle`, or on an HPE BMC
    /// sometimes iLO's `AuxCycle`.
    fn cycle_request(&mut self) -> (String, Value) {
        if self.hpe && self.random.chance() {
            (
                format!(
                    "{}/Actions/Oem/Hpe/HpeComputerSystemExt.SystemReset",
                    self.system
                ),
                json!({"ResetType": "AuxCycle"}),
            )
        } else {
            (self.reset_path(), json!({"ResetType": "FullPowerCycle"}))
        }
    }

    /// Waits until the backend has run everything it accepted so far.
    async fn settle(&mut self) {
        drop(self.bmc.bmc.callbacks.session().await.unwrap());
        self.unsettled = false;
    }

    async fn wait_for_count(&self, command: &str, expected: usize) -> Outcome {
        for _ in 0..1000 {
            if count(&self.bmc.log(), command) >= expected {
                return Ok(());
            }
            tokio::time::sleep(Duration::from_millis(5)).await;
        }
        Err(format!("{command} did not run {expected} times"))
    }

    /// Checks a cycle request that succeeded, made when the shim log had
    /// `sent` entries, and the number of board cycles so far.
    fn check_cycles(&self, sent: usize) -> Outcome {
        let log = self.bmc.log();
        self.check_cycle_count(&log)?;
        let last_power = log[..sent]
            .iter()
            .enumerate()
            .rev()
            .find(|(index, command)| is_power_command(command) && !self.not_run.contains(index))
            .map(|(index, _)| index);
        let last_cycle = log.iter().rposition(|command| command == BOARD_CYCLE);
        ensure(
            last_cycle.is_some_and(|cycle| last_power.is_none_or(|power| cycle > power)),
            || {
                format!(
                    "a cycle request succeeded without a board cycle after the last host power command: {log:?}"
                )
            },
        )
    }

    fn check_cycle_count(&self, log: &[String]) -> Outcome {
        ensure(count(log, BOARD_CYCLE) == self.model.cycles, || {
            format!(
                "{} board cycles ran, expected {}: {log:?}",
                count(log, BOARD_CYCLE),
                self.model.cycles
            )
        })
    }

    async fn cycle(&mut self) -> Outcome {
        self.failing_cycle(None).await
    }

    /// A cycle request while the shim control `failure`, if any, is set:
    /// `define-fails` fails the boot order the backend applies before it asks
    /// the board device, `board-full-power-cycle-fails` fails the cycle.
    async fn failing_cycle(&mut self, failure: Option<&str>) -> Outcome {
        if failure.is_some() {
            // Nothing else may meet the failing shim command.
            self.settle().await;
        }
        let (path, body) = self.cycle_request();
        let sent = self.bmc.log().len();
        let control = failure.map(|failure| self.control(failure));
        if let Some(control) = &control {
            std::fs::write(control, "").unwrap();
        }
        let (status, reply) = self.bmc.request("POST", &path, body).await;
        if let Some(control) = &control {
            std::fs::remove_file(control).unwrap();
        }
        if self.model.cycle_request(failure) {
            ensure(status == StatusCode::NO_CONTENT, || {
                format!("cycle: {status} {reply}")
            })?;
            self.check_cycles(sent)
        } else {
            ensure(status == StatusCode::INTERNAL_SERVER_ERROR, || {
                format!("failed cycle: {status} {reply}")
            })?;
            self.check_cycle_count(&self.bmc.log())
        }
    }

    /// A Redfish reset. bmc-mock refuses one that does not fit the power
    /// state, and accepts the others at once; the backend runs them later.
    async fn reset(&mut self, reset_type: &str) -> Outcome {
        self.settle().await;
        let command = match (reset_type, self.model.on) {
            ("ForceOff", true) => Some("destroy"),
            ("On", false) => Some("start"),
            ("ForceRestart", true) => Some("reset"),
            _ => None,
        };
        let (status, reply) = self
            .bmc
            .request("POST", &self.reset_path(), json!({"ResetType": reset_type}))
            .await;
        match command {
            Some(command) => {
                ensure(status.is_success(), || {
                    format!("{reset_type}: {status} {reply}")
                })?;
                self.model.command(command);
                self.unsettled = true;
            }
            None => ensure(status == StatusCode::BAD_REQUEST, || {
                format!("refused {reset_type}: {status} {reply}")
            })?,
        }
        Ok(())
    }

    async fn ipmi_restart(&mut self) -> Outcome {
        self.settle().await;
        let (status, reply) = self
            .bmc
            .request("POST", "/ipmi", json!({"action": "chassis_power_reset"}))
            .await;
        ensure(
            status == StatusCode::OK && reply["success"] == self.model.on,
            || format!("IPMI restart: {status} {reply}"),
        )?;
        if self.model.on {
            self.model.command("reset");
            self.unsettled = true;
        }
        Ok(())
    }

    fn media_boot_path(&self) -> String {
        format!(
            "{}/VirtualMedia/ConfigCd/Actions/Oem/VM.BootOnce",
            self.system
        )
    }

    async fn insert_media(&mut self) -> Outcome {
        let path = format!(
            "{}/VirtualMedia/ConfigCd/Actions/VirtualMedia.InsertMedia",
            self.system
        );
        let (status, reply) = self
            .bmc
            .request(
                "POST",
                &path,
                json!({"Image": IMAGE, "WriteProtected": true}),
            )
            .await;
        ensure(status == StatusCode::NO_CONTENT, || {
            format!("insert: {status} {reply}")
        })?;
        self.model.inserted = true;
        Ok(())
    }

    /// A `VM.BootOnce`: one that boots, a repeated one for a boot the shim
    /// already accepted, one whose start or reset the shim refuses, or one
    /// whose start or reset fails with an unknown outcome.
    async fn media_boot(&mut self, kind: &str) -> Outcome {
        self.settle().await;
        let command = self.model.restart();
        let selection = if kind == "repeated" {
            r#"{"attempt":{"media_id":"media-1","state":"started"}}"#
        } else {
            r#"{"pending":{"boot_device":"disk"}}"#
        };
        std::fs::write(self.control("selection"), selection).unwrap();
        let failure = match kind {
            "refused" => Some(self.control(&format!("{command}-fails"))),
            "uncertain" => Some(self.control(&format!("{command}-uncertain"))),
            _ => None,
        };
        if let Some(failure) = &failure {
            std::fs::write(failure, "").unwrap();
        }
        let (status, reply) = self
            .bmc
            .request(
                "POST",
                &self.media_boot_path(),
                json!({"Image": IMAGE, "MediaId": "media-1"}),
            )
            .await;
        if let Some(failure) = &failure {
            std::fs::remove_file(failure).unwrap();
        }
        if !self.model.inserted {
            return ensure(status == StatusCode::BAD_REQUEST, || {
                format!("media boot without a medium: {status} {reply}")
            });
        }
        match kind {
            "boots" => {
                ensure(status == StatusCode::OK, || {
                    format!("media boot: {status} {reply}")
                })?;
                self.model.command(command);
            }
            "repeated" => ensure(status == StatusCode::OK, || {
                format!("repeated media boot: {status} {reply}")
            })?,
            _ => {
                ensure(status == StatusCode::INTERNAL_SERVER_ERROR, || {
                    format!("{kind} media boot: {status} {reply}")
                })?;
                // Neither failure changes the domain state the shim reports.
                *self.model.logged.entry(command).or_default() += 1;
                if kind == "refused" {
                    let log = self.bmc.log();
                    self.not_run
                        .push(log.iter().rposition(|entry| entry == command).unwrap());
                } else {
                    self.model.commands += 1;
                }
            }
        }
        Ok(())
    }

    /// Holds a restart in the backend, requests one or two cycles that queue
    /// behind it, and lets the restart end. The cycle ran after the restart,
    /// so a repeated request is its retry. The restart is a media boot's or a
    /// Redfish reset's.
    async fn cycle_behind_a_held_restart(&mut self) -> Outcome {
        self.settle().await;
        let command = self.model.restart();
        let ran = self.model.logged.get(command).copied().unwrap_or(0);
        let media = self.model.inserted && self.random.chance();
        let twice = self.random.chance();
        self.steps.push(format!(
            "  held {command}, media boot: {media}, two cycle requests: {twice}"
        ));
        let hold = self.control(&format!("hold-{command}"));
        std::fs::write(&hold, "").unwrap();
        std::fs::write(
            self.control("selection"),
            r#"{"pending":{"boot_device":"disk"}}"#,
        )
        .unwrap();
        let (first, second) = (self.cycle_request(), self.cycle_request());
        let (media_path, reset_path) = (self.media_boot_path(), self.reset_path());
        let sent = {
            let bmc = &self.bmc;
            let restart = async {
                if media {
                    bmc.request(
                        "POST",
                        &media_path,
                        json!({"Image": IMAGE, "MediaId": "media-1"}),
                    )
                    .await
                } else {
                    let reset_type = if command == "reset" {
                        "ForceRestart"
                    } else {
                        "On"
                    };
                    bmc.request("POST", &reset_path, json!({"ResetType": reset_type}))
                        .await
                }
            };
            tokio::pin!(restart);
            // A Redfish reset is answered at once and a media boot when its
            // command has ended; either way the command now runs in the shim.
            let mut answered = None;
            let mut running = false;
            for _ in 0..1000 {
                if answered.is_none()
                    && let Ok(reply) =
                        tokio::time::timeout(Duration::from_millis(5), &mut restart).await
                {
                    answered = Some(reply);
                } else if answered.is_some() {
                    tokio::time::sleep(Duration::from_millis(5)).await;
                }
                if count(&bmc.log(), command) > ran {
                    running = true;
                    break;
                }
            }
            ensure(running, || format!("held {command} did not start"))?;
            ensure(media != answered.is_some(), || {
                format!("held {command}: answered early: {answered:?}")
            })?;
            let sent = bmc.log().len();
            let cycles = count(&bmc.log(), BOARD_CYCLE);
            let first = bmc.request("POST", &first.0, first.1);
            let second = async {
                if twice {
                    bmc.request("POST", &second.0, second.1).await
                } else {
                    std::future::pending().await
                }
            };
            tokio::pin!(first, second);
            for _ in 0..4 {
                ensure(
                    tokio::time::timeout(Duration::from_millis(10), &mut first)
                        .await
                        .is_err()
                        && tokio::time::timeout(Duration::from_millis(10), &mut second)
                            .await
                            .is_err(),
                    || "a cycle request did not wait for the held restart".to_owned(),
                )?;
            }
            ensure(count(&bmc.log(), BOARD_CYCLE) == cycles, || {
                "a board cycle ran during the held restart".to_owned()
            })?;
            std::fs::remove_file(&hold).unwrap();
            // The requests end only together: a media boot holds the backend
            // until its request is polled to the end.
            let (first, second, restart) = tokio::join!(
                first,
                async { if twice { Some(second.await) } else { None } },
                async {
                    match answered {
                        Some(reply) => reply,
                        None => restart.await,
                    }
                }
            );
            ensure(restart.0.is_success(), || {
                format!("held {command}: {} {}", restart.0, restart.1)
            })?;
            for reply in [Some(first), second].into_iter().flatten() {
                ensure(reply.0 == StatusCode::NO_CONTENT, || {
                    format!("queued cycle: {} {}", reply.0, reply.1)
                })?;
            }
            sent
        };
        self.model.command(command);
        self.model.cycle();
        self.check_cycles(sent)?;
        self.cycle().await
    }

    /// Holds a board cycle, has the BMC accept a host power request and
    /// perhaps a second cycle request meanwhile, and lets the cycle end. The
    /// cycle is not disturbed and the second request shares it. The backend
    /// runs the power request after the cycle, which then has no retries.
    async fn power_request_during_a_held_cycle(&mut self) -> Outcome {
        self.settle().await;
        if self.model.retried().is_some() {
            // A cycle request would be a retry and run nothing to hold.
            return self.cycle().await;
        }
        let request = match (self.model.on, self.random.below(3)) {
            (false, _) => "On",
            (true, 0) => "ForceOff",
            (true, 1) => "ForceRestart",
            (true, _) => "IPMI",
        };
        let command = match request {
            "On" => "start",
            "ForceOff" => "destroy",
            _ => "reset",
        };
        let twice = self.random.chance();
        self.steps.push(format!(
            "  {request} during the cycle, two cycle requests: {twice}"
        ));
        let hold = self.control("hold-board");
        std::fs::write(&hold, "").unwrap();
        let (first, second) = (self.cycle_request(), self.cycle_request());
        let reset_path = self.reset_path();
        let ran = count(&self.bmc.log(), command);
        let sent = {
            let bmc = &self.bmc;
            let sent = bmc.log().len();
            let cycles = count(&bmc.log(), BOARD_CYCLE);
            let first = bmc.request("POST", &first.0, first.1);
            tokio::pin!(first);
            let mut running = false;
            for _ in 0..1000 {
                ensure(
                    tokio::time::timeout(Duration::from_millis(5), &mut first)
                        .await
                        .is_err(),
                    || "the held cycle was answered".to_owned(),
                )?;
                if count(&bmc.log(), BOARD_CYCLE) > cycles {
                    running = true;
                    break;
                }
            }
            ensure(running, || "the held cycle did not start".to_owned())?;
            let power = async {
                if request == "IPMI" {
                    bmc.request("POST", "/ipmi", json!({"action": "chassis_power_reset"}))
                        .await
                } else {
                    bmc.request("POST", &reset_path, json!({"ResetType": request}))
                        .await
                }
            };
            let second = async {
                if twice {
                    bmc.request("POST", &second.0, second.1).await
                } else {
                    std::future::pending().await
                }
            };
            tokio::pin!(power, second);
            // bmc-mock answers a ForceOff or an IPMI restart at once. An On or a
            // ForceRestart first waits for the cycle, to prepare the board.
            let mut answered = None;
            for _ in 0..4 {
                if answered.is_none()
                    && let Ok(reply) =
                        tokio::time::timeout(Duration::from_millis(10), &mut power).await
                {
                    answered = Some(reply);
                }
                ensure(
                    tokio::time::timeout(Duration::from_millis(10), &mut second)
                        .await
                        .is_err(),
                    || "a second cycle request did not share the held cycle".to_owned(),
                )?;
            }
            ensure(
                answered.is_some() == matches!(request, "ForceOff" | "IPMI"),
                || format!("{request} during the cycle: {answered:?}"),
            )?;
            ensure(count(&bmc.log(), command) == ran, || {
                format!("{command} ran during the held cycle")
            })?;
            std::fs::remove_file(&hold).unwrap();
            let (first, second, power) = tokio::join!(
                first,
                async { if twice { Some(second.await) } else { None } },
                async {
                    match answered {
                        Some(reply) => reply,
                        None => power.await,
                    }
                }
            );
            ensure(
                power.0.is_success() && (request != "IPMI" || power.1["success"] == true),
                || format!("{request} during the cycle: {} {}", power.0, power.1),
            )?;
            for reply in [Some(first), second].into_iter().flatten() {
                ensure(reply.0 == StatusCode::NO_CONTENT, || {
                    format!("held cycle: {} {}", reply.0, reply.1)
                })?;
            }
            sent
        };
        self.model.cycle();
        self.check_cycles(sent)?;
        self.wait_for_count(command, ran + 1).await?;
        self.model.command(command);
        self.unsettled = true;
        Ok(())
    }

    /// The backend answers with the remembered cycle only for its retry
    /// window, which starts when the cycle ended. A step takes far less than
    /// `STEP_LIMIT`, so a remembered cycle that was answered less than the
    /// window minus that ago is inside the window for the whole step. Past
    /// that point the model cannot tell on which side of the window's end the
    /// backend will be: wait until the window is certainly over, and expect a
    /// new cycle from then on. Waiting changes no expectation, so it hides no
    /// failure; it only matters for runs much longer than the built-in one.
    async fn leave_the_retry_window(&mut self) {
        const STEP_LIMIT: Duration = Duration::from_secs(15);
        let Some(answered) = self
            .model
            .answered
            .filter(|_| self.model.retried().is_some())
        else {
            return;
        };
        if answered.elapsed() + STEP_LIMIT < BOARD_CYCLE_RETRY_WINDOW {
            return;
        }
        // The cycle ended no later than it was answered.
        let over = BOARD_CYCLE_RETRY_WINDOW + Duration::from_secs(1);
        tokio::time::sleep(over.saturating_sub(answered.elapsed())).await;
        self.steps
            .push("  (waited for the retry window to end)".to_owned());
        self.model.remembered = None;
    }

    async fn step(&mut self) -> Outcome {
        self.leave_the_retry_window().await;
        let step = match self.random.below(15) {
            0..=2 => "cycle",
            13 => "cycle, boot order fails",
            14 => "cycle, board device fails",
            3 => "ForceOff",
            4 => "On",
            5 => "ForceRestart",
            6 => "IPMI restart",
            7 if !self.model.inserted => "insert media",
            7 | 8 => {
                ["media boot", "repeated", "refused", "uncertain"][self.random.below(4) as usize]
            }
            9 | 10 => "cycle behind a held restart",
            _ => "power request during a held cycle",
        };
        self.steps.push(format!(
            "{step} (host {}, {} board cycles)",
            if self.model.on { "on" } else { "off" },
            self.model.cycles
        ));
        match step {
            "cycle" => self.cycle().await,
            "cycle, boot order fails" => self.failing_cycle(Some("define-fails")).await,
            "cycle, board device fails" => {
                self.failing_cycle(Some("board-full-power-cycle-fails"))
                    .await
            }
            "ForceOff" | "On" | "ForceRestart" => self.reset(step).await,
            "IPMI restart" => self.ipmi_restart().await,
            "insert media" => self.insert_media().await,
            "media boot" => self.media_boot("boots").await,
            "repeated" | "refused" | "uncertain" => self.media_boot(step).await,
            "cycle behind a held restart" => self.cycle_behind_a_held_restart().await,
            _ => self.power_request_during_a_held_cycle().await,
        }
    }

    /// Every power command the model expects is in the shim log, and no other.
    async fn finish(&mut self) -> Outcome {
        self.settle().await;
        let log = self.bmc.log();
        for command in ["destroy", "start", "reset"] {
            let expected = self.model.logged.get(command).copied().unwrap_or(0);
            ensure(count(&log, command) == expected, || {
                format!(
                    "{command} ran {} times, expected {expected}: {log:?}",
                    count(&log, command)
                )
            })?;
        }
        ensure(count(&log, BOARD_CYCLE) == self.model.cycles, || {
            format!("{} board cycles ran: {log:?}", count(&log, BOARD_CYCLE))
        })
    }
}

async fn run(seed: u64, steps: usize) {
    // Odd seeds use an HPE BMC, which also takes iLO's `AuxCycle`.
    let hpe = seed % 2 == 1;
    let profile = if hpe {
        "hpe_proliant_dl380a_gen11"
    } else {
        "dell_poweredge_r750"
    };
    let bmc = Fixture::start(&["--board-power", "--hardware-profile", profile]).await;
    let system = bmc.system().await;
    let mut run = Run {
        bmc,
        model: Model {
            on: true,
            ..Model::default()
        },
        random: Random(seed),
        hpe,
        system,
        steps: vec![],
        unsettled: false,
        not_run: vec![],
    };
    let mut outcome = Ok(());
    for _ in 0..steps {
        outcome = run.step().await;
        if outcome.is_err() {
            break;
        }
    }
    if outcome.is_ok() {
        outcome = run.finish().await;
    }
    if let Err(error) = outcome {
        panic!(
            "seed {seed} ({profile}): {error}\nsteps:\n{}\nrerun with VM_BMC_BOARD_ORDERING_SEEDS={seed} VM_BMC_BOARD_ORDERING_STEPS={steps}",
            run.steps.join("\n")
        );
    }
    run.bmc.stop().await;
}

#[tokio::test]
async fn random_orderings_follow_the_backends_power_command_order() {
    let seeds = match std::env::var("VM_BMC_BOARD_ORDERING_SEEDS") {
        Ok(seeds) => seeds
            .split(',')
            .map(|seed| seed.trim().parse().expect("seeds are numbers"))
            .collect(),
        Err(_) => SEEDS.to_vec(),
    };
    let steps = std::env::var("VM_BMC_BOARD_ORDERING_STEPS")
        .map_or(STEPS, |steps| steps.parse().expect("steps is a number"));
    let mut runs = JoinSet::new();
    for seed in seeds {
        runs.spawn(run(seed, steps));
    }
    while let Some(finished) = runs.join_next().await {
        if let Err(error) = finished {
            std::panic::resume_unwind(error.into_panic());
        }
    }
}
