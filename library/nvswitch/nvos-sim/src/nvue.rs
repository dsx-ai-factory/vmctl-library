// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! The NVUE REST API.
//!
//! NVOS serves NVUE behind nginx: requests without valid Basic credentials get
//! nginx's HTML 401 page, and everything past it answers JSON. Errors are
//! `application/problem+json` objects as NVUE's server sends them.
//!
//! - `GET <path>[?rev=applied|operational|<id>]` reads a resource.
//! - `POST /revision` creates a revision; `PATCH <path>?rev=<id>` and
//!   `DELETE <path>?rev=<id>` stage changes in it; `PATCH /revision/<id>`
//!   with `state` `apply` applies it and with `save` saves.
//! - `POST <path>` with one `@verb` key starts an action, polled at
//!   `GET /action/<id>`.

use std::collections::HashMap;
use std::sync::Arc;

use axum::Router;
use axum::body::Bytes;
use axum::extract::{Path, Query, Request, State};
use axum::http::header::{CONTENT_TYPE, WWW_AUTHENTICATE};
use axum::http::{HeaderMap, HeaderValue, Method, StatusCode};
use axum::middleware::{self, Next};
use axum::response::{IntoResponse, Response};
use axum::routing::any;
use base64::Engine;
use serde_json::{Value, json};

use crate::nvos::{self, Nvos, NvosError, View, tree};

const UNAUTHORIZED_PAGE: &str = "<html>\r\n<head><title>401 Authorization Required</title></head>\r\n<body>\r\n<center><h1>401 Authorization Required</h1></center>\r\n<hr><center>nginx</center>\r\n</body>\r\n</html>\r\n";

/// The NVUE router for `nvos`.
pub fn router(nvos: Arc<Nvos>) -> Router {
    Router::new()
        .route("/nvue_v1", any(resource_root))
        .route("/nvue_v1/", any(resource_root))
        .route("/nvue_v1/{*path}", any(resource))
        .layer(middleware::from_fn_with_state(
            Arc::clone(&nvos),
            basic_auth,
        ))
        .with_state(nvos)
}

/// nginx's front: every request needs valid, unexpired Basic credentials.
async fn basic_auth(State(nvos): State<Arc<Nvos>>, request: Request, next: Next) -> Response {
    match credentials(request.headers()) {
        Some((user, password)) if nvos.authenticate(&user, &password).is_ok() => {
            next.run(request).await
        }
        _ => (
            StatusCode::UNAUTHORIZED,
            [
                (CONTENT_TYPE, HeaderValue::from_static("text/html")),
                (
                    WWW_AUTHENTICATE,
                    HeaderValue::from_static("Basic realm=\"nvueapi\""),
                ),
            ],
            UNAUTHORIZED_PAGE,
        )
            .into_response(),
    }
}

fn credentials(headers: &HeaderMap) -> Option<(String, String)> {
    let value = headers
        .get(axum::http::header::AUTHORIZATION)?
        .to_str()
        .ok()?;
    let encoded = value.strip_prefix("Basic ")?;
    let decoded = base64::engine::general_purpose::STANDARD
        .decode(encoded.trim())
        .ok()?;
    let text = String::from_utf8(decoded).ok()?;
    let (user, password) = text.split_once(':')?;
    Some((user.to_string(), password.to_string()))
}

async fn resource_root(
    state: State<Arc<Nvos>>,
    method: Method,
    query: Query<HashMap<String, String>>,
    body: Bytes,
) -> Response {
    dispatch(state, method, String::new(), query, body)
}

async fn resource(
    state: State<Arc<Nvos>>,
    method: Method,
    Path(path): Path<String>,
    query: Query<HashMap<String, String>>,
    body: Bytes,
) -> Response {
    dispatch(state, method, path, query, body)
}

fn dispatch(
    State(nvos): State<Arc<Nvos>>,
    method: Method,
    path: String,
    Query(query): Query<HashMap<String, String>>,
    body: Bytes,
) -> Response {
    let path = tree::segments(&path);
    let result = match method {
        Method::GET => get(&nvos, &path, &query),
        Method::POST => post(&nvos, &path, &body),
        Method::PATCH => patch(&nvos, &path, &query, &body),
        Method::DELETE => delete(&nvos, &path, &query),
        _ => Err(Problem::method_not_allowed()),
    };
    match result {
        Ok((status, body)) => (status, axum::Json(body)).into_response(),
        Err(problem) => problem.into_response(),
    }
}

type Answer = Result<(StatusCode, Value), Problem>;

fn get(nvos: &Nvos, path: &[String], query: &HashMap<String, String>) -> Answer {
    match path_parts(path).as_slice() {
        ["revision", id] => Ok((StatusCode::OK, nvos.revision_status(revision_id(id)?)?)),
        ["action", id] => Ok((StatusCode::OK, nvos.action_status(action_id(id)?)?)),
        _ => Ok((StatusCode::OK, nvos.show(path, view(query)?)?)),
    }
}

fn post(nvos: &Arc<Nvos>, path: &[String], body: &[u8]) -> Answer {
    if path_parts(path).as_slice() == ["revision"] {
        let id = nvos.create_revision();
        return Ok((StatusCode::OK, nvos::created_revision(id)));
    }
    let body = json_body(body)?;
    let Some((verb, request)) = body
        .as_object()
        .filter(|map| map.len() == 1)
        .and_then(|map| map.iter().next())
        .filter(|(verb, _)| verb.starts_with('@'))
    else {
        return Err(Problem::bad_request(
            "an action body must contain exactly one @verb".into(),
        ));
    };
    let parameters = request.get("parameters").cloned().unwrap_or(json!({}));
    let id = nvos.start_action(path, verb, &parameters)?;
    Ok((StatusCode::ACCEPTED, Value::String(id.to_string())))
}

fn patch(
    nvos: &Arc<Nvos>,
    path: &[String],
    query: &HashMap<String, String>,
    body: &[u8],
) -> Answer {
    let body = json_body(body)?;
    if let ["revision", target] = path_parts(path).as_slice() {
        let state = body.get("state").and_then(Value::as_str);
        return match (*target, state) {
            (_, Some("save")) => {
                nvos.save()?;
                Ok((StatusCode::OK, json!({})))
            }
            ("applied", _) => Err(Problem::bad_request(
                "only state save is accepted for the applied revision".into(),
            )),
            (id, Some("apply")) => {
                let id = revision_id(id)?;
                nvos.apply_revision(id)?;
                Ok((StatusCode::OK, nvos.revision_status(id)?))
            }
            _ => Err(Problem::bad_request(
                "state must be one of ['apply', 'save']".into(),
            )),
        };
    }
    let id = staging_revision(query)?;
    nvos.stage_patch(id, path, &body)?;
    Ok((StatusCode::OK, json!({})))
}

fn delete(nvos: &Nvos, path: &[String], query: &HashMap<String, String>) -> Answer {
    if let ["revision", id] = path_parts(path).as_slice() {
        nvos.discard_revision(revision_id(id)?)?;
        return Ok((StatusCode::OK, json!({})));
    }
    let id = staging_revision(query)?;
    nvos.stage_delete(id, path)?;
    Ok((StatusCode::OK, json!({})))
}

fn path_parts(path: &[String]) -> Vec<&str> {
    path.iter().map(String::as_str).collect()
}

fn view(query: &HashMap<String, String>) -> Result<View, Problem> {
    match query.get("rev").map(String::as_str) {
        None | Some("operational") => Ok(View::Operational),
        Some("applied" | "startup") => Ok(View::Applied),
        Some(id) => Ok(View::Revision(revision_id(id)?)),
    }
}

fn staging_revision(query: &HashMap<String, String>) -> Result<u64, Problem> {
    match query.get("rev").map(String::as_str) {
        Some(id) if id != "applied" && id != "operational" => revision_id(id),
        _ => Err(Problem::bad_request(
            "configuration changes need ?rev=<revision id>".into(),
        )),
    }
}

fn revision_id(text: &str) -> Result<u64, Problem> {
    text.parse()
        .map_err(|_| Problem::not_found(format!("revision {text} does not exist")))
}

fn action_id(text: &str) -> Result<u64, Problem> {
    text.parse()
        .map_err(|_| Problem::not_found(format!("action {text} does not exist")))
}

fn json_body(body: &[u8]) -> Result<Value, Problem> {
    if body.iter().all(u8::is_ascii_whitespace) {
        return Ok(json!({}));
    }
    serde_json::from_slice(body)
        .map_err(|error| Problem::bad_request(format!("request body is not valid JSON: {error}")))
}

/// An NVUE error response.
struct Problem {
    status: StatusCode,
    detail: String,
}

impl Problem {
    fn bad_request(detail: String) -> Self {
        Self {
            status: StatusCode::BAD_REQUEST,
            detail,
        }
    }

    fn not_found(detail: String) -> Self {
        Self {
            status: StatusCode::NOT_FOUND,
            detail,
        }
    }

    fn method_not_allowed() -> Self {
        Self {
            status: StatusCode::METHOD_NOT_ALLOWED,
            detail: "The method is not allowed for the requested URL.".into(),
        }
    }
}

impl From<NvosError> for Problem {
    fn from(error: NvosError) -> Self {
        match error {
            NvosError::NotFound(_) => Self::not_found(error.to_string()),
            NvosError::BadRequest(detail) => Self::bad_request(detail),
            NvosError::Store(error) => {
                tracing::error!(%error, "NVUE request failed to save switch state");
                Self {
                    status: StatusCode::INTERNAL_SERVER_ERROR,
                    detail: "the switch could not save its state".into(),
                }
            }
        }
    }
}

impl IntoResponse for Problem {
    fn into_response(self) -> Response {
        let title = self.status.canonical_reason().unwrap_or("Error");
        let body = json!({
            "detail": self.detail,
            "status": self.status.as_u16(),
            "title": title,
            "type": "about:blank",
        });
        (
            self.status,
            [(
                CONTENT_TYPE,
                HeaderValue::from_static("application/problem+json"),
            )],
            body.to_string(),
        )
            .into_response()
    }
}
