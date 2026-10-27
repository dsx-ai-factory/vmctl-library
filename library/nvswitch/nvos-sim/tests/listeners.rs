// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! The NVUE and NMX-C listeners on real sockets: TLS, client-certificate
//! enforcement after an mTLS binding, and the NMX-C port following the
//! controller's manager.

use std::net::SocketAddr;
use std::sync::Arc;
use std::time::Duration;

use libnmxc::nmxc_model as nmx;
use libnmxc::nmxc_model::nmx_controller_client::NmxControllerClient;
use nvos_sim::nmxc::Controller;
use nvos_sim::nvos::accounts::Accounts;
use nvos_sim::nvos::{ControllerViews, Nvos, Timing, tree};
use nvos_sim::site::Site;
use nvos_sim::store::Store;
use rustls::DigitallySignedStruct;
use rustls::client::danger::{HandshakeSignatureValid, ServerCertVerified, ServerCertVerifier};
use rustls::pki_types::pem::PemObject;
use rustls::pki_types::{CertificateDer, PrivateKeyDer, ServerName, UnixTime};
use serde_json::{Value, json};
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::sync::watch;

struct Switch {
    nvos: Arc<Nvos>,
    controller: Arc<Controller>,
    _state: tempfile::TempDir,
}

async fn switch() -> Switch {
    let state = tempfile::tempdir().unwrap();
    let store = Arc::new(Store::open(state.path()).unwrap());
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
    let controller = Arc::new(Controller::start(&site, Arc::clone(&store)).await.unwrap());
    let fast = Duration::from_millis(5);
    let nvos = Nvos::boot(
        site,
        store,
        Accounts::with_admin("pw", false),
        ControllerViews {
            static_config: controller.static_config(),
            partitions: controller.partitions(),
        },
        Timing {
            apply: fast,
            action: fast,
        },
    )
    .unwrap();
    Switch {
        nvos,
        controller,
        _state: state,
    }
}

async fn action(nvos: &Arc<Nvos>, path: &str, verb: &str, parameters: Value) {
    let id = nvos
        .start_action(&tree::segments(path), verb, &parameters)
        .unwrap();
    for _ in 0..200 {
        let status = nvos.action_status(id).unwrap();
        match status["state"].as_str() {
            Some("action_success") => return,
            Some("action_running") => tokio::time::sleep(Duration::from_millis(5)).await,
            _ => panic!("{verb} {path} failed: {status}"),
        }
    }
    panic!("{verb} {path} never finished");
}

async fn apply(nvos: &Arc<Nvos>, patches: &[(&str, Value)]) {
    let id = nvos.create_revision();
    for (path, body) in patches {
        nvos.stage_patch(id, &tree::segments(path), body).unwrap();
    }
    nvos.apply_revision(id).unwrap();
    for _ in 0..200 {
        let status = nvos.revision_status(id).unwrap();
        match status["state"].as_str() {
            Some("applied") => return,
            Some("apply" | "pending") => tokio::time::sleep(Duration::from_millis(5)).await,
            _ => panic!("revision failed: {status}"),
        }
    }
    panic!("revision never applied");
}

/// Accepts any server certificate, as RMS does in lab mode.
#[derive(Debug)]
struct AnyServer(Arc<rustls::crypto::CryptoProvider>);

impl ServerCertVerifier for AnyServer {
    fn verify_server_cert(
        &self,
        _: &CertificateDer<'_>,
        _: &[CertificateDer<'_>],
        _: &ServerName<'_>,
        _: &[u8],
        _: UnixTime,
    ) -> Result<ServerCertVerified, rustls::Error> {
        Ok(ServerCertVerified::assertion())
    }

    fn verify_tls12_signature(
        &self,
        _: &[u8],
        _: &CertificateDer<'_>,
        _: &DigitallySignedStruct,
    ) -> Result<HandshakeSignatureValid, rustls::Error> {
        Ok(HandshakeSignatureValid::assertion())
    }

    fn verify_tls13_signature(
        &self,
        _: &[u8],
        _: &CertificateDer<'_>,
        _: &DigitallySignedStruct,
    ) -> Result<HandshakeSignatureValid, rustls::Error> {
        Ok(HandshakeSignatureValid::assertion())
    }

    fn supported_verify_schemes(&self) -> Vec<rustls::SignatureScheme> {
        self.0.signature_verification_algorithms.supported_schemes()
    }
}

/// `GET /nvue_v1/system` over TLS, optionally with a client certificate.
/// Returns the raw HTTP response, or the error that ended the exchange.
async fn get_system(address: SocketAddr, identity: Option<(&str, &str)>) -> Result<String, String> {
    let provider = Arc::new(rustls::crypto::aws_lc_rs::default_provider());
    let builder = rustls::ClientConfig::builder_with_provider(Arc::clone(&provider))
        .with_safe_default_protocol_versions()
        .unwrap()
        .dangerous()
        .with_custom_certificate_verifier(Arc::new(AnyServer(provider)));
    let config = match identity {
        None => builder.with_no_client_auth(),
        Some((chain, key)) => builder
            .with_client_auth_cert(
                CertificateDer::pem_slice_iter(chain.as_bytes())
                    .collect::<Result<_, _>>()
                    .unwrap(),
                PrivateKeyDer::from_pem_slice(key.as_bytes()).unwrap(),
            )
            .unwrap(),
    };
    let stream = tokio::net::TcpStream::connect(address)
        .await
        .map_err(|error| error.to_string())?;
    let connector = tokio_rustls::TlsConnector::from(Arc::new(config));
    let mut tls = connector
        .connect(ServerName::try_from("localhost").unwrap(), stream)
        .await
        .map_err(|error| error.to_string())?;
    tls.write_all(
        b"GET /nvue_v1/system HTTP/1.1\r\nHost: localhost\r\nAuthorization: Basic YWRtaW46cHc=\r\nConnection: close\r\n\r\n",
    )
    .await
    .map_err(|error| error.to_string())?;
    let mut response = Vec::new();
    tls.read_to_end(&mut response)
        .await
        .map_err(|error| error.to_string())?;
    Ok(String::from_utf8_lossy(&response).into_owned())
}

/// Must run inside the test runtime: the server task is spawned on it.
fn serve_nvue(switch: &Switch) -> SocketAddr {
    let listener = nvos_sim::listeners::bind_nvue("127.0.0.1:0".parse().unwrap()).unwrap();
    let address = listener.local_addr().unwrap();
    tokio::spawn(nvos_sim::listeners::serve_nvue(
        listener,
        nvos_sim::nvue::router(Arc::clone(&switch.nvos)),
        switch.nvos.nvue_tls(),
        std::future::pending(),
    ));
    address
}

#[tokio::test]
async fn nvue_serves_https_on_the_bound_listener() {
    let switch = switch().await;
    let address = serve_nvue(&switch);
    let response = get_system(address, None).await.unwrap();
    assert!(response.starts_with("HTTP/1.1 200"), "{response}");
    assert!(response.contains("\"product-release\""), "{response}");
}

#[tokio::test]
async fn an_applied_mtls_binding_requires_client_certificates() {
    let switch = switch().await;
    let address = serve_nvue(&switch);

    let files = tempfile::tempdir().unwrap();
    let ca_key = rcgen::KeyPair::generate().unwrap();
    let mut ca_params = rcgen::CertificateParams::new(Vec::<String>::new()).unwrap();
    ca_params.is_ca = rcgen::IsCa::Ca(rcgen::BasicConstraints::Unconstrained);
    let ca = ca_params.self_signed(&ca_key).unwrap();
    let issuer = rcgen::Issuer::new(ca_params, ca_key);
    let server_key = rcgen::KeyPair::generate().unwrap();
    let server = rcgen::CertificateParams::new(vec!["localhost".to_string()])
        .unwrap()
        .signed_by(&server_key, &issuer)
        .unwrap();
    let client_key = rcgen::KeyPair::generate().unwrap();
    let client = rcgen::CertificateParams::new(vec!["rms".to_string()])
        .unwrap()
        .signed_by(&client_key, &issuer)
        .unwrap();
    std::fs::write(files.path().join("ca.pem"), ca.pem()).unwrap();
    std::fs::write(files.path().join("server.pem"), server.pem()).unwrap();
    std::fs::write(files.path().join("server.key"), server_key.serialize_pem()).unwrap();
    let uri = |name: &str| format!("file://{}", files.path().join(name).display());
    action(
        &switch.nvos,
        "/system/security/ca-certificate/ca-1",
        "@import",
        json!({"uri": uri("ca.pem")}),
    )
    .await;
    action(
        &switch.nvos,
        "/system/security/certificate/cert-1",
        "@import",
        json!({"uri-public-key": uri("server.pem"), "uri-private-key": uri("server.key")}),
    )
    .await;
    apply(
        &switch.nvos,
        &[
            ("/system/api", json!({"certificate": "cert-1"})),
            ("/system/api/mtls", json!({"ca-certificate": "ca-1"})),
        ],
    )
    .await;
    tokio::time::sleep(Duration::from_millis(50)).await;

    let without = get_system(address, None).await;
    assert!(
        without
            .as_ref()
            .map_or(true, |response| !response.starts_with("HTTP/")),
        "a client without a certificate must not get a response: {without:?}"
    );
    let with = get_system(address, Some((&client.pem(), &client_key.serialize_pem())))
        .await
        .unwrap();
    assert!(with.starts_with("HTTP/1.1 200"), "{with}");
}

#[tokio::test]
async fn nmxc_port_follows_the_controller_manager() {
    let switch = switch().await;
    let address = {
        let probe = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
        probe.local_addr().unwrap()
    };
    let (_stop, stopping) = watch::channel(false);
    tokio::spawn(nvos_sim::listeners::serve_nmxc(
        address,
        Arc::clone(&switch.controller),
        switch.nvos.nmxc_exposure(),
        stopping,
    ));
    tokio::time::sleep(Duration::from_millis(50)).await;
    assert!(
        tokio::net::TcpStream::connect(address).await.is_err(),
        "the port is closed until the cluster and manager are enabled"
    );

    switch
        .nvos
        .cli_set(&tree::segments("/cluster/state"), json!("enabled"))
        .unwrap();
    switch.nvos.cli_apply().unwrap();
    action(
        &switch.nvos,
        "/cluster/apps/nmx-controller/manager",
        "@update",
        json!({"state": "enabled"}),
    )
    .await;
    let mut client = None;
    for _ in 0..100 {
        if let Ok(connected) = NmxControllerClient::connect(format!("http://{address}")).await {
            client = Some(connected);
            break;
        }
        tokio::time::sleep(Duration::from_millis(20)).await;
    }
    let mut client = client.expect("NMX-C opens once its manager is enabled");
    let hello = client
        .hello(nmx::ClientHello::default())
        .await
        .unwrap()
        .into_inner();
    assert_eq!(
        hello.server_header.unwrap().return_code,
        nmx::StReturnCode::NmxStSuccess as i32
    );

    action(
        &switch.nvos,
        "/cluster/apps/nmx-controller",
        "@stop",
        json!({}),
    )
    .await;
    let mut unavailable = false;
    for _ in 0..100 {
        let mut retry = match NmxControllerClient::connect(format!("http://{address}")).await {
            Ok(client) => client,
            Err(_) => {
                tokio::time::sleep(Duration::from_millis(20)).await;
                continue;
            }
        };
        match retry.hello(nmx::ClientHello::default()).await {
            Err(status) if status.code() == tonic::Code::Unavailable => {
                unavailable = true;
                break;
            }
            _ => tokio::time::sleep(Duration::from_millis(20)).await,
        }
    }
    assert!(unavailable, "a stopped controller answers UNAVAILABLE");
}

#[tokio::test]
async fn nmxc_serves_mutual_tls_once_the_manager_binds_certificates() {
    let switch = switch().await;
    let address = {
        let probe = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
        probe.local_addr().unwrap()
    };
    let (_stop, stopping) = watch::channel(false);
    let server = tokio::spawn(nvos_sim::listeners::serve_nmxc(
        address,
        Arc::clone(&switch.controller),
        switch.nvos.nmxc_exposure(),
        stopping,
    ));

    let files = tempfile::tempdir().unwrap();
    let ca_key = rcgen::KeyPair::generate().unwrap();
    let mut ca_params = rcgen::CertificateParams::new(Vec::<String>::new()).unwrap();
    ca_params.is_ca = rcgen::IsCa::Ca(rcgen::BasicConstraints::Unconstrained);
    let ca = ca_params.self_signed(&ca_key).unwrap();
    let issuer = rcgen::Issuer::new(ca_params, ca_key);
    let server_key = rcgen::KeyPair::generate().unwrap();
    let server_cert = rcgen::CertificateParams::new(vec!["127.0.0.1".to_string()])
        .unwrap()
        .signed_by(&server_key, &issuer)
        .unwrap();
    std::fs::write(files.path().join("ca.pem"), ca.pem()).unwrap();
    std::fs::write(files.path().join("server.pem"), server_cert.pem()).unwrap();
    std::fs::write(files.path().join("server.key"), server_key.serialize_pem()).unwrap();
    let uri = |name: &str| format!("file://{}", files.path().join(name).display());

    switch
        .nvos
        .cli_set(&tree::segments("/cluster/state"), json!("enabled"))
        .unwrap();
    switch.nvos.cli_apply().unwrap();
    let manager = "/cluster/apps/nmx-controller/manager";
    action(
        &switch.nvos,
        manager,
        "@update",
        json!({"state": "enabled"}),
    )
    .await;
    action(
        &switch.nvos,
        "/system/security/ca-certificate/ca-1",
        "@import",
        json!({"uri": uri("ca.pem")}),
    )
    .await;
    action(
        &switch.nvos,
        "/system/security/certificate/cert-1",
        "@import",
        json!({"uri-public-key": uri("server.pem"), "uri-private-key": uri("server.key")}),
    )
    .await;
    action(
        &switch.nvos,
        &format!("{manager}/certificate"),
        "@update",
        json!({"cert-id": "cert-1"}),
    )
    .await;
    action(
        &switch.nvos,
        &format!("{manager}/ca-certificate"),
        "@update",
        json!({"cacert-id": "ca-1"}),
    )
    .await;
    action(
        &switch.nvos,
        &format!("{manager}/encryption"),
        "@update",
        json!({"mode": "mtls"}),
    )
    .await;

    let mut accepted = false;
    for _ in 0..100 {
        assert!(
            !server.is_finished(),
            "the NMX-C listener must keep running: {server:?}"
        );
        if tokio::net::TcpStream::connect(address).await.is_ok() {
            accepted = true;
            break;
        }
        tokio::time::sleep(Duration::from_millis(20)).await;
    }
    assert!(accepted, "NMX-C reopens with mutual TLS");
    tokio::time::sleep(Duration::from_millis(100)).await;
    assert!(
        !server.is_finished(),
        "the NMX-C listener must keep running"
    );
}
