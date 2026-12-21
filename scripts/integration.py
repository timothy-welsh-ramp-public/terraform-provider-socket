#!/usr/bin/env python3
"""Exercise the compiled provider through Terraform against a local Socket API.

No Socket token or live account is used. Run `make integration mock`.
The mock deliberately merges security updates, matching Socket's v0 behavior.
"""
import copy
import json
import os
import re
from pathlib import Path
import subprocess
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

ROOT = Path(__file__).resolve().parents[1]
ADDRESS = "registry.terraform.io/timothy-welsh-ramp-public/socket"


class State:
    def __init__(self):
        self.security = {"securityPolicyDefault": "medium", "securityPolicyRules": {}}
        self.license = {k: [] for k in ("allow", "warn", "monitor", "options")}
        self.repos = {}
        self.labels = {}
        self.triages = {}
        self.next_id = 0
        self.events = []
        self.fail = None
        self.lock = threading.RLock()

    def uid(self, prefix):
        self.next_id += 1
        return f"{prefix}-{self.next_id}"


state = State()


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_GET(self):
        self.handle_api()

    def do_POST(self):
        self.handle_api()

    def do_PUT(self):
        self.handle_api()

    def do_DELETE(self):
        self.handle_api()

    def send_json(self, status, payload):
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(json.dumps(payload).encode())

    def handle_api(self):
        with state.lock:
            try:
                self.dispatch()
            except (AssertionError, KeyError) as error:
                self.send_json(400, {"error": str(error)})

    def dispatch(self):
        assert self.headers.get("Authorization") == "Bearer integration-test-token"
        parsed = urlparse(self.path)
        prefix = "/v0/orgs/test-org"
        assert parsed.path.startswith(prefix)
        path = parsed.path[len(prefix):]
        method = self.command
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
        state.events.append((method, path, copy.deepcopy(body)))
        failure_matches = state.fail and state.fail[0] == method and (state.fail[1] == path or (state.fail[1].startswith("*") and path.endswith(state.fail[1][1:])))
        if failure_matches and not body.get("resetPolicyRules"):
            state.fail = None
            self.send_json(503, {"error": "injected failure"})
            return
        if path == "/triage/alerts":
            if method == "GET":
                page = int(parse_qs(parsed.query).get("page", ["1"])[0])
                size = int(parse_qs(parsed.query).get("per_page", ["30"])[0])
                entries = list(state.triages.values())
                self.send_json(200, {"results": entries[(page - 1) * size:page * size], "nextPage": page + 1 if page * size < len(entries) else None})
            else:
                assert method == "POST" and set(body) == {"alertTriage"}
                for rule in body["alertTriage"]:
                    if not rule.get("alertKey") and rule.get("packageName") in (None, "*"):
                        assert parse_qs(parsed.query).get("force") == ["true"], "broad triage requires force=true"
                    identifier = rule.get("uuid")
                    if identifier:
                        assert identifier in state.triages, "unknown triage UUID"
                    else:
                        identifier = state.uid("triage")
                    entry = {re.sub(r"(?<!^)(?=[A-Z])", "_", key).lower(): value for key, value in rule.items()}
                    entry["uuid"] = identifier
                    state.triages[identifier] = entry
                self.send_json(200, {"result": "success"})
            return
        if path.startswith("/triage/alerts/"):
            assert method == "DELETE"
            identifier = path.rsplit("/", 1)[1]
            if identifier not in state.triages:
                self.send_json(404, {})
            else:
                del state.triages[identifier]
                self.send_json(200, {"result": "success"})
            return
        if path == "/settings/security-policy":
            assert parse_qs(parsed.query).get("custom_rules_only") == ["true"]
            if method == "POST":
                assert set(body) <= {"policyDefault", "policyRules", "resetPolicyRules"}
                if body.get("resetPolicyRules"):
                    assert "policyRules" not in body
                    state.security["securityPolicyRules"] = {}
                else:
                    if "policyDefault" in body:
                        state.security["securityPolicyDefault"] = "medium" if body["policyDefault"] == "default" else body["policyDefault"]
                    state.security["securityPolicyRules"].update(body.get("policyRules", {}))
            self.send_json(200, state.security)
            return
        if path == "/settings/license-policy/view" and method == "GET":
            if state.license is None:
                self.send_json(404, {"error": {"message": "No license policy found for organization"}})
            else:
                self.send_json(200, {**state.license, "deny": ["computed-denied-license"]})
            return
        if path == "/settings/license-policy":
            if method == "POST":
                assert set(body) == {"allow", "warn", "monitor", "options"}
                assert all(isinstance(v, list) for v in body.values())
                assert parse_qs(parsed.query).get("merge_update") == ["false"]
                state.license = copy.deepcopy(body)
                self.send_json(200, state.license)
            else:
                # The legacy GET is an expanded catalog, not writable lists.
                self.send_json(200, {"license_policy_org_id": "default", "license_policy": {"MIT": {"allowed": True}}})
            return
        if path == "/repos" and method == "POST":
            assert set(body) <= {"slug", "name", "description", "homepage", "visibility", "archived", "default_branch", "workspace"}
            body["slug"] = body.get("slug") or re.sub(r"[^a-z0-9_.-]+", "-", body["name"].lower())
            if body["slug"] in state.repos:
                self.send_json(409, {})
                return
            repo = dict(body, id=state.uid("repo"))
            state.repos[repo["slug"]] = repo
            self.send_json(201, repo)
            return
        if path == "/repos/labels" and method == "GET":
            self.send_json(200, {"results": list(state.labels.values()), "nextPage": None})
            return
        if path == "/repos/labels" and method == "POST":
            assert set(body) == {"name"}
            label = dict(body, id=state.uid("label"), repository_ids=[])
            state.labels[label["id"]] = label
            self.send_json(201, label)
            return
        if path.startswith("/repos/labels/"):
            parts = path.split("/")
            label = state.labels.get(parts[3])
            if label is None:
                self.send_json(404, {})
                return
            if len(parts) == 5:
                assert method == "POST" and set(body) == {"repository_id"}
                ids = label["repository_ids"]
                if parts[4] == "associate" and body["repository_id"] not in ids:
                    ids.append(body["repository_id"])
                elif parts[4] == "disassociate" and body["repository_id"] in ids:
                    ids.remove(body["repository_id"])
                else:
                    raise AssertionError("unexpected membership operation")
                self.send_json(200, {"status": "ok"})
                return
            if method == "PUT":
                assert set(body) == {"name"}
                label.update(body)
            elif method == "DELETE":
                del state.labels[label["id"]]
            else:
                assert method == "GET"
            self.send_json(200, label)
            return
        if path.startswith("/repos/"):
            repo = state.repos.get(path[len("/repos/"):])
            if repo is None:
                self.send_json(404, {})
                return
            if method == "POST":
                assert "id" not in body and "slug" not in body
                if "name" in body and body["name"] != repo["name"]:
                    del state.repos[repo["slug"]]
                    repo["slug"] = re.sub(r"[^a-z0-9_.-]+", "-", body["name"].lower())
                    state.repos[repo["slug"]] = repo
                repo.update(body)
            elif method == "DELETE":
                del state.repos[repo["slug"]]
                for label in state.labels.values():
                    label["repository_ids"] = [v for v in label["repository_ids"] if v != repo["id"]]
            else:
                assert method == "GET"
            self.send_json(200, repo)
            return
        raise AssertionError(f"unhandled route: {method} {path}")


def main():
    binary = ROOT / "bin" / "terraform-provider-socket"
    if not binary.is_file():
        raise SystemExit("Build the provider first: make build")
    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        with tempfile.TemporaryDirectory(prefix="socket-tf-integration-") as directory:
            work = Path(directory)
            config_file = work / "terraform.rc"
            config_file.write_text(f'provider_installation {{\n  dev_overrides {{\n    "{ADDRESS}" = {json.dumps(str(binary.parent))}\n  }}\n  direct {{}}\n}}\n')
            env = dict(os.environ, TF_CLI_CONFIG_FILE=str(config_file), SOCKET_API_TOKEN="integration-test-token", TF_IN_AUTOMATION="1", CHECKPOINT_DISABLE="1")
            # Ignore caller CLI flags and debugging overrides that could affect results.
            for key in list(env):
                if key.startswith("TF_CLI_ARGS") or key in ("TF_REATTACH_PROVIDERS", "TF_LOG", "TF_LOG_PATH", "TF_DATA_DIR", "TF_WORKSPACE"):
                    del env[key]

            def tf(*args, expected=0):
                result = subprocess.run(["terraform", *args], cwd=work, env=env, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=120)
                if result.returncode != expected:
                    raise AssertionError(f"terraform {' '.join(args)} returned {result.returncode}, expected {expected}\n{result.stdout}")
                return result.stdout

            def config(updated=False, empty_rules=False, invalid=False):
                rules = {} if empty_rules else {"criticalCVE": "error"}
                if not updated:
                    rules["installScripts"] = "warn"
                if invalid:
                    rules["typoAlert"] = "error"
                text = f'''terraform {{
  required_providers {{
    socket = {{ source = "timothy-welsh-ramp-public/socket" }}
  }}
}}
provider "socket" {{
  base_url = "http://127.0.0.1:{server.server_port}/v0"
}}
resource "socket_security_policy" "test" {{
  organization = "test-org"
  default      = "high"
  rules        = {json.dumps(rules)}
}}
resource "socket_license_policy" "test" {{
  organization = "test-org"
  allow        = {json.dumps(["MIT"] if updated else ["MIT", "permissive"])}
  warn         = {json.dumps([] if updated else ["GPL-3.0-only"])}
  monitor      = ["Apache-2.0"]
  options      = ["toplevelOnly"]
}}
resource "socket_repository" "test" {{
  organization   = "test-org"
  name           = "{'API renamed' if updated else 'API'}"
  description    = "{'Updated' if updated else ''}"
  archived       = {str(updated).lower()}
}}
resource "socket_repository_label" "test" {{
  organization   = "test-org"
  name           = "{'critical' if updated else 'production'}"
  repository_ids = {'[]' if updated else '[socket_repository.test.id]'}
}}
'''
                (work / "main.tf").write_text(text)

            config()
            schema = json.loads(tf("providers", "schema", "-json"))
            assert len(schema["provider_schemas"][ADDRESS]["resource_schemas"]) == 5
            tf("validate", "-no-color")
            with state.lock:
                state.fail = ("POST", "*/associate")
            output = tf("apply", "-auto-approve", "-no-color", expected=1)
            assert "Label created but membership update failed" in output
            saved = json.loads(tf("show", "-json"))["values"]["root_module"]["resources"]
            saved_label = next(r for r in saved if r["address"] == "socket_repository_label.test")
            assert saved_label["values"]["id"] in state.labels
            assert len(state.labels) == 1
            tf("apply", "-auto-approve", "-no-color")
            assert len(state.labels) == 1
            print("PASS: failed label membership creation preserves identity and recovers without orphans")
            tf("plan", "-detailed-exitcode", "-no-color")
            label_id = next(iter(state.labels))
            assert state.labels[label_id]["repository_ids"] == [state.repos["api"]["id"]]
            print("PASS: create all four resources and get an empty plan")

            from acceptance import SocketAPI, Terraform, verify_data_sources
            api = SocketAPI("integration-test-token", "test-org", f"http://127.0.0.1:{server.server_port}/v0")
            event_count = len(state.events)
            lookups = verify_data_sources(api, Terraform(work, api.token), work, "readonly")
            # Missing objects must fail a lookup instead of being created or
            # silently disappearing from data-source state.
            lookup_config = json.loads((lookups / "main.tf.json").read_text())
            lookup_config["data"]["socket_repository"]["current"]["slug"] = "missing-repository"
            (lookups / "main.tf.json").write_text(json.dumps(lookup_config))
            output = Terraform(lookups, api.token).run("plan", "-no-color", expected=1)
            assert "Unable to read repository" in output and "HTTP 404" in output
            assert all(method == "GET" for method, _, _ in state.events[event_count:])
            print("PASS: data-source-only apply/plan/destroy and missing lookups issue GET requests only")

            # Invalid rule names must fail without issuing any POSTs, including reset.
            config(invalid=True)
            event_count = len(state.events)
            tf("plan", "-no-color", expected=1)
            assert not any(method == "POST" for method, _, _ in state.events[event_count:])
            print("PASS: invalid policy rule rejected before mutation")

            config(updated=True)
            tf("apply", "-auto-approve", "-no-color")
            assert "installScripts" not in state.security["securityPolicyRules"]
            assert state.license["allow"] == ["MIT"] and state.license["warn"] == []
            assert state.labels[label_id]["repository_ids"] == []
            assert state.labels[label_id]["name"] == "critical"
            assert state.repos["api-renamed"]["archived"] is True
            tf("plan", "-detailed-exitcode", "-no-color")
            print("PASS: removed rules, license entries, and label memberships converge")

            with state.lock:
                state.security["securityPolicyRules"]["installScripts"] = {"action": "ignore"}
                state.license["allow"].append("BSD-3-Clause")
                state.repos["api-renamed"]["description"] = "manual drift"
                state.labels[label_id]["repository_ids"] = [state.repos["api-renamed"]["id"]]
            tf("plan", "-detailed-exitcode", "-no-color", expected=2)
            tf("apply", "-auto-approve", "-no-color")
            tf("plan", "-detailed-exitcode", "-no-color")
            print("PASS: GET detects drift in all resources and apply repairs it")

            for resource, identifier in (
                ("socket_security_policy.test", "test-org"),
                ("socket_license_policy.test", "test-org"),
                ("socket_repository.test", "test-org/api-renamed"),
                ("socket_repository_label.test", "test-org/" + label_id),
            ):
                tf("state", "rm", resource)
                tf("import", "-no-color", resource, identifier)
            tf("plan", "-detailed-exitcode", "-no-color")
            print("PASS: import all four resources without drift")

            # Force the second policy POST to fail after a successful reset.
            config(updated=True, empty_rules=True)
            with state.lock:
                state.fail = ("POST", "/settings/security-policy")
            output = tf("apply", "-auto-approve", "-no-color", expected=1)
            assert "reset succeeded" in output
            assert state.security["securityPolicyRules"] == {}
            tf("apply", "-auto-approve", "-no-color")
            tf("plan", "-detailed-exitcode", "-no-color")
            print("PASS: partial reset/apply failure is reported and recoverable")

            # A remote repository or label 404 should plan recreation, not fail refresh.
            with state.lock:
                state.repos.clear()
                state.labels.clear()
            tf("plan", "-detailed-exitcode", "-no-color", expected=2)
            tf("apply", "-auto-approve", "-no-color")
            tf("plan", "-detailed-exitcode", "-no-color")
            print("PASS: deleted repositories and labels are recreated")

            policies = copy.deepcopy((state.security, state.license))
            event_count = len(state.events)
            tf("destroy", "-auto-approve", "-no-color")
            assert not state.repos and not state.labels
            assert (state.security, state.license) == policies
            assert not any(method == "POST" and path.startswith("/settings/") for method, path, _ in state.events[event_count:])
            print("PASS: destroy removes repos/labels and preserves organization policies")

            from triage_integration import exercise_triage
            exercise_triage(work, tf, state, server.server_port)

        # Exercise the live runner's exact lifecycle against the simulator too.
        # The acceptance CLI itself has no endpoint override and uses real Socket.
        from acceptance import AcceptanceError, SocketAPI, run_acceptance, write_configuration
        with state.lock:
            state.security = {"securityPolicyDefault": "high", "securityPolicyRules": {"installScripts": {"action": "ignore"}}}
            state.license = {"allow": ["MIT"], "warn": ["GPL-3.0-only"], "monitor": [], "options": []}
            original_policies = copy.deepcopy((state.security, state.license))
        with tempfile.TemporaryDirectory(prefix="socket-acceptance-rehearsal-") as directory:
            api = SocketAPI("integration-test-token", "test-org", f"http://127.0.0.1:{server.server_port}/v0")
            print("Rehearsing acceptance against LOCAL simulator; this is not a live Socket result", flush=True)
            run_acceptance(api, Path(directory))
        assert (state.security, state.license) == original_policies
        assert not state.repos and not state.labels
        print("PASS: acceptance runner rehearsal restores original policies and removes test resources")

        def fail_after_forgetting_state(api, terraform, directory, prefix):
            write_configuration(directory, api, prefix)
            terraform.run("apply", "-auto-approve", "-no-color")
            write_configuration(directory, api, prefix, updated=True)
            terraform.run("apply", "-auto-approve", "-no-color")
            terraform.run("state", "rm", "socket_security_policy.test", "socket_license_policy.test", "socket_repository.test", "socket_repository_label.test")
            raise AcceptanceError("injected failure after state removal")

        with tempfile.TemporaryDirectory(prefix="socket-acceptance-failure-") as directory:
            try:
                run_acceptance(api, Path(directory), exercise_fn=fail_after_forgetting_state)
            except AcceptanceError as error:
                assert str(error) == "injected failure after state removal", str(error)
            else:
                raise AssertionError("acceptance runner swallowed the test failure")
            manifest = json.loads((Path(directory) / "run.json").read_text())
            assert manifest["status"] == "failed" and manifest["cleanup_errors"] == []
        assert (state.security, state.license) == original_policies
        assert not state.repos and not state.labels
        print("PASS: failed acceptance rehearsal cleans resources missing from state and restores policies")
    finally:
        server.shutdown()
        server.server_close()
        thread.join()


if __name__ == "__main__":
    main()
