// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

use std::net::SocketAddr;
use std::path::PathBuf;
use std::process::ExitCode;
use std::sync::Arc;
use std::time::Duration;

use clap::Parser;
use nvos_sim::control::{self, ControlError};
use nvos_sim::listeners::{self, ListenerError};
use nvos_sim::nmxc::{Controller, ControllerError};
use nvos_sim::nvos::accounts::Accounts;
use nvos_sim::nvos::{ControllerViews, Nvos, NvosError, Timing};
use nvos_sim::nvue;
use nvos_sim::site::{
    Inventory, InventoryError, Site, parse_chassis_serial, parse_inventory, read_inventory,
};
use nvos_sim::store::{Store, StoreError};
use tokio::sync::watch;
use uuid::Uuid;

/// Simulated NVOS for an NVLink switch tray.
#[derive(Debug, Parser)]
#[command(version)]
struct Args {
    /// Rack chassis serial number.
    #[arg(long, env = "NVSWITCH_CHASSIS_SERIAL", value_parser = parse_chassis_serial)]
    chassis_serial: String,
    /// The switch tray's serial number.
    #[arg(long, env = "NVSWITCH_SERIAL")]
    switch_serial: String,
    /// Rack slot of the tray.
    #[arg(long, env = "NVSWITCH_SLOT_NUMBER")]
    slot_number: u32,
    /// Index of the tray among the rack's switch trays.
    #[arg(long, env = "NVSWITCH_TRAY_INDEX")]
    tray_index: u32,
    /// Rack topology identifier.
    #[arg(long, env = "NVSWITCH_TOPOLOGY_ID", default_value_t = 0)]
    topology_id: u32,
    /// NVSwitch ASICs on the tray.
    #[arg(long, env = "NVSWITCH_ASICS", default_value_t = 2)]
    asics: u32,
    /// NVLink domain UUID; derived from the chassis serial when omitted.
    #[arg(long, env = "NVSWITCH_DOMAIN_UUID")]
    domain_uuid: Option<Uuid>,
    /// JSON file listing the compute trays and GPUs of the domain.
    #[arg(long, env = "NVSWITCH_INVENTORY", conflicts_with = "inventory_json")]
    inventory: Option<PathBuf>,
    /// The same inventory as inline JSON, as a stack's guest environment
    /// carries it.
    #[arg(long, env = "NVSWITCH_INVENTORY_JSON")]
    inventory_json: Option<String>,
    /// The admin password a factory-fresh switch starts with.
    #[arg(long, env = "NVOS_ADMIN_PASSWORD", default_value = "admin")]
    admin_password: String,
    /// Whether the factory admin password must be changed at first login.
    #[arg(long, env = "NVOS_ADMIN_PASSWORD_EXPIRED", default_value_t = false)]
    admin_password_expired: bool,
    /// Directory holding the switch's durable state.
    #[arg(long, env = "NVOS_SIM_STATE_DIR", default_value = "/var/lib/nvos-sim")]
    state_dir: PathBuf,
    /// NVUE listen address.
    #[arg(long, env = "NVOS_SIM_NVUE_LISTEN", default_value = "0.0.0.0:443")]
    nvue_listen: SocketAddr,
    /// NMX-C listen address.
    #[arg(long, env = "NVOS_SIM_NMXC_LISTEN", default_value = "0.0.0.0:9370")]
    nmxc_listen: SocketAddr,
    /// Operator socket on which NMX-C serves `nmxc` on the switch.
    #[arg(long, env = "NVOS_SIM_NMXC_SOCKET", default_value = nvos_sim::nmxc_client::DEFAULT_SOCKET)]
    nmxc_socket: PathBuf,
    /// Control socket for `nv` and logins.
    #[arg(long, env = "NVOS_SIM_CONTROL_SOCKET", default_value = control::DEFAULT_SOCKET)]
    control_socket: PathBuf,
    /// Keep the system password database in step with NVOS accounts, so
    /// SSH password logins use NVOS passwords.
    #[arg(long, env = "NVOS_SIM_SYNC_SYSTEM_ACCOUNTS", default_value_t = false)]
    sync_system_accounts: bool,
    /// Milliseconds NVOS takes to commit a revision or finish an action.
    #[arg(long, env = "NVOS_SIM_DELAY_MS", default_value_t = 300)]
    delay_ms: u64,
}

#[derive(Debug, thiserror::Error)]
enum StartError {
    #[error(transparent)]
    Inventory(#[from] InventoryError),
    #[error(transparent)]
    Store(#[from] StoreError),
    #[error(transparent)]
    Controller(#[from] ControllerError),
    #[error(transparent)]
    Nvos(#[from] NvosError),
    #[error(transparent)]
    Listener(#[from] ListenerError),
    #[error(transparent)]
    Control(#[from] ControlError),
    #[error("{0} listener task failed\n  system error: {1}")]
    Task(&'static str, String),
    #[error("{0} listener stopped unexpectedly")]
    Stopped(&'static str),
}

fn main() -> ExitCode {
    let socket = std::env::var_os("NVOS_SIM_CONTROL_SOCKET")
        .map_or_else(|| PathBuf::from(control::DEFAULT_SOCKET), PathBuf::from);
    let program = std::env::args_os().next().and_then(|argument| {
        std::path::Path::new(&argument)
            .file_name()
            .map(|name| name.to_string_lossy().into_owned())
    });
    match program.as_deref() {
        Some("nv") => nv(&socket),
        Some("nmxc") => nmxc(),
        Some("nvos-login") => {
            let user = std::env::var("USER").unwrap_or_default();
            let command = std::env::var("SSH_ORIGINAL_COMMAND").ok();
            nvos_sim::login::run(&socket, &user, command.as_deref())
        }
        _ => daemon(),
    }
}

/// `nv`: runs the command in the daemon and relays what it printed.
fn nv(socket: &std::path::Path) -> ExitCode {
    let arguments = std::env::args().skip(1).collect();
    match control::call(socket, &control::Request::Nv { arguments }) {
        Ok(control::Response::Nv { outcome }) => {
            print!("{}", outcome.stdout);
            eprint!("{}", outcome.stderr);
            ExitCode::from(u8::try_from(outcome.exit_code).unwrap_or(1))
        }
        Ok(other) => {
            eprintln!("Error: unexpected NVOS response: {other:?}");
            ExitCode::FAILURE
        }
        Err(error) => {
            eprintln!("Error: {error}");
            ExitCode::FAILURE
        }
    }
}

/// `nmxc`: partitions through the local NMX controller's gRPC API.
#[tokio::main(flavor = "current_thread")]
async fn nmxc() -> ExitCode {
    let endpoint = std::env::var("NMXC_ENDPOINT")
        .unwrap_or_else(|_| format!("unix:{}", nvos_sim::nmxc_client::DEFAULT_SOCKET));
    let arguments: Vec<String> = std::env::args().skip(1).collect();
    let outcome = nvos_sim::nmxc_client::run(&endpoint, &arguments).await;
    print!("{}", outcome.stdout);
    eprint!("{}", outcome.stderr);
    ExitCode::from(outcome.exit_code)
}

#[tokio::main]
async fn daemon() -> ExitCode {
    tracing_subscriber::fmt()
        .with_env_filter(
            tracing_subscriber::EnvFilter::try_from_default_env()
                .unwrap_or_else(|_| tracing_subscriber::EnvFilter::new("info")),
        )
        .with_writer(std::io::stderr)
        .init();
    match run(Args::parse()).await {
        Ok(()) => ExitCode::SUCCESS,
        Err(error) => {
            eprintln!("nvos-sim: {error}");
            ExitCode::FAILURE
        }
    }
}

async fn run(args: Args) -> Result<(), StartError> {
    let inventory = match (&args.inventory, &args.inventory_json) {
        (Some(path), _) => read_inventory(path)?,
        (None, Some(json)) => {
            parse_inventory(std::path::Path::new("NVSWITCH_INVENTORY_JSON"), json)?
        }
        (None, None) => Inventory::default(),
    };
    let site = Site {
        domain_uuid: args
            .domain_uuid
            .unwrap_or_else(|| Site::default_domain_uuid(&args.chassis_serial)),
        chassis_serial: args.chassis_serial,
        switch_serial: args.switch_serial,
        slot_number: args.slot_number,
        tray_index: args.tray_index,
        topology_id: args.topology_id,
        asics: args.asics,
        compute_nodes: inventory.compute_nodes,
        gpu_links: inventory.gpu_links,
    };
    let store = Arc::new(Store::open(&args.state_dir)?);
    let controller = Arc::new(Controller::start(&site, Arc::clone(&store)).await?);
    let delay = Duration::from_millis(args.delay_ms);
    let nvos = Nvos::boot(
        site.clone(),
        store,
        Accounts::with_admin(&args.admin_password, args.admin_password_expired),
        ControllerViews {
            static_config: controller.static_config(),
            partitions: controller.partitions(),
        },
        Timing {
            apply: delay,
            action: delay,
        },
    )?;
    tracing::info!(
        chassis_serial = %site.chassis_serial,
        tray_index = site.tray_index,
        domain_uuid = %site.domain_uuid,
        nvue = %args.nvue_listen,
        nmxc = %args.nmxc_listen,
        "nvos-sim starting"
    );

    let control_listener = control::bind(&args.control_socket)?;
    tokio::spawn(control::serve(control_listener, Arc::clone(&nvos)));
    tokio::spawn(nvos_sim::datapath::run(
        site.gpu_links.clone(),
        controller.partitions(),
    ));
    tokio::spawn(nvos_sim::fabric::run(
        site.gpu_links.clone(),
        site.domain_uuid,
        controller.partitions(),
    ));
    if args.sync_system_accounts {
        tokio::spawn(nvos_sim::system_accounts::sync(nvos.accounts()));
    }

    let (stop, stopping) = watch::channel(false);
    let mut nvue_stopping = stopping.clone();
    let nvue_listener = listeners::bind_nvue(args.nvue_listen)?;
    let mut nvue = tokio::spawn(listeners::serve_nvue(
        nvue_listener,
        nvue::router(Arc::clone(&nvos)),
        nvos.nvue_tls(),
        async move {
            // An error means the sender is gone, which also means stop.
            if let Err(error) = nvue_stopping.wait_for(|stop| *stop).await {
                tracing::debug!(%error, "NVUE stop signal closed");
            }
        },
    ));
    let mut nmxc_local = tokio::spawn(listeners::serve_nmxc_local(
        listeners::bind_nmxc_local(&args.nmxc_socket)?,
        Arc::clone(&controller),
        stopping.clone(),
    ));
    let mut nmxc = tokio::spawn(listeners::serve_nmxc(
        args.nmxc_listen,
        controller,
        nvos.nmxc_exposure(),
        stopping,
    ));
    let early = tokio::select! {
        () = shutdown_signal() => None,
        result = &mut nvue => Some(("NVUE", result)),
        result = &mut nmxc => Some(("NMX-C", result)),
        result = &mut nmxc_local => Some(("NMX-C operator socket", result)),
    };
    stop.send_replace(true);
    if let Some((listener, result)) = early {
        result.map_err(|error| StartError::Task(listener, error.to_string()))??;
        return Err(StartError::Stopped(listener));
    }
    nvue.await
        .map_err(|error| StartError::Task("NVUE", error.to_string()))??;
    nmxc.await
        .map_err(|error| StartError::Task("NMX-C", error.to_string()))??;
    nmxc_local
        .await
        .map_err(|error| StartError::Task("NMX-C operator socket", error.to_string()))??;
    Ok(())
}

/// Completes on SIGTERM or SIGINT. A signal that cannot be watched is logged
/// and the other still stops the server.
async fn shutdown_signal() {
    use tokio::signal::unix::{SignalKind, signal};

    let wait = |kind: SignalKind, name: &'static str| async move {
        match signal(kind) {
            Ok(mut stream) => {
                stream.recv().await;
            }
            Err(error) => {
                tracing::warn!(%error, signal = name, "cannot watch for signal");
                std::future::pending::<()>().await;
            }
        }
    };
    tokio::select! {
        () = wait(SignalKind::terminate(), "SIGTERM") => {}
        () = wait(SignalKind::interrupt(), "SIGINT") => {}
    }
}
