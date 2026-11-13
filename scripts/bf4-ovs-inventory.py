#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
# SPDX-License-Identifier: MIT
"""Validate BF4 failure/patch links and export reviewable CSV inventories.

Edit docs/qualification/bf4-ovs/inventory.json, then run this script.
It never invokes Git or creates commits. --check validates without writing.
"""

import argparse
import collections
import csv
import hashlib
import json
from pathlib import Path
import re


def require(condition, message):
    if not condition:
        raise ValueError(message)


def index(rows):
    result = {row["id"]: row for row in rows}
    require(len(result) == len(rows), "Duplicate IDs")
    return result


def sha(value):
    return isinstance(value, str) and re.fullmatch(r"[0-9a-f]{40}", value)


def acceptance_verdict(data, run, result):
    """Apply a declared lab exception without changing the upstream verdict."""
    exception = next((e for e in data.get("accepted_failures", [])
                      if e["test_id"] == result["test_id"] and e["run_id"] == run["id"]), None)
    if exception:
        require(result["verdict"] == "fail" and run["original_assertions_preserved"],
                "Accepted failure requires an unchanged upstream FAIL")
        require(not result.get("throughput_exception"), "Conflicting acceptance exceptions")
        require(exception["device_package_digest"] == run["device_package_digest"]
                and exception["suite_revision"] == run["suite_revision"],
                "Accepted failure scope mismatch")
        return "accepted_failure"
    if result.get("supplemental_functional_failure"):
        require(not result.get("throughput_exception"), "Functional failure cannot be waived")
        require(any(c["verdict"] == "fail" and c["id"] != "throughput"
                    for c in result.get("checks", [])), "Supplemental failure needs a failed functional check")
        return "fail"
    if not result.get("throughput_exception"):
        return result["verdict"]
    require(data.get("acceptance_policy", {}).get("allow_throughput_failure") is True,
            "Throughput exception is not authorized")
    require(result["verdict"] == "fail" and run["original_assertions_preserved"],
            "Exception requires an unchanged upstream FAIL")
    require(result.get("functional_checks_complete") is True,
            "Exception requires complete functional checks")
    checks = result.get("checks", [])
    functional = [c for c in checks if c["id"] != "throughput"]
    rates = [c for c in checks if c["id"] == "throughput"]
    require(functional and all(c["verdict"] == "pass" for c in functional),
            "Functional failures cannot receive a throughput exception")
    require(len(rates) == 1 and rates[0]["verdict"] == "fail", "Missing failed rate check")
    measured = rates[0].get("measured_mbytes_per_second", [])
    require(measured and all(isinstance(v, (int, float)) and v > 0 for v in measured),
            "Exception requires confirmed positive traffic")
    require(result.get("failure_categories") == ["throughput"],
            "Non-throughput failures cannot be waived")
    return "accepted_throughput_failure"


def validate(data, base):
    tests = index(data["tests"])
    issues = index(data["issues"])
    patches = index(data["patches"])
    runs = index(data["runs"])
    verifications = index(data["verifications"])
    require(data["schema_version"] == 1, "Unsupported schema version")
    exceptions = data.get("accepted_failures", [])
    index(exceptions)
    scopes = set()
    for exception in exceptions:
        scope = (exception["test_id"], exception["run_id"])
        require(scope not in scopes, "Duplicate accepted failure scope")
        scopes.add(scope)
        require(scope[0] in tests and scope[1] in runs, "Unknown accepted failure scope")
        require(any(r["test_id"] == scope[0] for r in runs[scope[1]]["results"]),
                "Accepted failure result missing")
        require(exception.get("reason") and exception.get("authorized_by")
                and exception.get("evidence"), "Accepted failure needs reason, authority and evidence")
        for name in exception["evidence"]:
            path = (base / name).resolve()
            require(path.is_relative_to(base.resolve()) and path.is_file(),
                    f"Missing/unsafe accepted failure evidence: {name}")
    for test in tests.values():
        run_id = test["baseline_run_id"]
        if test["baseline_verdict"] == "not_run":
            require(run_id is None, "Unrun test has baseline run")
        else:
            require(run_id in runs, "Unknown baseline run")
            results = [r for r in runs[run_id]["results"] if r["test_id"] == test["id"]]
            require(len(results) == 1, "Baseline result missing or duplicated")
            require(results[0]["verdict"] == test["baseline_verdict"], "Baseline verdict mismatch")
    for run in runs.values():
        require(re.fullmatch(r"sha256:[0-9a-f]{64}", run["device_package_digest"]), "Invalid device digest")
        require(sha(run["suite_revision"]), "Invalid suite revision")
        require(run.get("device_source_commit") is None or sha(run["device_source_commit"]), "Invalid device commit")
        seen = set()
        for result in run["results"]:
            tid = result["test_id"]
            require(tid in tests and tid not in seen, "Unknown or duplicate run test")
            seen.add(tid)
            require(result["verdict"] in {"pass", "fail", "skip", "timeout", "blocked", "prerequisite_failure"}, "Invalid verdict")
            for name in result["evidence"]:
                path = (base / name).resolve()
                require(path.is_relative_to(base.resolve()) and path.is_file(), f"Missing/unsafe evidence: {name}")
            if result["verdict"] in {"pass", "fail", "timeout"}:
                require(result["evidence"], "Executed result needs evidence")
            acceptance_verdict(data, run, result)
    mapped = set()
    for issue in issues.values():
        require(issue["test_ids"] and set(issue["test_ids"]) <= tests.keys(), "Unknown issue test")
        mapped.update(issue["test_ids"])
        for name in issue["candidate_device_paths"]:
            require((base.parents[2] / name).exists(), f"Missing candidate path: {name}")
    require({t["id"] for t in tests.values() if t["baseline_verdict"] == "fail"} <= mapped, "Unmapped baseline failure")
    for patch in patches.values():
        require(patch["issue_ids"] and set(patch["issue_ids"]) <= issues.keys(), "Unknown patch issue")
        require(patch["status"] in {"proposed", "implemented", "committed", "verified"}, "Invalid patch status")
        commit = patch["commit_sha"]
        require(commit is None or sha(commit), "Patch needs full commit SHA")
        if patch["status"] in {"committed", "verified"}:
            require(sha(commit), "Committed/verified patch needs full commit SHA")
        for vid in patch["verification_ids"]:
            require(vid in verifications and patch["id"] in verifications[vid]["patch_ids"], "Invalid verification link")
        if patch["status"] == "verified":
            required = {tid for iid in patch["issue_ids"] for tid in issues[iid]["test_ids"]}
            passed = set()
            for vid in patch["verification_ids"]:
                v = verifications[vid]
                run = runs[v["run_id"]]
                if commit in v["tested_commits"] and run["original_assertions_preserved"]:
                    passed.update(r["test_id"] for r in run["results"]
                                  if acceptance_verdict(data, run, r) in {"pass", "accepted_throughput_failure"}
                                  and r["evidence"])
            require(required <= passed, f"{patch['id']}: verified requires passing evidence for every linked test")
    for verification in verifications.values():
        require(verification["run_id"] in runs, "Unknown verification run")
        require(verification["patch_ids"] and set(verification["patch_ids"]) <= patches.keys(), "Unknown verification patch")
        require(verification["tested_commits"] and all(sha(c) for c in verification["tested_commits"]), "Invalid tested commits")
    for manifest in (base / "runs").glob("*/manifest.json"):
        for name, digest in json.loads(manifest.read_text()).items():
            path = (base / name).resolve()
            require(path.is_relative_to(base.resolve()) and path.is_file(), f"Missing manifest evidence: {name}")
            require(hashlib.sha256(path.read_bytes()).hexdigest() == digest, f"Baseline evidence changed: {name}")


def export(data, base):
    issues = index(data["issues"])
    patches = data["patches"]
    latest = {r["test_id"]: (run, r) for run in data["runs"] for r in run["results"]}
    test_rows = []
    for test in data["tests"]:
        linked = [i for i in issues.values() if test["id"] in i["test_ids"]]
        issue_ids = {i["id"] for i in linked}
        patch_rows = [p for p in patches if set(p["issue_ids"]) & issue_ids]
        run, result = latest.get(test["id"], (None, None))
        test_rows.append({
            "test_id": test["id"], "test": test["name"],
            "baseline_verdict": test["baseline_verdict"],
            "latest_raw_verdict": result.get("raw_runner_status", result["verdict"]) if result else "not_run",
            "latest_acceptance": acceptance_verdict(data, run, result) if result else "not_run",
            "latest_run_id": run["id"] if run else "",
            "accepted_failure_id": ";".join(e["id"] for e in data.get("accepted_failures", [])
                                             if run and e["test_id"] == test["id"] and e["run_id"] == run["id"]),
            "issue_ids": ";".join(i["id"] for i in linked),
            "categories": ";".join(sorted({i["category"] for i in linked})),
            "patch_ids": ";".join(p["id"] for p in patch_rows),
            "patch_commits": ";".join(p["commit_sha"] for p in patch_rows if p["commit_sha"]),
            "patch_status": ";".join(p["status"] for p in patch_rows),
        })
    issue_rows = []
    for issue in issues.values():
        linked = [p for p in patches if issue["id"] in p["issue_ids"]]
        issue_rows.append({
            "issue_id": issue["id"], "title": issue["title"],
            "priority": issue["priority"], "category": issue["category"],
            "status": issue["status"], "test_count": len(issue["test_ids"]),
            "test_ids": ";".join(issue["test_ids"]),
            "patch_ids": ";".join(p["id"] for p in linked),
            "patch_commits": ";".join(p["commit_sha"] for p in linked if p["commit_sha"]),
            "next_step": issue["next_step"],
        })
    for name, rows in [("tests.csv", test_rows), ("issues.csv", issue_rows)]:
        with (base / name).open("w", newline="") as stream:
            writer = csv.DictWriter(stream, fieldnames=list(rows[0]))
            writer.writeheader()
            writer.writerows(rows)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    base = Path(__file__).resolve().parents[1] / "docs/qualification/bf4-ovs"
    data = json.loads((base / "inventory.json").read_text())
    try:
        validate(data, base)
    except (ValueError, KeyError, OSError) as error:
        parser.exit(1, f"Inventory validation failed: {error}\n")
    if not args.check:
        export(data, base)
    counts = dict(collections.Counter(t["baseline_verdict"] for t in data["tests"]))
    print(f"Valid: {len(data['tests'])} tests, {len(data['issues'])} investigations, "
          f"{len(data['patches'])} patch slots; baseline {counts}")
    latest = {result["test_id"]: (run, result)
              for run in data["runs"] for result in run["results"]}
    current = collections.Counter(
        acceptance_verdict(data, *latest[test["id"]]) if test["id"] in latest else "not_run"
        for test in data["tests"])
    attempted = len(data["tests"]) - current["not_run"]
    accepted = current["pass"] + current["accepted_throughput_failure"] + current["accepted_failure"]
    print(f"Latest acceptance: {dict(current)}")
    print(f"Coverage: {attempted}/{len(data['tests'])} attempted; {accepted} accepted "
          f"({current['pass']} full PASS + {current['accepted_throughput_failure']} throughput-only exceptions + "
          f"{current['accepted_failure']} explicitly accepted failures).")


if __name__ == "__main__":
    main()
