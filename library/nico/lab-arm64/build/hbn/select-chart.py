#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Select stock HBN in NICo deployment inputs; never edit generated workloads."""

import argparse
import json
import re
import sys
import tomllib

import yaml


class PolicyConfigError(ValueError):
    """Only fixed diagnostics safe to display without exposing site values."""


def site_config(document, selection, policy=None):
    if document.get("kind") != "ConfigMap":
        raise ValueError("expected the NICo site ConfigMap")
    configs = [key for key in document["data"] if key.endswith("site-config.toml")]
    if not configs:
        raise ValueError("site ConfigMap contains no site-config.toml")
    fields = dict(zip(("helm_repo_url", "helm_chart", "helm_version"), selection))
    for key in configs:
        original = document["data"][key]
        # Parse before/after, but retain comments, formatting and unrelated TOML.
        native = tomllib.loads(original)
        hbn = native["dpf"]["services"]["doca_hbn"]
        if not all(field in hbn for field in fields):
            raise ValueError("HBN site configuration is missing explicit chart fields")
        inside = False
        counts = dict.fromkeys(fields, 0)
        lines = []
        for line in original.splitlines(keepends=True):
            if re.match(r"\s*\[", line):
                inside = bool(re.fullmatch(r"\s*\[dpf.services.doca_hbn\]\s*(?:#.*)?", line))
            match = re.match(r"([ \t]*)(helm_repo_url|helm_chart|helm_version)\s*=", line)
            if inside and match:
                field = match[2]
                counts[field] += 1
                line = f"{match[1]}{field} = {json.dumps(fields[field])}" + ("\n" if line.endswith("\n") else "")
            lines.append(line)
        if any(count != 1 for count in counts.values()):
            raise ValueError("expected one explicit HBN chart selection table")
        updated = "".join(lines)
        hbn.update(fields)
        parsed = tomllib.loads(updated)
        if policy:
            agent = native["dpf"]["services"].get("dpu_agent")
            if not isinstance(agent, dict):
                raise PolicyConfigError("expected a dpf.services.dpu_agent table")
            values = agent.setdefault("extra_helm_values", {})
            if not isinstance(values, dict):
                raise PolicyConfigError("expected dpf.services.dpu_agent.extra_helm_values to be a table")
            if "supplementalNetworkConfig" in values:
                if values["supplementalNetworkConfig"] != {"name": policy}:
                    raise PolicyConfigError("conflicting supplemental network configuration")
            else:
                values["supplementalNetworkConfig"] = {"name": policy}
                updated += "\n[dpf.services.dpu_agent.extra_helm_values.supplementalNetworkConfig]\n"
                updated += f"name = {json.dumps(policy)}\n"
                try:
                    parsed = tomllib.loads(updated)
                except tomllib.TOMLDecodeError as exc:
                    # Inline tables cannot be extended by a later TOML section.
                    raise PolicyConfigError(
                        "use a standard [dpf.services.dpu_agent.extra_helm_values] table instead of an inline table"
                    ) from exc
        if parsed != native:
            raise ValueError("chart selection unexpectedly changed other site configuration")
        document["data"][key] = updated
    return document


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--policy-configmap")
    args = parser.parse_args()
    try:
        document = yaml.safe_load(sys.stdin)
        result = site_config(document, ("https://helm.ngc.nvidia.com/nvidia/doca", "doca-hbn", "3.4.0"), args.policy_configmap)
        json.dump(result, sys.stdout)
        sys.stdout.write("\n")
    except PolicyConfigError as exc:
        print(f"Cannot configure HBN IP2ME policy: {exc}.", file=sys.stderr)
        return 1
    except (OSError, ValueError, KeyError, TypeError, AttributeError, yaml.YAMLError):
        # Inputs may contain credentials: never echo parser excerpts or config.
        print("Cannot select stock HBN: unexpected input configuration.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
