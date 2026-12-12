#!/usr/bin/env python3
"""Tests for mise-tasks/deploy/guard, the production destructive-change guard.

Runs the real task as a subprocess against synthetic `tofu show -json` plans so
the exit code the deploy pipeline sees is what is asserted. The plan shapes
match OpenTofu 1.12 output (a `removed { lifecycle { destroy = false } }`
block plans `"actions": ["forget"]`). Run with `mise run test:guard`.
"""

from __future__ import annotations

import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

GUARD = Path(__file__).resolve().parents[2] / "mise-tasks" / "deploy" / "guard"


def change(address: str, actions: list[str], mode: str = "managed") -> dict:
    resource_type = address.split(".")[0]
    return {"address": address, "mode": mode, "type": resource_type, "change": {"actions": actions}}


def run_guard(changes: list[dict], allow_destructive: str | None = None) -> subprocess.CompletedProcess:
    with tempfile.TemporaryDirectory() as tmp:
        plan = Path(tmp) / "tfplan.json"
        plan.write_text(json.dumps({"format_version": "1.2", "resource_changes": changes}), encoding="utf-8")
        env = {k: v for k, v in os.environ.items() if k not in ("ALLOW_DESTRUCTIVE", "GITHUB_STEP_SUMMARY")}
        env["TFPLAN_JSON"] = str(plan)
        env["GITHUB_STEP_SUMMARY"] = str(Path(tmp) / "summary.md")
        if allow_destructive is not None:
            env["ALLOW_DESTRUCTIVE"] = allow_destructive
        return subprocess.run([sys.executable, str(GUARD)], env=env, capture_output=True, text=True, check=False)


class GuardTest(unittest.TestCase):
    def test_phase2a_forget_random_password_is_allowed(self) -> None:
        result = run_guard([
            change("random_password.auth_secret", ["forget"]),
            change("random_id.bucket_suffix", ["no-op"]),
            change("aws_lambda_function.api", ["update"]),
        ])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("0 to delete, 1 to forget", result.stdout)
        self.assertIn("allowed  forget  random_password.auth_secret", result.stdout)
        self.assertNotIn("STATEFUL", result.stdout)

    def test_forget_on_any_stateful_type_is_allowed(self) -> None:
        result = run_guard([change("aws_s3_bucket.app", ["forget"]), change("aws_dsql_cluster.main", ["forget"])])
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_delete_random_password_is_blocked(self) -> None:
        # Deleting the resource block without a `removed` block plans a delete.
        result = run_guard([change("random_password.auth_secret", ["delete"])])
        self.assertEqual(result.returncode, 1)
        self.assertIn("STATEFUL delete  random_password.auth_secret", result.stdout)

    def test_replace_stateful_is_blocked_in_either_order(self) -> None:
        for actions in (["delete", "create"], ["create", "delete"]):
            with self.subTest(actions=actions):
                result = run_guard([change("aws_sqs_queue.import_jobs", actions)])
                self.assertEqual(result.returncode, 1)
                self.assertIn("STATEFUL replace aws_sqs_queue.import_jobs", result.stdout)

    def test_replace_origin_verify_store_is_blocked(self) -> None:
        # A new KeyValueStore starts without the origin-verify key, which in
        # enforce mode rejects every API request.
        result = run_guard([change("aws_cloudfront_key_value_store.origin_verify", ["delete", "create"])])
        self.assertEqual(result.returncode, 1)
        self.assertIn("STATEFUL replace aws_cloudfront_key_value_store.origin_verify", result.stdout)

    def test_prefix_families_are_stateful(self) -> None:
        result = run_guard([change("aws_kms_key.main", ["delete"])])
        self.assertEqual(result.returncode, 1)

    def test_forget_does_not_mask_a_stateful_delete(self) -> None:
        result = run_guard([
            change("random_password.auth_secret", ["forget"]),
            change("aws_dsql_cluster.main", ["delete"]),
        ])
        self.assertEqual(result.returncode, 1)

    def test_stateless_replace_and_data_sources_are_allowed(self) -> None:
        result = run_guard([
            change("aws_lambda_function.api", ["delete", "create"]),
            change("aws_iam_policy_document.x", ["delete"], mode="data"),
        ])
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_override_permits_stateful_delete(self) -> None:
        result = run_guard([change("aws_s3_bucket.app", ["delete"])], allow_destructive="true")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("ALLOW_DESTRUCTIVE=true", result.stdout)

    def test_missing_plan_fails(self) -> None:
        env = {**os.environ, "TFPLAN_JSON": "/nonexistent/tfplan.json"}
        result = subprocess.run([sys.executable, str(GUARD)], env=env, capture_output=True, text=True, check=False)
        self.assertEqual(result.returncode, 1)


if __name__ == "__main__":
    unittest.main()
