// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! NVUE driven with the request sequences the Rack Management Service sends.

use std::sync::Arc;
use std::time::Duration;

use axum::body::Body;
use axum::http::{Method, Request, StatusCode};
use base64::Engine;
use http_body_util::BodyExt;
use nvos_sim::nvos::accounts::Accounts;
use nvos_sim::nvos::record::Encryption;
use nvos_sim::nvos::{ControllerViews, GrpcSecurity, NmxcExposure, Nvos, Timing};
use nvos_sim::site::Site;
use nvos_sim::static_config::ConfigFiles;
use nvos_sim::store::Store;
use serde_json::{Value, json};
use tokio::sync::watch;
use tower::ServiceExt;

const ADMIN: (&str, &str) = ("admin", "Adm1n!");

struct Harness {
    nvos: Arc<Nvos>,
    router: axum::Router,
    topology: watch::Sender<ConfigFiles>,
    _state: tempfile::TempDir,
}

impl Harness {
    fn new() -> Self {
        Self::with_accounts(Accounts::with_admin(ADMIN.1, false))
    }

    fn with_accounts(accounts: Accounts) -> Self {
        let state = tempfile::tempdir().unwrap();
        let store = Arc::new(Store::open(state.path()).unwrap());
        let topology = watch::Sender::new(ConfigFiles::new());
        let site = Site {
            chassis_serial: "1823224012".into(),
            switch_serial: "SW-1".into(),
            slot_number: 19,
            tray_index: 3,
            topology_id: 1,
            asics: 2,
            domain_uuid: Site::default_domain_uuid("1823224012"),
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
        let router = nvos_sim::nvue::router(Arc::clone(&nvos));
        Self {
            nvos,
            router,
            topology,
            _state: state,
        }
    }

    async fn call(
        &self,
        method: Method,
        uri: &str,
        body: Option<Value>,
        credentials: Option<(&str, &str)>,
    ) -> (StatusCode, String) {
        let mut request = Request::builder()
            .method(method)
            .uri(uri)
            .header("content-type", "application/json");
        if let Some((user, password)) = credentials {
            let token =
                base64::engine::general_purpose::STANDARD.encode(format!("{user}:{password}"));
            request = request.header("authorization", format!("Basic {token}"));
        }
        let body = body.map_or(Body::empty(), |body| Body::from(body.to_string()));
        let response = self
            .router
            .clone()
            .oneshot(request.body(body).unwrap())
            .await
            .unwrap();
        let status = response.status();
        let bytes = response.into_body().collect().await.unwrap().to_bytes();
        (status, String::from_utf8(bytes.to_vec()).unwrap())
    }

    async fn json(&self, method: Method, uri: &str, body: Option<Value>) -> (StatusCode, Value) {
        self.json_as(method, uri, body, ADMIN).await
    }

    async fn json_as(
        &self,
        method: Method,
        uri: &str,
        body: Option<Value>,
        credentials: (&str, &str),
    ) -> (StatusCode, Value) {
        let (status, text) = self.call(method, uri, body, Some(credentials)).await;
        let value = serde_json::from_str(&text).unwrap_or_else(|_| panic!("not JSON: {text}"));
        (status, value)
    }

    async fn get(&self, uri: &str) -> Value {
        let (status, value) = self.json(Method::GET, uri, None).await;
        assert_eq!(status, StatusCode::OK, "GET {uri}: {value}");
        value
    }

    /// RMS's `nvue_apply_config_patches`: create, stage, apply, poll, save.
    async fn apply(&self, patches: &[(&str, Value)]) -> Value {
        self.apply_as(patches, ADMIN, ADMIN).await
    }

    async fn apply_as(
        &self,
        patches: &[(&str, Value)],
        credentials: (&str, &str),
        poll_with: (&str, &str),
    ) -> Value {
        let (status, created) = self
            .json_as(
                Method::POST,
                "/nvue_v1/revision",
                Some(json!({})),
                credentials,
            )
            .await;
        assert_eq!(status, StatusCode::OK);
        let id = revision_id(&created);
        for (path, body) in patches {
            let (status, value) = self
                .json_as(
                    Method::PATCH,
                    &format!("/nvue_v1{path}?rev={id}"),
                    Some(body.clone()),
                    credentials,
                )
                .await;
            assert_eq!(status, StatusCode::OK, "PATCH {path}: {value}");
        }
        let (status, value) = self
            .json_as(
                Method::PATCH,
                &format!("/nvue_v1/revision/{id}"),
                Some(json!({"state": "apply", "auto-prompt": {"ays": "ays_yes"}})),
                credentials,
            )
            .await;
        assert_eq!(status, StatusCode::OK, "apply: {value}");
        for _ in 0..200 {
            // RMS polls a password change of its own user with the new
            // credentials, retrying the 401s they get until the commit.
            let (status, text) = self
                .call(
                    Method::GET,
                    &format!("/nvue_v1/revision/{id}"),
                    None,
                    Some(poll_with),
                )
                .await;
            if status == StatusCode::OK {
                let revision: Value = serde_json::from_str(&text).unwrap();
                if revision["state"] != "apply" && revision["state"] != "pending" {
                    return revision;
                }
            } else {
                assert_eq!(status, StatusCode::UNAUTHORIZED, "{text}");
            }
            tokio::time::sleep(Duration::from_millis(5)).await;
        }
        panic!("revision {id} never finished");
    }

    /// RMS's action flow: POST the verb, then poll the action id.
    async fn action(&self, path: &str, verb: &str, parameters: Option<Value>) -> Value {
        let mut request = json!({"state": "start"});
        if let Some(parameters) = parameters {
            request["parameters"] = parameters;
        }
        let (status, id) = self
            .json(
                Method::POST,
                &format!("/nvue_v1{path}"),
                Some(json!({ verb: request })),
            )
            .await;
        assert_eq!(status, StatusCode::ACCEPTED, "{verb} {path}: {id}");
        let id = id
            .as_str()
            .expect("action ids are JSON strings")
            .to_string();
        for _ in 0..200 {
            let action = self.get(&format!("/nvue_v1/action/{id}")).await;
            if action["state"] != "action_running" {
                return action;
            }
            tokio::time::sleep(Duration::from_millis(5)).await;
        }
        panic!("action {id} never finished");
    }

    async fn enable_cluster(&self) {
        let revision = self
            .apply(&[("/cluster", json!({"state": "enabled"}))])
            .await;
        assert_eq!(revision["state"], "applied");
    }
}

/// The id RMS extracts from a `POST /revision` response: a single key whose
/// value carries `state`.
fn revision_id(created: &Value) -> String {
    let map = created
        .as_object()
        .expect("revision create answers an object");
    assert_eq!(map.len(), 1, "{created}");
    let (id, value) = map.iter().next().unwrap();
    assert!(
        value.get("state").is_some(),
        "RMS rejects an id without state: {created}"
    );
    id.clone()
}

#[tokio::test]
async fn requests_need_valid_unexpired_credentials() {
    let harness = Harness::with_accounts(Accounts::factory());
    for credentials in [None, Some(("admin", "wrong")), Some(("admin", "admin"))] {
        let (status, body) = harness
            .call(Method::GET, "/nvue_v1/system", None, credentials)
            .await;
        assert_eq!(status, StatusCode::UNAUTHORIZED, "{credentials:?}");
        assert!(body.contains("401 Authorization Required"), "{body}");
    }
    harness.nvos.change_password("admin", "Fresh1").unwrap();
    let (status, _) = harness
        .call(
            Method::GET,
            "/nvue_v1/system",
            None,
            Some(("admin", "Fresh1")),
        )
        .await;
    assert_eq!(status, StatusCode::OK);
}

#[tokio::test]
async fn enabling_the_cluster_starts_the_controller_unconfigured() {
    let harness = Harness::new();
    assert_eq!(
        harness.get("/nvue_v1/cluster").await,
        json!({"state": "disabled", "nmxc-conn": {"state": "n/a"}})
    );
    let (status, _) = harness
        .json(Method::GET, "/nvue_v1/cluster/apps/nmx-controller", None)
        .await;
    assert_eq!(
        status,
        StatusCode::NOT_FOUND,
        "apps are absent until the cluster first runs"
    );

    harness.enable_cluster().await;
    assert_eq!(
        harness.get("/nvue_v1/cluster").await,
        json!({"state": "enabled", "nmxc-conn": {"state": "up"}}),
        "the operational state flips before the revision reports applied"
    );
    let app = harness.get("/nvue_v1/cluster/apps/nmx-controller").await;
    assert_eq!(app["addition-info"], "CONTROL_PLANE_STATE_UNCONFIGURED");
    assert_eq!(app["status"], "not ok");
    assert_eq!(app["manager"]["state"], "disabled");
    assert_eq!(app["manager"]["encryption"], "disabled");

    let (status, saved) = harness
        .json(
            Method::PATCH,
            "/nvue_v1/revision/applied",
            Some(json!({"state": "save", "auto-prompt": {"ays": "ays_yes"}})),
        )
        .await;
    assert_eq!((status, saved), (StatusCode::OK, json!({})));
}

#[tokio::test]
async fn reapplying_the_same_state_reports_no_config_diff() {
    let harness = Harness::new();
    harness.enable_cluster().await;
    let revision = harness
        .apply(&[("/cluster", json!({"state": "enabled"}))])
        .await;
    assert_eq!(revision["state"], "invalid");
    assert_eq!(
        revision["transition"]["issue"]["0"]["message"],
        "config apply executed with no config diff"
    );
}

#[tokio::test]
async fn invalid_configuration_fails_the_revision() {
    let harness = Harness::new();
    let revision = harness
        .apply(&[("/system/api", json!({"certificate": "missing-cert"}))])
        .await;
    assert_eq!(revision["state"], "failed");
    assert_eq!(
        revision["transition"]["issue"]["0"]["message"],
        "certificate missing-cert does not exist"
    );
    assert_eq!(
        harness.get("/nvue_v1/system/api").await["certificate"],
        "self-signed"
    );
}

#[tokio::test]
async fn the_manager_opens_nmxc_and_the_topology_configures_the_control_plane() {
    let harness = Harness::new();
    let exposure = harness.nvos.nmxc_exposure();

    let refused = harness
        .action(
            "/cluster/apps/nmx-controller/manager",
            "@update",
            Some(json!({"state": "enabled"})),
        )
        .await;
    assert_eq!(refused["state"], "action_error");
    assert_eq!(refused["issue"][0]["message"], "cluster is not enabled");
    assert_eq!(*exposure.borrow(), NmxcExposure::Closed);

    harness.enable_cluster().await;
    let enabled = harness
        .action(
            "/cluster/apps/nmx-controller/manager",
            "@update",
            Some(json!({"state": "enabled"})),
        )
        .await;
    assert_eq!(enabled["state"], "action_success");
    assert_eq!(
        harness
            .get("/nvue_v1/cluster/apps/nmx-controller/manager")
            .await["state"],
        "enabled"
    );
    assert_eq!(
        *exposure.borrow(),
        NmxcExposure::Open {
            serving: true,
            security: GrpcSecurity::Plaintext
        }
    );

    harness.topology.send_replace(ConfigFiles::from([(
        "fm_config".to_string(),
        [(
            "MNNVL_TOPOLOGY".to_string(),
            "gb200_nvl72r1_c2g4_topology".to_string(),
        )]
        .into(),
    )]));
    let app = harness.get("/nvue_v1/cluster/apps/nmx-controller").await;
    assert_eq!(app["status"], "ok");
    assert_eq!(app["addition-info"], "CONTROL_PLANE_STATE_CONFIGURED");

    let stopped = harness
        .action("/cluster/apps/nmx-controller", "@stop", None)
        .await;
    assert_eq!(stopped["state"], "action_success");
    assert_eq!(
        harness.get("/nvue_v1/cluster/apps/nmx-controller").await["addition-info"],
        "CONTROL_PLANE_STATE_STOPPED"
    );
    assert_eq!(
        *exposure.borrow(),
        NmxcExposure::Open {
            serving: false,
            security: GrpcSecurity::Plaintext
        },
        "the port stays open but answers UNAVAILABLE while the controller is stopped"
    );

    harness
        .apply(&[("/cluster", json!({"state": "disabled"}))])
        .await;
    assert_eq!(*exposure.borrow(), NmxcExposure::Closed);
    assert_eq!(
        harness
            .get("/nvue_v1/cluster/apps/nmx-controller/manager")
            .await["state"],
        "disabled"
    );
}

#[tokio::test]
async fn chassis_location_reports_numeric_strings() {
    let harness = Harness::new();
    assert_eq!(
        harness.get("/nvue_v1/platform/chassis-location").await,
        json!({"chassis-sn": "1823224012", "slot-number": "19", "topology-id": "1", "tray-index": "3"})
    );
}

#[tokio::test]
async fn rotating_the_endpoint_users_password_switches_credentials_at_commit() {
    let harness = Harness::new();
    let new = ("admin", "R0tated!");
    let encoded = base64::engine::general_purpose::STANDARD.encode(new.1);
    let revision = harness
        .apply_as(
            &[("/system/aaa/user/admin", json!({"password": encoded}))],
            ADMIN,
            new,
        )
        .await;
    assert_eq!(
        revision["state"], "applied",
        "the new credentials read the revision"
    );
    let (status, _) = harness
        .call(Method::GET, "/nvue_v1/system", None, Some(ADMIN))
        .await;
    assert_eq!(status, StatusCode::UNAUTHORIZED);
    let (status, saved) = harness
        .json_as(
            Method::PATCH,
            "/nvue_v1/revision/applied",
            Some(json!({"state": "save", "auto-prompt": {"ays": "ays_yes"}})),
            new,
        )
        .await;
    assert_eq!((status, saved), (StatusCode::OK, json!({})));

    let (status, problem) = harness
        .json_as(Method::POST, "/nvue_v1/revision", None, new)
        .await;
    assert_eq!(status, StatusCode::OK);
    let id = revision_id(&problem);
    let (status, problem) = harness
        .json_as(
            Method::PATCH,
            &format!("/nvue_v1/system/aaa/user/admin?rev={id}"),
            Some(json!({"password": "not base64!"})),
            new,
        )
        .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    assert_eq!(problem["detail"], "password must be base64 encoded");
    assert_eq!(problem["type"], "about:blank");
}

#[tokio::test]
async fn imported_certificates_bind_to_nvue_and_require_client_certificates() {
    let harness = Harness::new();
    let files = tempfile::tempdir().unwrap();
    let ca_key = rcgen::KeyPair::generate().unwrap();
    let mut ca_params = rcgen::CertificateParams::new(Vec::<String>::new()).unwrap();
    ca_params.is_ca = rcgen::IsCa::Ca(rcgen::BasicConstraints::Unconstrained);
    let ca = ca_params.self_signed(&ca_key).unwrap();
    let leaf_key = rcgen::KeyPair::generate().unwrap();
    let issuer = rcgen::Issuer::new(ca_params, ca_key);
    let leaf = rcgen::CertificateParams::new(vec!["switch-1.nvl.example".to_string()])
        .unwrap()
        .signed_by(&leaf_key, &issuer)
        .unwrap();
    std::fs::write(files.path().join("ca.pem"), ca.pem()).unwrap();
    std::fs::write(files.path().join("client.pem"), leaf.pem()).unwrap();
    std::fs::write(files.path().join("client.key"), leaf_key.serialize_pem()).unwrap();
    let uri = |name: &str| format!("file://{}", files.path().join(name).display());

    let imported = harness
        .action(
            "/system/security/ca-certificate/rms-nvl-ca-1",
            "@import",
            Some(json!({"uri": uri("ca.pem")})),
        )
        .await;
    assert_eq!(imported["state"], "action_success", "{imported}");
    let imported = harness
        .action(
            "/system/security/certificate/rms-nvl-cert-1",
            "@import",
            Some(
                json!({"uri-public-key": uri("client.pem"), "uri-private-key": uri("client.key")}),
            ),
        )
        .await;
    assert_eq!(imported["state"], "action_success", "{imported}");

    let tls = harness.nvos.nvue_tls();
    assert!(tls.borrow().client_ca_pem.is_none());
    let revision = harness
        .apply(&[
            ("/system/api", json!({"certificate": "rms-nvl-cert-1"})),
            (
                "/system/api/mtls",
                json!({"ca-certificate": "rms-nvl-ca-1"}),
            ),
        ])
        .await;
    assert_eq!(revision["state"], "applied");
    assert_eq!(tls.borrow().chain_pem, leaf.pem());
    assert_eq!(
        tls.borrow().client_ca_pem.as_deref(),
        Some(ca.pem().as_str())
    );

    let certificate = harness
        .get("/nvue_v1/system/security/certificate/rms-nvl-cert-1")
        .await;
    assert_eq!(certificate["installed"], json!(["nvue-rest-api"]));
    let valid_to = certificate["valid-to"].as_str().unwrap();
    assert!(
        chrono::DateTime::parse_from_rfc3339(valid_to).is_ok(),
        "{valid_to}"
    );
    assert_eq!(
        harness.get("/nvue_v1/system/api/mtls").await,
        json!({"ca-certificate": "rms-nvl-ca-1"})
    );

    harness
        .nvos
        .cli_unset(&nvos_sim::nvos::tree::segments(
            "/system/api/mtls/ca-certificate",
        ))
        .unwrap();
    assert_eq!(harness.nvos.cli_apply().unwrap(), "applied");
    assert!(
        tls.borrow().client_ca_pem.is_none(),
        "nv unset + apply drops mTLS"
    );
}

#[tokio::test]
async fn nv_encryption_restore_requires_an_enabled_cluster() {
    let harness = Harness::new();
    let refused = harness
        .nvos
        .cli_set_encryption("nmx-controller", Encryption::Disabled)
        .unwrap_err();
    assert_eq!(refused.to_string(), "cluster is not enabled");
    harness.enable_cluster().await;
    harness
        .nvos
        .cli_set_encryption("nmx-controller", Encryption::Disabled)
        .unwrap();
}

#[tokio::test]
async fn unknown_resources_and_actions_are_problems() {
    let harness = Harness::new();
    let (status, problem) = harness
        .json(Method::GET, "/nvue_v1/no/such/thing", None)
        .await;
    assert_eq!(status, StatusCode::NOT_FOUND);
    assert_eq!(problem["status"], 404);
    let (status, _) = harness
        .json(
            Method::POST,
            "/nvue_v1/cluster/apps/unknown-app",
            Some(json!({"@start": {"state": "start"}})),
        )
        .await;
    assert_eq!(status, StatusCode::NOT_FOUND);
    let (status, _) = harness
        .json(
            Method::PATCH,
            "/nvue_v1/cluster",
            Some(json!({"state": "enabled"})),
        )
        .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "changes need a revision");
}
