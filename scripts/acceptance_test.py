"""Offline tests of credential loading, restoration, and failure handling."""
import copy
import io
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch
from urllib.error import HTTPError

import acceptance as acc


class MemoryAPI:
    def __init__(self):
        self.token = "secret-unit-test-token"
        self.organization = "test-org"
        self.base_url = acc.BASE_URL
        self.security_policy = {"securityPolicyDefault": "high", "securityPolicyRules": {"criticalCVE": {"action": "error"}}}
        self.license_policy = {"allow": ["MIT"], "warn": [], "monitor": [], "options": []}
        self.calls = []
        self.fail_security_reset = False

    def security(self):
        return copy.deepcopy(self.security_policy)

    def license(self):
        return copy.deepcopy(self.license_policy)

    def labels(self):
        return []

    def request(self, method, path, payload=None, missing_ok=False):
        self.calls.append((method, path, copy.deepcopy(payload)))
        if path.startswith("/repos/"):
            return None
        if method == "POST" and "/security-policy" in path:
            if payload.get("resetPolicyRules"):
                if self.fail_security_reset:
                    raise acc.AcceptanceError("injected " + self.token)
                self.security_policy["securityPolicyRules"] = {}
            else:
                self.security_policy = {"securityPolicyDefault": payload["policyDefault"], "securityPolicyRules": copy.deepcopy(payload["policyRules"])}
        elif method == "POST" and "/license-policy" in path:
            self.license_policy = copy.deepcopy(payload)
        return {}


class LicenseReadTests(unittest.TestCase):
    def setUp(self):
        self.api = acc.SocketAPI("unit-test-token", "test-org")

    def test_view_omits_computed_deny_from_restorable_snapshot(self):
        policy = {"allow": ["permissive", "pkg:npm/example@1.0.0"], "warn": [], "monitor": [], "options": ["toplevelOnly"]}
        with patch.object(self.api, "request", return_value={**policy, "deny": ["computed"]}) as request:
            self.assertEqual(self.api.license(), policy)
        request.assert_called_once_with("GET", "/settings/license-policy/view", missing_ok=True)

    def test_unconfigured_policy_stops_preflight_before_writes_or_terraform(self):
        security = {"securityPolicyDefault": "medium", "securityPolicyRules": {}}
        with tempfile.TemporaryDirectory() as directory:
            with patch.object(self.api, "request", side_effect=[security, None]) as request, patch.object(acc, "Terraform") as terraform:
                with self.assertRaisesRegex(acc.AcceptanceError, "Save an explicit license policy"):
                    acc.run_acceptance(self.api, Path(directory))
                self.assertEqual([call.args[0] for call in request.call_args_list], ["GET", "GET"])
                terraform.assert_not_called()
                self.assertEqual(list(Path(directory).iterdir()), [])

    def test_legacy_catalog_and_null_lists_cannot_be_snapshotted(self):
        for response in ({"license_policy_org_id": "default", "license_policy": {"MIT": {"allowed": True}}}, {"allow": [], "warn": [], "monitor": None, "options": []}):
            with self.subTest(response=response), patch.object(self.api, "request", return_value=response):
                with self.assertRaisesRegex(acc.AcceptanceError, "Cannot safely round-trip"):
                    self.api.license()


class CredentialTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.file = Path(self.temp.name) / ".env.acceptance"
        self.env = {"SOCKET_API_TOKEN": "unit-test-token", "SOCKET_ACCEPTANCE_ORGANIZATION": "test-org", "SOCKET_ACCEPTANCE": "1"}

    def write(self, contents):
        self.file.write_text(contents)
        self.file.chmod(0o600)

    def test_disabled_or_missing_credentials_refuse_to_run(self):
        for env in ({}, {**self.env, "SOCKET_ACCEPTANCE": "0"}, {**self.env, "SOCKET_API_TOKEN": ""}, {**self.env, "SOCKET_ACCEPTANCE_ORGANIZATION": "../org"}):
            with self.subTest(env_keys=list(env)):
                with self.assertRaises(acc.AcceptanceError):
                    acc.load_settings(env, self.file)

    def test_environment_overrides_private_file(self):
        self.write("SOCKET_API_TOKEN=file-token\nSOCKET_ACCEPTANCE_ORGANIZATION=file-org\nSOCKET_ACCEPTANCE=0\n")
        settings = acc.load_settings(self.env, self.file)
        self.assertEqual(settings, {"token": "unit-test-token", "organization": "test-org"})

    def test_env_file_is_data_and_does_not_execute_shell(self):
        sentinel = Path(self.temp.name) / "executed"
        self.write(f"SOCKET_API_TOKEN='$(touch {sentinel})'\nSOCKET_ACCEPTANCE_ORGANIZATION=test-org\nSOCKET_ACCEPTANCE=1\n")
        with self.assertRaises(acc.AcceptanceError):
            acc.load_settings({}, self.file)  # Whitespace is invalid in API tokens.
        self.assertFalse(sentinel.exists())

    def test_world_readable_credentials_are_rejected(self):
        self.write("SOCKET_API_TOKEN=secret\n")
        self.file.chmod(0o644)
        with self.assertRaisesRegex(acc.AcceptanceError, "chmod 600"):
            acc.load_settings(self.env, self.file)

    def test_invalid_line_does_not_leak_secret(self):
        self.write("UNEXPECTED_SECRET=do-not-print-me\n")
        with self.assertRaises(acc.AcceptanceError) as error:
            acc.load_settings(self.env, self.file)
        self.assertNotIn("do-not-print-me", str(error.exception))


class LifecycleTests(unittest.TestCase):
    def setUp(self):
        self.api = MemoryAPI()
        self.snapshots = {"security": self.api.security(), "license": self.api.license()}
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.directory = Path(self.temp.name)

    def test_missing_license_lists_fail_preflight_without_writes(self):
        with self.assertRaises(acc.AcceptanceError):
            acc.validate_license({"allow": ["MIT"]})
        self.assertEqual(self.api.calls, [])

    def test_cleanup_finds_renamed_repository_without_terraform_state(self):
        prefix = "tfacc-0123456789ab"
        slug = prefix + "-updated"
        repos = {slug: {"id": "test-repo", "name": slug}}

        def request(method, path, payload=None, missing_ok=False):
            key = path.removeprefix("/repos/")
            if method == "DELETE":
                return repos.pop(key, None)
            return repos.get(key)

        with patch.object(self.api, "request", side_effect=request):
            self.assertEqual(acc.cleanup_resources(self.api, prefix), [])
        self.assertEqual(repos, {})

    def test_cleanup_refuses_unexpected_repository_name(self):
        with patch.object(self.api, "request", return_value={"name": "unrelated-repository"}) as request:
            errors = acc.cleanup_resources(self.api, "tfacc-0123456789ab")
        self.assertTrue(errors)
        self.assertTrue(all(call.args[0] == "GET" for call in request.call_args_list))

    def test_license_restoration_attempted_if_security_fails(self):
        self.api.fail_security_reset = True
        self.api.license_policy["allow"] = []
        errors = acc.restore_policies(self.api, self.snapshots)
        self.assertEqual(len(errors), 1)
        self.assertNotIn(self.api.token, errors[0])
        self.assertEqual(self.api.license_policy, self.snapshots["license"])

    def test_failure_or_interrupt_restores_both_policies(self):
        for error in (acc.AcceptanceError("injected failure"), KeyboardInterrupt()):
            with self.subTest(error=type(error).__name__):
                def fail(_api, _terraform, _directory, _prefix):
                    self.api.security_policy["securityPolicyRules"] = {}
                    self.api.license_policy["allow"] = []
                    raise error

                with patch.object(acc.Terraform, "run", return_value=""):
                    with self.assertRaises(type(error)):
                        acc.run_acceptance(self.api, self.directory, exercise_fn=fail)
                self.assertEqual(self.api.security(), self.snapshots["security"])
                self.assertEqual(self.api.license(), self.snapshots["license"])
                snapshot = self.directory / "policies-before.json"
                self.assertEqual(snapshot.stat().st_mode & 0o777, 0o600)
                self.assertNotIn(self.api.token, snapshot.read_text())
                self.assertEqual(json.loads((self.directory / "run.json").read_text())["status"], "failed")

    def test_restore_failure_retains_recovery_files_and_fails_run(self):
        def fail(_api, _terraform, _directory, _prefix):
            self.api.fail_security_reset = True
            raise acc.AcceptanceError("test failed")

        with patch.object(acc.Terraform, "run", return_value=""):
            with self.assertRaisesRegex(acc.AcceptanceError, "Recovery files") as error:
                acc.run_acceptance(self.api, self.directory, exercise_fn=fail)
        self.assertNotIn(self.api.token, str(error.exception))
        manifest = json.loads((self.directory / "run.json").read_text())
        self.assertEqual(manifest["status"], "cleanup-failed")
        self.assertTrue((self.directory / "policies-before.json").is_file())

    def test_recovery_rejects_other_organization_without_writes(self):
        acc.save_private(self.directory / "run.json", {"organization": "other-org", "base_url": self.api.base_url, "prefix": "tfacc-0123456789ab"})
        with self.assertRaisesRegex(acc.AcceptanceError, "does not match"):
            acc.recover(self.api, self.directory)
        self.assertEqual(self.api.calls, [])

    def test_recovery_restores_the_recorded_organization(self):
        acc.save_private(self.directory / "run.json", {"organization": self.api.organization, "base_url": self.api.base_url, "prefix": "tfacc-0123456789ab"})
        acc.save_private(self.directory / "policies-before.json", self.snapshots)
        self.api.security_policy["securityPolicyRules"] = {}
        self.api.license_policy["allow"] = []
        with patch("builtins.print"):
            acc.recover(self.api, self.directory)
        self.assertEqual(self.api.security(), self.snapshots["security"])
        self.assertEqual(self.api.license(), self.snapshots["license"])
        self.assertEqual(json.loads((self.directory / "run.json").read_text())["status"], "recovered")

    def test_terraform_configuration_never_contains_token(self):
        acc.write_configuration(self.directory, self.api, "tfacc-0123456789ab")
        self.assertNotIn(self.api.token, (self.directory / "main.tf").read_text())

    def test_terraform_logs_redact_token_and_strip_debugging_overrides(self):
        with patch.dict(os.environ, {"TF_LOG": "TRACE", "TF_LOG_PROVIDER": "TRACE", "TF_CLI_ARGS_apply": "-target=bad", "TF_VAR_token": "another-secret", "TF_WORKSPACE": "production"}):
            terraform = acc.Terraform(self.directory, self.api.token)
        self.assertNotIn("TF_LOG", terraform.env)
        self.assertNotIn("TF_LOG_PROVIDER", terraform.env)
        self.assertNotIn("TF_CLI_ARGS_apply", terraform.env)
        self.assertNotIn("TF_VAR_token", terraform.env)
        self.assertNotIn("TF_WORKSPACE", terraform.env)
        result = subprocess.CompletedProcess([], 1, stdout="upstream echoed " + self.api.token)
        with patch.object(acc.subprocess, "run", return_value=result):
            with self.assertRaises(acc.AcceptanceError) as error:
                terraform.run("apply")
        self.assertNotIn(self.api.token, str(error.exception))
        log = next(self.directory.glob("terraform-*.log"))
        self.assertNotIn(self.api.token, log.read_text())
        self.assertIn("[REDACTED]", log.read_text())
        self.assertEqual(log.stat().st_mode & 0o777, 0o600)


class CommandAndAPITests(unittest.TestCase):
    def test_make_routes_modes_to_different_scripts(self):
        for mode, script in (("mock", "integration.py"), ("acceptance", "acceptance.py")):
            result = subprocess.run(["make", "-n", "integration", mode], cwd=acc.ROOT, text=True, capture_output=True, check=True)
            self.assertIn("python3 scripts/" + script, result.stdout)
            other = "acceptance.py" if mode == "mock" else "integration.py"
            self.assertNotIn("python3 scripts/" + other, result.stdout)
        result = subprocess.run(["make", "-n", "integration", "mock", "acceptance"], cwd=acc.ROOT, text=True, capture_output=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn("python3", result.stdout)

    def test_credentials_and_artifacts_are_ignored_but_example_is_trackable(self):
        for path in (".env", ".env.acceptance", ".env.acceptance.local", ".acceptance/run/policies-before.json", ".acceptance/run/terraform.tfstate"):
            result = subprocess.run(["git", "check-ignore", "--no-index", "-q", path], cwd=acc.ROOT)
            self.assertEqual(result.returncode, 0, path)
        result = subprocess.run(["git", "check-ignore", "--no-index", "-q", ".env.acceptance.example"], cwd=acc.ROOT)
        self.assertEqual(result.returncode, 1)

    def test_http_error_body_never_appears_in_diagnostics(self):
        api = acc.SocketAPI("secret-http-token", "test-org")
        error = HTTPError("https://api.socket.dev/v0", 403, "forbidden", {}, io.BytesIO(b"secret-http-token"))
        with patch.object(api.opener, "open", side_effect=error):
            with self.assertRaises(acc.AcceptanceError) as raised:
                api.request("GET", "/settings/license-policy")
        self.assertIn("HTTP 403", str(raised.exception))
        self.assertNotIn(api.token, str(raised.exception))

    def test_zero_pagination_sentinel_is_supported(self):
        api = acc.SocketAPI("token", "test-org")
        with patch.object(api, "request", return_value={"results": [], "nextPage": 0}) as request:
            self.assertEqual(api.labels(), [])
            request.assert_called_once()

    def test_repeated_label_pagination_is_rejected(self):
        api = acc.SocketAPI("token", "test-org")
        with patch.object(api, "request", return_value={"results": [], "nextPage": 1}):
            with self.assertRaisesRegex(acc.AcceptanceError, "pagination"):
                api.labels()


if __name__ == "__main__":
    unittest.main()
