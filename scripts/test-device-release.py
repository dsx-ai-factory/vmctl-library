#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Exercise release preconditions and immutable publication without remote writes."""
import base64
import importlib.util
import io
import json
from contextlib import redirect_stdout
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("device_release", Path(__file__).with_name("device-release.py"))
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)
SHA = "a" * 40
CORE = "b" * 40


class FakeAPI:
    def __init__(self):
        self.status = "identical"
        self.existing = {}
        self.objects = {}
        self.writes = []
        self.bad_notes = set()
        self.ci = "success"
        self.verified = True
        self.bypass = []
        self.redact_bypass = False
        self.protection_updated_at = "2026-12-16T01:00:00Z"
        self.protection = True
        self.fail_ref = None
        self.lightweight_verification = False

    def items(self, endpoint, key=None):
        if endpoint.startswith("/actions/runs"):
            return [{"path": path, "head_sha": SHA, "head_branch": "main", "event": "push",
                     "run_number": 1, "status": "completed", "conclusion": self.ci,
                     "html_url": "https://github.com/test/repo/actions/runs/1"}
                    for path in (".github/workflows/ci.yml", ".github/workflows/license-headers.yml")]
        if endpoint.startswith("/rulesets"):
            return [{"id": 1, "target": "tag", "enforcement": "active"}] if self.protection else []
        raise AssertionError(endpoint)

    def request(self, endpoint, payload=None, missing=False):
        if payload is not None:
            self.writes.append((endpoint, payload))
            if endpoint == "/git/tags":
                obj = str(len(self.objects) + 1) * 40
                self.objects[obj] = {"object": {"type": "commit", "sha": payload["object"]}}
                return {"sha": obj}
            if endpoint == "/git/refs":
                if payload["ref"] == self.fail_ref:
                    raise release.ReleaseError("simulated ref creation failure")
                tag = payload["ref"].removeprefix("refs/tags/")
                self.existing[tag] = {"object": {"type": "tag", "sha": payload["sha"]}}
                return self.existing[tag]
            raise AssertionError(endpoint)
        if endpoint == "/git/ref/heads/main":
            return {"object": {"sha": SHA}}
        if endpoint.startswith("/compare/"):
            return {"status": self.status}
        if endpoint.startswith("/commits/"):
            return {"commit": {"verification": {"verified": self.verified}}}
        if endpoint.startswith("/git/trees/"):
            return {"tree": [{"path": f"devices/{name}/{file}", "type": "blob"}
                             for name in ("bf4", "mlx5") for file in ("go.mod", "CHANGELOG.md")]}
        if endpoint.startswith("/contents/deps/vmctl"):
            return {"sha": CORE}
        if endpoint == "/rulesets/1":
            rule = {"id": 1, "updated_at": self.protection_updated_at,
                    "target": "tag", "enforcement": "active",
                    "conditions": {"ref_name": {"include": ["~ALL"], "exclude": []}},
                    "rules": [{"type": "update"}, {"type": "deletion"}]}
            if not self.redact_bypass:
                rule["bypass_actors"] = self.bypass
            return rule
        if endpoint.startswith("/contents/devices/"):
            text = "## [Unreleased]\n\n## [0.1.0] - 2026-12-15\n"
            if any(f"/{name}/" in endpoint for name in self.bad_notes):
                text = "## [Unreleased]\n"
            return {"content": base64.b64encode(text.encode()).decode()}
        if endpoint.startswith("/git/ref/tags/"):
            result = self.existing.get(endpoint.removeprefix("/git/ref/tags/"))
            if result and self.lightweight_verification:
                return {"object": {"type": "commit", "sha": SHA}}
            return result
        if endpoint.startswith("/git/tags/"):
            return self.objects[endpoint.removeprefix("/git/tags/")]
        raise AssertionError(endpoint)


class ReleaseTests(unittest.TestCase):
    def plan(self, api, devices="all", version="0.1.0", revision=SHA):
        return release.preflight(api, revision, devices, version)

    def test_valid_versions(self):
        for value in ("0.1.0", "1.0.0-alpha.1", "2.3.4-rc.0"):
            release.validate_version(value)
        for value in ("v0.1.0", "01.1.0", "1.0.0-01", "1.0", "1.0.0+metadata", "1.0.0;false"):
            with self.subTest(value=value), self.assertRaises(release.ReleaseError):
                release.validate_version(value)

    def test_all_discovers_device_modules_with_changelogs(self):
        plan = self.plan(FakeAPI())
        self.assertEqual(plan["tags"], ["devices/bf4/v0.1.0", "devices/mlx5/v0.1.0"])
        self.assertEqual(plan["core"], CORE)

    def test_rejects_bad_candidate_and_selection(self):
        for args in ({"revision": "main"}, {"devices": "../mlx5"}, {"devices": "mlx5,mlx5"},
                     {"devices": ""}, {"devices": "docaflow"}):
            with self.subTest(args=args), self.assertRaises(release.ReleaseError):
                self.plan(FakeAPI(), **args)
        api = FakeAPI()
        api.status = "diverged"
        with self.assertRaisesRegex(release.ReleaseError, "commit on main"):
            self.plan(api)

    def test_failed_ci_or_missing_protection_blocks_writes(self):
        for attribute, value in (("ci", "failure"), ("ci", "skipped"),
                                 ("protection", False), ("bypass", [{"actor_id": 1}]),
                                 ("verified", False)):
            api = FakeAPI()
            setattr(api, attribute, value)
            with self.subTest(attribute=attribute), self.assertRaises(release.ReleaseError):
                self.plan(api)
            self.assertEqual(api.writes, [])

    def test_redacted_bypass_requires_exact_admin_verified_ruleset_revision(self):
        api = FakeAPI()
        api.redact_bypass = True
        receipt = {"id": 1, "updated_at": api.protection_updated_at, "bypass_actors": []}
        with self.assertRaises(release.ReleaseError):
            self.plan(api)
        release.preflight(api, SHA, "all", "0.1.0", receipt)
        api.protection_updated_at = "2026-12-16T01:00:01Z"
        with self.assertRaises(release.ReleaseError):
            release.preflight(api, SHA, "all", "0.1.0", receipt)
        api.protection_updated_at = receipt["updated_at"]
        api.redact_bypass = False
        api.bypass = [{"actor_id": 1}]
        with self.assertRaises(release.ReleaseError):
            release.preflight(api, SHA, "all", "0.1.0", receipt)
        self.assertEqual(api.writes, [])

    def test_timestamp_formats_match_instants_and_fail_closed(self):
        self.assertTrue(release.same_instant("2026-12-15T17:44:14.063-08:00", "2026-12-16T01:44:14.063Z"))
        for value in (None, "", "bad", "2026-12-16T01:44:14.063", "2026-12-16T01:44:14.064Z"):
            with self.subTest(value=value):
                self.assertFalse(release.same_instant("2026-12-15T17:44:14.063-08:00", value))
        api = FakeAPI()
        api.redact_bypass = True
        api.protection_updated_at = "2026-12-16T01:44:14.063Z"
        receipt = {"id": 1, "updated_at": "2026-12-15T17:44:14.063-08:00", "bypass_actors": []}
        release.preflight(api, SHA, "all", "0.1.0", receipt)
        for change in ({"id": 2}, {"bypass_actors": [{"actor_id": 1}]}):
            with self.subTest(change=change), self.assertRaises(release.ReleaseError):
                release.preflight(api, SHA, "all", "0.1.0", receipt | change)

    def test_dry_run_prints_exact_annotations_and_makes_no_post_requests(self):
        api = FakeAPI()
        plan = self.plan(api)
        output = io.StringIO()
        with redirect_stdout(output):
            created = release.publish(api, plan, SHA, "https://github.com/test/repo/actions/runs/2",
                                      "test/repo", dry_run=True)
        self.assertEqual(created, [])
        self.assertEqual(api.writes, [])
        preview = json.loads(output.getvalue())
        self.assertTrue(preview['dry_run'])
        self.assertEqual([item['tag'] for item in preview['annotations']], plan['tags'])
        for item in preview['annotations']:
            self.assertEqual(item['object'], SHA)
            self.assertEqual(item['type'], 'commit')
            self.assertEqual(item['message'], release.tag_message(item['tag'], plan,
                             "https://github.com/test/repo/actions/runs/2", "test/repo"))

    def test_last_device_missing_notes_or_existing_tag_blocks_whole_batch(self):
        for kind in ("notes", "tag"):
            api = FakeAPI()
            if kind == "notes":
                api.bad_notes.add("mlx5")
            else:
                api.existing["devices/mlx5/v0.1.0"] = {"object": {"type": "commit", "sha": SHA}}
            with self.subTest(kind=kind), self.assertRaises(release.ReleaseError):
                self.plan(api)
            self.assertEqual(api.writes, [])

    def test_publish_requires_matching_race_candidate(self):
        api = FakeAPI()
        plan = self.plan(api)
        with self.assertRaisesRegex(release.ReleaseError, "race candidate"):
            release.publish(api, plan, "c" * 40, "https://github.com/test/repo/actions/runs/2", "test/repo")
        self.assertEqual(api.writes, [])

    def test_creates_annotated_tags_at_qualified_sha(self):
        api = FakeAPI()
        plan = self.plan(api)
        tags = release.publish(api, plan, SHA, "https://github.com/test/repo/actions/runs/2", "test/repo")
        self.assertEqual(tags, plan["tags"])
        for endpoint, payload in api.writes:
            if endpoint == "/git/tags":
                self.assertEqual(payload["object"], SHA)
                self.assertEqual(payload["type"], "commit")
                self.assertIn(CORE, payload["message"])
                self.assertIn("actions/runs/2", payload["message"])
            else:
                self.assertEqual(endpoint, "/git/refs")
                self.assertEqual(set(payload), {"ref", "sha"})

    def test_concurrent_tag_creation_is_never_replaced(self):
        api = FakeAPI()
        plan = self.plan(api)
        api.existing[plan["tags"][0]] = {"object": {"type": "commit", "sha": SHA}}
        with self.assertRaisesRegex(release.ReleaseError, "appeared after preflight"):
            release.publish(api, plan, SHA, "run", "test/repo")
        self.assertEqual(api.writes, [])

    def test_partial_failure_preserves_created_refs_without_rollback(self):
        api = FakeAPI()
        plan = self.plan(api)
        api.fail_ref = "refs/tags/devices/mlx5/v0.1.0"
        with self.assertRaisesRegex(release.ReleaseError, "created refs:.*devices/bf4/v0.1.0"):
            release.publish(api, plan, SHA, "run", "test/repo")
        self.assertEqual(set(api.existing), {"devices/bf4/v0.1.0"})
        self.assertTrue(all(endpoint in ("/git/tags", "/git/refs") for endpoint, _ in api.writes))

    def test_published_lightweight_ref_fails_verification(self):
        api = FakeAPI()
        plan = self.plan(api)
        api.lightweight_verification = True
        with self.assertRaisesRegex(release.ReleaseError, "tag object differs"):
            release.publish(api, plan, SHA, "run", "test/repo")


if __name__ == "__main__":
    unittest.main()
