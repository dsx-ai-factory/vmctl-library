// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! The NVOS configuration tree.
//!
//! NVUE addresses configuration by path: `/nvue_v1/system/api/mtls` is the
//! `mtls` object under `api` under `system`. Writes are JSON merge patches
//! (RFC 7386) at a path, so `null` removes a key.

use serde_json::{Map, Value};

/// Splits an NVUE resource path (without the `/nvue_v1` prefix) into its
/// segments. Empty segments, as from a trailing slash, are dropped.
pub fn segments(path: &str) -> Vec<String> {
    path.split('/')
        .filter(|segment| !segment.is_empty())
        .map(str::to_string)
        .collect()
}

/// The subtree at `path`, if every segment exists.
pub fn get<'a>(tree: &'a Value, path: &[String]) -> Option<&'a Value> {
    path.iter()
        .try_fold(tree, |node, segment| node.as_object()?.get(segment))
}

/// Merge-patches `patch` into the subtree at `path`, creating intermediate
/// objects. A non-object value along the path is replaced by an object.
pub fn merge_at(tree: &mut Value, path: &[String], patch: &Value) {
    let mut node = tree;
    for segment in path {
        node = object(node)
            .entry(segment.clone())
            .or_insert_with(|| Value::Object(Map::new()));
    }
    merge(node, patch);
}

/// Removes the subtree at `path`. Removing a path that does not exist is not
/// an error, as on NVOS.
pub fn remove_at(tree: &mut Value, path: &[String]) {
    let Some((last, parents)) = path.split_last() else {
        *tree = Value::Object(Map::new());
        return;
    };
    let mut node = tree;
    for segment in parents {
        match node.as_object_mut().and_then(|map| map.get_mut(segment)) {
            Some(child) => node = child,
            None => return,
        }
    }
    if let Some(map) = node.as_object_mut() {
        map.remove(last);
    }
}

/// RFC 7386 merge patch.
fn merge(target: &mut Value, patch: &Value) {
    let Value::Object(patch) = patch else {
        *target = patch.clone();
        return;
    };
    let target = object(target);
    for (key, value) in patch {
        if value.is_null() {
            target.remove(key);
        } else {
            merge(target.entry(key.clone()).or_insert(Value::Null), value);
        }
    }
}

fn object(value: &mut Value) -> &mut Map<String, Value> {
    if !value.is_object() {
        *value = Value::Object(Map::new());
    }
    match value {
        Value::Object(map) => map,
        _ => unreachable!("the value was just made an object"),
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;

    use super::*;

    fn path(text: &str) -> Vec<String> {
        segments(text)
    }

    #[test]
    fn paths_ignore_empty_segments() {
        assert_eq!(path("/system//api/"), vec!["system", "api"]);
        assert!(path("/").is_empty());
    }

    #[test]
    fn merge_creates_parents_and_null_removes() {
        let mut tree = json!({"system": {"api": {"certificate": "self-signed", "mtls": {"ca-certificate": "old"}}}});
        merge_at(
            &mut tree,
            &path("/system/api/mtls"),
            &json!({"ca-certificate": null}),
        );
        merge_at(
            &mut tree,
            &path("/system/gnmi-server"),
            &json!({"certificate": "c1"}),
        );
        assert_eq!(
            tree,
            json!({"system": {
                "api": {"certificate": "self-signed", "mtls": {}},
                "gnmi-server": {"certificate": "c1"}
            }})
        );
        assert_eq!(
            get(&tree, &path("/system/gnmi-server/certificate")),
            Some(&json!("c1"))
        );
        assert_eq!(get(&tree, &path("/system/missing/leaf")), None);
    }

    #[test]
    fn merge_of_a_scalar_replaces_the_subtree() {
        let mut tree = json!({"cluster": {"state": "disabled"}});
        merge_at(&mut tree, &path("/cluster/state"), &json!("enabled"));
        assert_eq!(tree, json!({"cluster": {"state": "enabled"}}));
    }

    #[test]
    fn remove_tolerates_missing_paths() {
        let mut tree = json!({"cluster": {"node": {"primary": {"server": {"10.0.0.1": {}}}}}});
        remove_at(&mut tree, &path("/cluster/node/secondary"));
        remove_at(&mut tree, &path("/cluster/node/primary"));
        assert_eq!(tree, json!({"cluster": {"node": {}}}));
    }
}
