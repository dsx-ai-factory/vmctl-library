#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Validate device source releases and create new annotated GitHub tag refs."""
import argparse
import base64
from datetime import date, datetime
import json
import os
from pathlib import Path
import re
import sys
from urllib.error import HTTPError
from urllib.parse import quote
from urllib.request import Request, urlopen


class ReleaseError(Exception):
    """A release precondition or publication failed."""


class GitHub:
    def __init__(self, repository, token):
        if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repository):
            raise ReleaseError("GITHUB_REPOSITORY must identify one owner/repository")
        self.root = os.environ.get("GITHUB_API_URL", "https://api.github.com").rstrip("/")
        self.root += "/repos/" + repository
        self.token = token

    def request(self, endpoint, payload=None, missing=False):
        method = "POST" if payload is not None else "GET"
        request = Request(self.root + endpoint, method=method, headers={
            "Authorization": "Bearer " + self.token,
            "Accept": "application/vnd.github+json",
            "Content-Type": "application/json",
            "User-Agent": "vmctl-library-device-release",
        }, data=json.dumps(payload).encode() if payload is not None else None)
        try:
            with urlopen(request, timeout=60) as response:
                return json.load(response)
        except HTTPError as error:
            if missing and error.code == 404:
                return None
            raise ReleaseError(f"GitHub {method} {endpoint} failed: HTTP {error.code}") from error

    def items(self, endpoint, key=None):
        separator = "&" if "?" in endpoint else "?"
        page = 1
        result = []
        while True:
            value = self.request(f"{endpoint}{separator}per_page=100&page={page}")
            batch = value[key] if key else value
            result.extend(batch)
            if len(batch) < 100:
                return result
            page += 1


def validate_version(version):
    number = r"(?:0|[1-9][0-9]*)"
    pattern = rf"{number}\.{number}\.{number}(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?"
    match = re.fullmatch(pattern, version)
    if not match or (match[1] and any(
            p.isdigit() and len(p) > 1 and p.startswith("0") for p in match[1].split("."))):
        raise ReleaseError("version must be SemVer without a leading v or build metadata")


def same_instant(left, right):
    """Match aware ISO timestamps without discarding timezone or precision."""
    try:
        values = [datetime.fromisoformat(value.replace("Z", "+00:00")) for value in (left, right)]
        return all(value.utcoffset() is not None for value in values) and values[0] == values[1]
    except (AttributeError, TypeError, ValueError):
        return False


def preflight(api, revision, devices, version, protection_receipt=None):
    if not re.fullmatch(r"[0-9a-f]{40}", revision):
        raise ReleaseError("revision must be a full lowercase commit SHA")
    validate_version(version)
    main = api.request("/git/ref/heads/main")["object"]["sha"]
    comparison = api.request(f"/compare/{revision}...{main}")
    if comparison["status"] not in ("ahead", "identical"):
        raise ReleaseError("candidate must be a commit on main")
    commit = api.request(f"/commits/{revision}")
    if not commit.get("commit", {}).get("verification", {}).get("verified"):
        raise ReleaseError("candidate commit must have a verified signature")
    tree = api.request(f"/git/trees/{revision}?recursive=1")
    if tree.get("truncated"):
        raise ReleaseError("candidate source tree is truncated; cannot enumerate devices")
    paths = {entry["path"] for entry in tree["tree"] if entry["type"] == "blob"}
    available = sorted(match[1] for path in paths
                       if (match := re.fullmatch(r"devices/([a-z0-9_-]+)/go\.mod", path))
                       and f"devices/{match[1]}/CHANGELOG.md" in paths)
    selected = available if devices == "all" else [name.strip() for name in devices.split(",")]
    if not selected or len(selected) != len(set(selected)) or any(n not in available for n in selected):
        raise ReleaseError("devices must be all or unique comma-separated device names with changelogs")
    core = api.request(f"/contents/deps/vmctl?ref={revision}")["sha"]
    if not re.fullmatch(r"[0-9a-f]{40}", core):
        raise ReleaseError("candidate does not record a valid Core pin")
    workflows = (".github/workflows/ci.yml", ".github/workflows/license-headers.yml")
    runs = api.items(f"/actions/runs?head_sha={revision}&event=push", "workflow_runs")
    evidence = []
    for workflow in workflows:
        matches = [run for run in runs if run["path"] == workflow
                   and run["head_sha"] == revision and run["head_branch"] == "main"
                   and run["event"] == "push"]
        latest = max(matches, key=lambda r: (r["run_number"], r.get("run_attempt", 1)), default=None)
        if latest is None or latest["status"] != "completed" or latest["conclusion"] != "success":
            raise ReleaseError(f"successful exact-candidate main-push CI required: {workflow}")
        evidence.append(latest["html_url"])
    protected = False
    for item in api.items("/rulesets?includes_parents=true"):
        if item["target"] != "tag" or item["enforcement"] != "active":
            continue
        rule = api.request(f'/rulesets/{item["id"]}')
        refs = rule.get("conditions", {}).get("ref_name", {})
        bypass_verified = rule.get("bypass_actors") == []
        if "bypass_actors" not in rule and protection_receipt:
            # GitHub redacts bypass actors without ruleset-write permission.
            # Trust only the exact settings revision reviewed with admin access.
            bypass_verified = (protection_receipt.get("id") == rule.get("id")
                               and bool(rule.get("updated_at"))
                               and same_instant(protection_receipt.get("updated_at"), rule["updated_at"])
                               and protection_receipt.get("bypass_actors") == [])
        if (rule.get("target") == "tag" and rule.get("enforcement") == "active"
                and refs.get("include") == ["~ALL"] and refs.get("exclude") == []
                and bypass_verified
                and {r["type"] for r in rule["rules"]} >= {"update", "deletion"}):
            protected = True
    if not protected:
        raise ReleaseError("active all-tag update/deletion protection without bypass is required")
    tags = []
    for device in selected:
        path = f"devices/{device}/CHANGELOG.md"
        content = api.request(f"/contents/{path}?ref={revision}")
        text = base64.b64decode(content["content"]).decode()
        entry = re.search(rf"^## \[{re.escape(version)}\](?: - (\d{{4}}-\d{{2}}-\d{{2}}))?$", text, re.M)
        unreleased = re.search(r"^## \[Unreleased\]$", text, re.M)
        if not entry or not unreleased or unreleased.start() > entry.start():
            raise ReleaseError(f"versioned entry below Unreleased is required: {path}")
        if "-" not in version and not entry[1]:
            raise ReleaseError(f"dated release entry is required: {path}")
        if entry[1]:
            date.fromisoformat(entry[1])
        tag = f"devices/{device}/v{version}"
        if api.request("/git/ref/tags/" + quote(tag, safe="/"), missing=True) is not None:
            raise ReleaseError(f"tag already exists; never move or replace it: {tag}")
        tags.append(tag)
    return {"revision": revision, "core": core, "tags": tags, "ci": evidence}


def tag_message(tag, plan, run_url, repository):
    return (f"{tag}\n\nSource: {plan['revision']}\nCore: {plan['core']}\n"
            f"Build: https://github.com/{repository}/blob/{plan['revision']}/docs/device-releases.md\n"
            f"Race qualification: {run_url}\nCI: " + "\nCI: ".join(plan["ci"]) + "\n")


def publish(api, plan, qualified_revision, run_url, repository, dry_run=False):
    if qualified_revision != plan["revision"]:
        raise ReleaseError("successful race candidate does not match the requested tag target")
    if not run_url:
        raise ReleaseError("race qualification run URL is required")
    if dry_run:
        preview = [{"tag": tag, "message": tag_message(tag, plan, run_url, repository),
                    "object": plan["revision"], "type": "commit"} for tag in plan["tags"]]
        print(json.dumps({"dry_run": True, "annotations": preview}, indent=2), flush=True)
        return []
    created = []
    try:
        for tag in plan["tags"]:
            # All requested refs were checked in preflight; detect concurrent creation too.
            endpoint = "/git/ref/tags/" + quote(tag, safe="/")
            if api.request(endpoint, missing=True) is not None:
                raise ReleaseError(f"tag appeared after preflight: {tag}")
            message = tag_message(tag, plan, run_url, repository)
            obj = api.request("/git/tags", {"tag": tag, "message": message,
                                           "object": plan["revision"], "type": "commit"})
            api.request("/git/refs", {"ref": "refs/tags/" + tag, "sha": obj["sha"]})
            created.append(tag)
            ref = api.request(endpoint)
            if ref["object"]["type"] != "tag" or ref["object"]["sha"] != obj["sha"]:
                raise ReleaseError(f"published tag object differs: {tag}")
            target = api.request("/git/tags/" + obj["sha"])
            if (target["object"].get("type"), target["object"].get("sha")) != ("commit", plan["revision"]):
                raise ReleaseError(f"published tag target differs: {tag}")
            print(f"Created {tag} at {plan['revision']}", flush=True)
    except Exception as error:
        raise ReleaseError(f"Publication stopped; created refs: {created}. "
                           f"Inspect remote refs before any retry; no rollback attempted. {error}") from error
    return created


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("check", "publish"))
    parser.add_argument("--revision", required=True)
    parser.add_argument("--devices", required=True)
    parser.add_argument("--version", required=True)
    parser.add_argument("--qualified-revision")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()
    try:
        token = os.environ.get("GH_TOKEN")
        if not token:
            raise ReleaseError("GH_TOKEN is required")
        repository = os.environ.get("GITHUB_REPOSITORY", "")
        api = GitHub(repository, token)
        receipt_path = (Path(__file__).resolve().parents[1] / ".codex/skills/"
                        "cut-library-release/assets/tag-protection-verification.json")
        receipt = json.loads(receipt_path.read_text())
        plan = preflight(api, args.revision, args.devices, args.version, receipt)
        print(json.dumps(plan, indent=2), flush=True)
        if args.mode == "publish":
            run_url = (os.environ.get("GITHUB_SERVER_URL", "https://github.com") + "/" + repository
                       + "/actions/runs/" + os.environ.get("GITHUB_RUN_ID", ""))
            if not os.environ.get("GITHUB_RUN_ID"):
                raise ReleaseError("GITHUB_RUN_ID is required for publication evidence")
            created = publish(api, plan, args.qualified_revision, run_url, repository, args.dry_run)
            summary = os.environ.get("GITHUB_STEP_SUMMARY")
            if summary:
                with open(summary, "a", encoding="utf-8") as stream:
                    stream.write("## Device tag preview\n\n" if args.dry_run else "## Published device source tags\n\n")
                    stream.write(f"Source: `{plan['revision']}`\n\nCore: `{plan['core']}`\n\n")
                    if args.dry_run:
                        stream.write("No remote writes. Exact planned annotations:\n\n```json\n")
                        stream.write(json.dumps([{"tag": tag, "message": tag_message(tag, plan, run_url, repository)}
                                                 for tag in plan["tags"]], indent=2))
                        stream.write("\n```\n")
                    else:
                        stream.writelines(f"- `{tag}`\n" for tag in created)
    except (ReleaseError, OSError, ValueError, KeyError) as error:
        print(f"Release failed: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
