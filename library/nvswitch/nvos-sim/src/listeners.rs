// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! The network listeners, following what NVOS publishes.
//!
//! NVUE always listens; its certificate and client-certificate requirement
//! change when the configuration binding them is applied. NMX-C listens only
//! while the cluster and the controller's manager are enabled, with the
//! transport security the manager's encryption selects.

use std::net::SocketAddr;
use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};
use std::sync::Arc;

use axum_server::tls_rustls::RustlsConfig;
use libnmxc::nmxc_model::nmx_controller_server::NmxControllerServer;
use rustls::RootCertStore;
use rustls::pki_types::pem::PemObject;
use rustls::pki_types::{CertificateDer, PrivateKeyDer};
use rustls::server::WebPkiClientVerifier;
use tokio::net::{TcpListener, UnixListener};
use tokio::sync::watch;
use tokio_stream::wrappers::{TcpListenerStream, UnixListenerStream};
use tonic::transport::{Certificate, Identity, ServerTlsConfig};

use crate::nmxc::Controller;
use crate::nvos::{GrpcSecurity, NmxcExposure, NvueTls};

/// A failure to serve a listener.
#[derive(Debug, thiserror::Error)]
pub enum ListenerError {
    #[error("cannot listen\n  listen address: {address}\n  system error: {source}")]
    Bind {
        address: SocketAddr,
        #[source]
        source: std::io::Error,
    },
    #[error("cannot listen\n  socket path: {path}\n  system error: {source}")]
    BindLocal {
        path: PathBuf,
        #[source]
        source: std::io::Error,
    },
    #[error("NVUE TLS identity is not usable\n  system error: {0}")]
    Tls(String),
    #[error("NVUE server stopped\n  system error: {0}")]
    Nvue(#[source] std::io::Error),
    #[error("NMX-C server stopped\n  system error: {0}")]
    Nmxc(#[from] tonic::transport::Error),
}

/// Builds the rustls configuration NVUE serves.
pub fn nvue_server_config(tls: &NvueTls) -> Result<rustls::ServerConfig, ListenerError> {
    let chain = certificates(&tls.chain_pem)?;
    let key = PrivateKeyDer::from_pem_slice(tls.key_pem.as_bytes())
        .map_err(|error| ListenerError::Tls(format!("private key: {error}")))?;
    let provider = Arc::new(rustls::crypto::aws_lc_rs::default_provider());
    let builder = rustls::ServerConfig::builder_with_provider(Arc::clone(&provider))
        .with_safe_default_protocol_versions()
        .map_err(|error| ListenerError::Tls(error.to_string()))?;
    let builder = match &tls.client_ca_pem {
        None => builder.with_no_client_auth(),
        Some(ca_pem) => {
            let mut roots = RootCertStore::empty();
            for certificate in certificates(ca_pem)? {
                roots
                    .add(certificate)
                    .map_err(|error| ListenerError::Tls(format!("client CA: {error}")))?;
            }
            let verifier = WebPkiClientVerifier::builder_with_provider(Arc::new(roots), provider)
                .build()
                .map_err(|error| ListenerError::Tls(format!("client CA: {error}")))?;
            builder.with_client_cert_verifier(verifier)
        }
    };
    let mut config = builder
        .with_single_cert(chain, key)
        .map_err(|error| ListenerError::Tls(error.to_string()))?;
    config.alpn_protocols = vec![b"h2".to_vec(), b"http/1.1".to_vec()];
    Ok(config)
}

fn certificates(pem: &str) -> Result<Vec<CertificateDer<'static>>, ListenerError> {
    let certificates = CertificateDer::pem_slice_iter(pem.as_bytes())
        .collect::<Result<Vec<_>, _>>()
        .map_err(|error| ListenerError::Tls(format!("certificate: {error}")))?;
    if certificates.is_empty() {
        return Err(ListenerError::Tls("no certificate in PEM".into()));
    }
    Ok(certificates)
}

/// Binds the NVUE listener.
pub fn bind_nvue(address: SocketAddr) -> Result<std::net::TcpListener, ListenerError> {
    std::net::TcpListener::bind(address).map_err(|source| ListenerError::Bind { address, source })
}

/// Serves NVUE on `listener` until `shutdown` completes, reloading the TLS
/// identity whenever `tls` changes.
pub async fn serve_nvue(
    listener: std::net::TcpListener,
    router: axum::Router,
    mut tls: watch::Receiver<NvueTls>,
    shutdown: impl std::future::Future<Output = ()> + Send + 'static,
) -> Result<(), ListenerError> {
    let address = listener.local_addr().map_err(ListenerError::Nvue)?;
    // The async server registers the socket with tokio, which requires it
    // to be non-blocking.
    listener
        .set_nonblocking(true)
        .map_err(|source| ListenerError::Bind { address, source })?;
    let initial = nvue_server_config(&tls.borrow_and_update())?;
    let config = RustlsConfig::from_config(Arc::new(initial));
    let reloaded = config.clone();
    tokio::spawn(async move {
        while tls.changed().await.is_ok() {
            let next = tls.borrow_and_update().clone();
            match nvue_server_config(&next) {
                Ok(server_config) => {
                    reloaded.reload_from_config(Arc::new(server_config));
                    tracing::info!(
                        client_certificates = next.client_ca_pem.is_some(),
                        "NVUE TLS identity reloaded"
                    );
                }
                Err(error) => {
                    tracing::warn!(%error, "NVUE keeps its previous TLS identity");
                }
            }
        }
    });
    let handle = axum_server::Handle::new();
    let stopping = handle.clone();
    tokio::spawn(async move {
        shutdown.await;
        stopping.graceful_shutdown(Some(std::time::Duration::from_secs(5)));
    });
    axum_server::from_tcp_rustls(listener, config)
        .map_err(|source| ListenerError::Bind { address, source })?
        .handle(handle)
        .serve(router.into_make_service())
        .await
        .map_err(ListenerError::Nvue)
}

/// Selects aws-lc as rustls's process-wide provider unless one is set.
///
/// The workspace enables both of rustls's providers, so components that ask
/// rustls for the process default, such as tonic's TLS acceptor, cannot pick
/// one by themselves.
pub fn ensure_crypto_provider() {
    if rustls::crypto::CryptoProvider::get_default().is_none()
        && let Err(installed) = rustls::crypto::aws_lc_rs::default_provider().install_default()
    {
        // Another thread installed a provider first; that one is used.
        tracing::debug!(provider = ?installed.signature_verification_algorithms, "rustls provider already installed");
    }
}

/// Serves NMX-C on `address` as `exposure` directs: closed, plaintext, TLS
/// or mutual TLS. Returns when `shutdown` completes.
pub async fn serve_nmxc(
    address: SocketAddr,
    controller: Arc<Controller>,
    mut exposure: watch::Receiver<NmxcExposure>,
    mut shutdown: watch::Receiver<bool>,
) -> Result<(), ListenerError> {
    ensure_crypto_provider();
    loop {
        let current = exposure.borrow_and_update().clone();
        let NmxcExposure::Open { serving, security } = current else {
            tracing::info!("NMX-C port closed");
            tokio::select! {
                changed = exposure.changed() => if changed.is_err() { return Ok(()) },
                _ = shutdown.changed() => return Ok(()),
            }
            continue;
        };
        let listener = TcpListener::bind(address)
            .await
            .map_err(|source| ListenerError::Bind { address, source })?;
        tracing::info!(
            serving,
            security = security_name(&security),
            "NMX-C port open"
        );
        let mut builder = tonic::transport::Server::builder();
        builder = match &security {
            GrpcSecurity::Plaintext => builder,
            GrpcSecurity::Tls { chain_pem, key_pem } => builder.tls_config(
                ServerTlsConfig::new().identity(Identity::from_pem(chain_pem, key_pem)),
            )?,
            GrpcSecurity::Mtls {
                chain_pem,
                key_pem,
                client_ca_pem,
            } => builder.tls_config(
                ServerTlsConfig::new()
                    .identity(Identity::from_pem(chain_pem, key_pem))
                    .client_ca_root(Certificate::from_pem(client_ca_pem)),
            )?,
        };
        let service = NmxControllerServer::from_arc(Arc::clone(&controller));
        let gate = move |request: tonic::Request<()>| {
            if serving {
                Ok(request)
            } else {
                Err(tonic::Status::unavailable(
                    "NMX-C controller application is not running",
                ))
            }
        };
        let mut changed = exposure.clone();
        let mut stopping = shutdown.clone();
        let stop = async move {
            tokio::select! {
                _ = changed.changed() => {}
                _ = stopping.changed() => {}
            }
        };
        builder
            .add_service(tonic::service::interceptor::InterceptedService::new(
                service, gate,
            ))
            .serve_with_incoming_shutdown(TcpListenerStream::new(listener), stop)
            .await?;
        if *shutdown.borrow() {
            return Ok(());
        }
    }
}

/// Binds the operator socket on which NMX-C serves `nmxc` on the switch
/// itself. Only root may connect.
pub fn bind_nmxc_local(path: &Path) -> Result<UnixListener, ListenerError> {
    let bind = |source| ListenerError::BindLocal {
        path: path.to_path_buf(),
        source,
    };
    if let Some(parent) = path.parent() {
        std::fs::create_dir_all(parent).map_err(bind)?;
    }
    match std::fs::remove_file(path) {
        Ok(()) => {}
        Err(error) if error.kind() == std::io::ErrorKind::NotFound => {}
        Err(source) => return Err(bind(source)),
    }
    let listener = UnixListener::bind(path).map_err(bind)?;
    std::fs::set_permissions(path, std::fs::Permissions::from_mode(0o600)).map_err(bind)?;
    Ok(listener)
}

/// Serves NMX-C to operators on the switch over `listener`, in plaintext and
/// whatever the network exposure: fabric managers secure the network port,
/// while `nmxc` keeps working on the switch. Returns when `shutdown` completes.
pub async fn serve_nmxc_local(
    listener: UnixListener,
    controller: Arc<Controller>,
    mut shutdown: watch::Receiver<bool>,
) -> Result<(), ListenerError> {
    tonic::transport::Server::builder()
        .add_service(NmxControllerServer::from_arc(controller))
        .serve_with_incoming_shutdown(UnixListenerStream::new(listener), async move {
            // An error means the sender is gone, which also means stop.
            if let Err(error) = shutdown.wait_for(|stop| *stop).await {
                tracing::debug!(%error, "NMX-C operator socket stop signal closed");
            }
        })
        .await?;
    Ok(())
}

fn security_name(security: &GrpcSecurity) -> &'static str {
    match security {
        GrpcSecurity::Plaintext => "plaintext",
        GrpcSecurity::Tls { .. } => "tls",
        GrpcSecurity::Mtls { .. } => "mtls",
    }
}
