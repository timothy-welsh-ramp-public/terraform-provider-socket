#!/usr/bin/env python3
"""Local live Socket acceptance tests. No CI workflow invokes this module.

Usage: make integration acceptance
Recovery: python3 scripts/acceptance.py --restore .acceptance/RUN_DIRECTORY
Credentials: process environment or the ignored repository .env.acceptance file.
"""
import argparse
from contextlib import contextmanager
from datetime import datetime, timezone
import fcntl
import json
import os
from pathlib import Path
import re
import shlex
import signal
import subprocess
import sys
from urllib.error import HTTPError, URLError
from urllib.parse import quote
from urllib.request import HTTPRedirectHandler, Request, build_opener
import uuid

ROOT = Path(__file__).resolve().parents[1]
BASE_URL = "https://api.socket.dev/v0"
ADDRESS = "registry.terraform.io/timothy-welsh-ramp-public/socket"
LICENSE_KEYS = ("allow", "warn", "monitor", "options")
ENV_KEYS = ("SOCKET_API_TOKEN", "SOCKET_ACCEPTANCE_ORGANIZATION", "SOCKET_ACCEPTANCE")
IDENTIFIER = re.compile(r"^[A-Za-z0-9_.-]+$")


class AcceptanceError(Exception):
    pass


def require(condition, message):
    if not condition:
        raise AcceptanceError(message)


def redact(text, token):
    return str(text).replace(token, "[REDACTED]") if token else str(text)


def load_settings(env=None, env_file=None):
    env = os.environ if env is None else env
    env_file = ROOT / ".env.acceptance" if env_file is None else Path(env_file)
    settings = {}
    if env_file.exists():
        require(env_file.stat().st_mode & 0o077 == 0, "Credential file must be private: chmod 600 .env.acceptance")
        for number, line in enumerate(env_file.read_text().splitlines(), 1):
            line = line.strip()
            if not line or line.startswith("#"):
                continue
            if line.startswith("export "):
                line = line[7:]
            key, separator, raw = line.partition("=")
            key = key.strip()
            require(separator and key in ENV_KEYS, f"Unsupported credential-file key on line {number}")
            try:
                parts = shlex.split(raw, comments=True)
            except ValueError:
                raise AcceptanceError(f"Invalid quoting in credential file on line {number}") from None
            require(len(parts) == 1, f"Expected one quoted or unquoted value on line {number}")
            settings[key] = parts[0]
    for key in ENV_KEYS:
        if key in env:
            settings[key] = env[key]
    require(settings.get("SOCKET_ACCEPTANCE") == "1", "Live tests are disabled. Set SOCKET_ACCEPTANCE=1 in .env.acceptance or the environment to opt in.")
    token = settings.get("SOCKET_API_TOKEN", "").strip()
    require(token and token != "replace-me" and all(33 <= ord(c) <= 126 for c in token), "Set a real SOCKET_API_TOKEN in .env.acceptance or the environment.")
    org = settings.get("SOCKET_ACCEPTANCE_ORGANIZATION", "")
    require(IDENTIFIER.fullmatch(org) and org not in (".", "..", "your-disposable-org"), "Set SOCKET_ACCEPTANCE_ORGANIZATION to a disposable Socket organization slug.")
    return {"token": token, "organization": org}


class NoRedirects(HTTPRedirectHandler):
    def redirect_request(self, *_args, **_kwargs):
        return None


class SocketAPI:
    # The CLI always uses BASE_URL. Tests inject a loopback URL explicitly in code.
    def __init__(self, token, organization, base_url=BASE_URL):
        self.token = token
        self.organization = organization
        self.base_url = base_url
        self.prefix = "/orgs/" + quote(organization, safe="")
        self.opener = build_opener(NoRedirects())

    def request(self, method, path, payload=None, missing_ok=False):
        data = None if payload is None else json.dumps(payload).encode()
        request = Request(self.base_url + self.prefix + path, data=data, method=method, headers={
            "Authorization": "Bearer " + self.token,
            "Content-Type": "application/json", "Accept": "application/json",
            "User-Agent": "terraform-provider-socket-acceptance",
        })
        try:
            with self.opener.open(request, timeout=60) as response:
                raw = response.read(8 * 1024 * 1024 + 1)
        except HTTPError as error:
            status = error.code
            error.close()
            if missing_ok and status == 404:
                return None
            raise AcceptanceError(f"Socket {method} {path.split('?')[0]} returned HTTP {status}; response body omitted") from None
        except (URLError, TimeoutError, OSError):
            raise AcceptanceError(f"Socket {method} {path.split('?')[0]} failed; request outcome may be unknown") from None
        require(len(raw) <= 8 * 1024 * 1024, "Socket response exceeded the acceptance runner's size limit")
        if not raw:
            return None
        try:
            return json.loads(raw)
        except (ValueError, UnicodeDecodeError):
            raise AcceptanceError("Socket returned a non-JSON response") from None

    def security(self):
        result = self.request("GET", "/settings/security-policy?custom_rules_only=true")
        validate_security(result)
        return result

    def license(self):
        result = self.request("GET", "/settings/license-policy/view", missing_ok=True)
        require(result is not None, "License-policy view returned HTTP 404. The organization may have no configured license policy (or may use an unsupported API generation). Save an explicit license policy in the disposable organization before rerunning acceptance. This suite cannot restore an unconfigured/inherited policy because the API has no documented delete/reset operation.")
        validate_license(result)
        # The view also contains computed deny entries; never POST those back.
        return {key: result[key] for key in LICENSE_KEYS}

    def labels(self):
        page, visited, labels = 1, set(), []
        while page is not None:
            require(isinstance(page, int) and page >= 1 and page not in visited and len(visited) < 1000, "Invalid label-list pagination")
            visited.add(page)
            result = self.request("GET", f"/repos/labels?per_page=100&page={page}")
            require(isinstance(result, dict) and isinstance(result.get("results"), list) and "nextPage" in result, "Unrecognized label-list response")
            require(all(isinstance(label, dict) and isinstance(label.get("id"), str) and isinstance(label.get("name"), str) for label in result["results"]), "Unrecognized label record")
            labels.extend(result["results"])
            next_page = result["nextPage"]
            require(next_page is None or (type(next_page) is int and next_page >= 0), "Invalid label-list pagination")
            # Accept both the schema default 0 and null as the final page.
            page = None if next_page in (None, 0) else next_page
        return labels


def validate_security(policy):
    require(isinstance(policy, dict) and policy.get("securityPolicyDefault") in ("low", "medium", "high") and isinstance(policy.get("securityPolicyRules"), dict), "Cannot snapshot this security-policy response; check the organization's API generation.")
    for rule in policy["securityPolicyRules"].values():
        require(isinstance(rule, dict) and rule.get("action") in ("defer", "error", "warn", "monitor", "ignore"), "Cannot snapshot an unrecognized security rule")


def validate_license(policy):
    require(isinstance(policy, dict) and all(isinstance(policy.get(k), list) and all(isinstance(v, str) for v in policy[k]) for k in LICENSE_KEYS), "Cannot safely round-trip this license-policy view: allow, warn, monitor, and options must be string arrays.")


def canonical_license(policy):
    return {k: sorted(policy[k]) for k in LICENSE_KEYS}


def security_values(policy):
    return {k: policy[k] for k in ("securityPolicyDefault", "securityPolicyRules")}


def save_private(path, value):
    # Policy snapshots and state can contain private organization configuration.
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w") as stream:
        json.dump(value, stream, indent=2)
        stream.write("\n")


def restore_policies(api, snapshots):
    errors = []
    # Try both restorations even if one fails. Never infer defaults on failure.
    try:
        original = snapshots["security"]
        validate_security(original)
        api.request("POST", "/settings/security-policy?custom_rules_only=true", {"resetPolicyRules": True})
        api.request("POST", "/settings/security-policy?custom_rules_only=true", {
            "policyDefault": original["securityPolicyDefault"], "policyRules": original["securityPolicyRules"],
        })
        require(security_values(api.security()) == security_values(original), "Security policy restoration did not converge")
    except Exception as error:
        errors.append("security restoration: " + redact(error, api.token))
    try:
        original = snapshots["license"]
        validate_license(original)
        api.request("POST", "/settings/license-policy?merge_update=false", {k: original[k] for k in LICENSE_KEYS})
        require(canonical_license(api.license()) == canonical_license(original), "License policy restoration did not converge")
    except Exception as error:
        errors.append("license restoration: " + redact(error, api.token))
    return errors


class Terraform:
    def __init__(self, directory, token):
        self.directory = Path(directory)
        self.token = token
        self.counter = 0
        cli_config = self.directory / "terraform.rc"
        cli_config.write_text(f'provider_installation {{\n  dev_overrides {{\n    "{ADDRESS}" = {json.dumps(str(ROOT / "bin"))}\n  }}\n  direct {{}}\n}}\n')
        self.env = dict(os.environ)
        for key in list(self.env):
            if key.startswith(("TF_CLI_ARGS", "TF_LOG", "TF_VAR_")) or key in ("TF_REATTACH_PROVIDERS", "TF_DATA_DIR", "TF_WORKSPACE", "TF_PLUGIN_CACHE_DIR"):
                del self.env[key]
        self.env.update(TF_CLI_CONFIG_FILE=str(cli_config), SOCKET_API_TOKEN=token, TF_IN_AUTOMATION="1", TF_INPUT="0", CHECKPOINT_DISABLE="1")

    def run(self, *args, expected=0):
        self.counter += 1
        try:
            result = subprocess.run(["terraform", *args], cwd=self.directory, env=self.env, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=300)
        except subprocess.TimeoutExpired:
            raise AcceptanceError("Terraform timed out; cleanup will be attempted and recovery files retained") from None
        output = redact(result.stdout, self.token)
        log = self.directory / f"terraform-{self.counter:03d}.log"
        fd = os.open(log, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
        with os.fdopen(fd, "w") as stream:
            stream.write(output)
        require(result.returncode == expected, f"Terraform {args[0]} returned {result.returncode}, expected {expected}. See {log}; output is redacted.")
        return output


def desired_values(updated):
    return {
        "security": {"securityPolicyDefault": "low" if updated else "medium", "securityPolicyRules": {"criticalCVE": {"action": "warn"}} if updated else {"criticalCVE": {"action": "error"}, "installScripts": {"action": "warn"}}},
        "license": {"allow": ["MIT"] if updated else ["permissive", "pkg:npm/socket-terraform-acceptance@1.0.0"], "warn": [] if updated else ["GPL-3.0-only"], "monitor": [] if updated else ["AGPL-3.0-only"], "options": ["applyToUnidentified"] if updated else ["toplevelOnly"]},
    }


def write_configuration(directory, api, prefix, updated=False):
    values = desired_values(updated)
    org = json.dumps(api.organization)
    name = prefix + ("-updated" if updated else "")
    rules = {name: rule["action"] for name, rule in values["security"]["securityPolicyRules"].items()}
    config = f'''terraform {{
  required_providers {{
    socket = {{ source = "timothy-welsh-ramp-public/socket" }}
  }}
}}
provider "socket" {{
  base_url = {json.dumps(api.base_url)}
}}
resource "socket_security_policy" "test" {{
  organization = {org}
  default = {json.dumps(values["security"]["securityPolicyDefault"])}
  rules = {json.dumps(rules)}
}}
resource "socket_license_policy" "test" {{
  organization = {org}
  allow = {json.dumps(values["license"]["allow"])}
  warn = {json.dumps(values["license"]["warn"])}
  monitor = {json.dumps(values["license"]["monitor"])}
  options = {json.dumps(values["license"]["options"])}
}}
resource "socket_repository" "test" {{
  organization = {org}
  name = "{name}"
  description = "{'updated' if updated else 'created'} by local Terraform acceptance tests"
  archived = {str(updated).lower()}
}}
resource "socket_repository_label" "test" {{
  organization = {org}
  name = "{name}-label"
  repository_ids = {'[]' if updated else '[socket_repository.test.id]'}
}}
'''
    (Path(directory) / "main.tf").write_text(config)


def verify(api, prefix, updated):
    desired = desired_values(updated)
    require(security_values(api.security()) == desired["security"], "Live security overrides do not match Terraform configuration")
    require(canonical_license(api.license()) == canonical_license(desired["license"]), "Live license-policy lists do not match configuration (class/PURL round-trip failed)")
    repo = api.request("GET", "/repos/" + prefix + ("-updated" if updated else ""))
    require(isinstance(repo, dict) and isinstance(repo.get("id"), str) and repo["id"], "Repository has no ID")
    name = prefix + ("-updated" if updated else "")
    require(repo.get("name") == name and repo.get("description") == ("updated" if updated else "created") + " by local Terraform acceptance tests" and repo.get("archived") is updated, "Live repository metadata did not converge")
    labels = [label for label in api.labels() if label["name"] == name + "-label"]
    require(len(labels) == 1, "Expected exactly one test label")
    label = api.request("GET", "/repos/labels/" + quote(labels[0]["id"], safe=""))
    require(set(label.get("repository_ids", [])) == (set() if updated else {repo["id"]}), "Live label membership did not converge")
    return repo["id"], label["id"]


def cleanup_resources(api, prefix):
    errors = []
    try:
        for label in api.labels():
            if label["name"] in (prefix + "-label", prefix + "-updated-label"):
                api.request("DELETE", "/repos/labels/" + quote(label["id"], safe=""), missing_ok=True)
        require(not any(label["name"] in (prefix + "-label", prefix + "-updated-label") for label in api.labels()), "Test label cleanup did not converge")
    except Exception as error:
        errors.append("label cleanup: " + redact(error, api.token))
    # A rename changes the remote slug, even if Terraform failed before saving it.
    for slug in (prefix, prefix + "-updated"):
        try:
            repo = api.request("GET", "/repos/" + slug, missing_ok=True)
            if repo is not None:
                require(repo.get("name") in (prefix, prefix + "-updated"), "Refusing to delete a repository with an unexpected name")
                api.request("DELETE", "/repos/" + slug, missing_ok=True)
            require(api.request("GET", "/repos/" + slug, missing_ok=True) is None, "Test repository cleanup did not converge")
        except Exception as error:
            errors.append("repository cleanup: " + redact(error, api.token))
    return errors


def verify_data_sources(api, terraform, directory, phase):
    # A separate configuration contains no managed resources, so these lookups
    # cannot take ownership of the policies or other objects under test.
    resources = json.loads(terraform.run("show", "-json"))["values"]["root_module"]["resources"]
    expected = {resource["type"]: resource["values"] for resource in resources if resource["mode"] == "managed"}
    lookups = Path(directory) / ("lookups-" + phase)
    lookups.mkdir(mode=0o700)
    config = {"terraform": {"required_providers": {"socket": {"source": "timothy-welsh-ramp-public/socket"}}},
              "provider": {"socket": {"base_url": api.base_url}}, "data": {}, "output": {"observed": {"value": {}}}}
    for kind in ("socket_security_policy", "socket_license_policy", "socket_repository", "socket_repository_label"):
        lookup = {"organization": api.organization}
        if kind == "socket_repository":
            lookup["slug"] = expected[kind]["slug"]
        if kind == "socket_repository_label":
            lookup["label_id"] = expected[kind]["id"]
        config["data"][kind] = {"current": lookup}
        config["output"]["observed"]["value"][kind] = "${data." + kind + ".current}"
    save_private(lookups / "main.tf.json", config)
    reader = Terraform(lookups, api.token)
    reader.run("validate", "-no-color")
    reader.run("apply", "-auto-approve", "-no-color")
    reader.run("plan", "-detailed-exitcode", "-no-color")
    observed = json.loads(reader.run("output", "-json"))["observed"]["value"]
    observed["socket_repository_label"].pop("label_id")
    require(observed == expected, "Data-source lookups did not match the independently verified resources")
    reader.run("destroy", "-auto-approve", "-no-color")
    print("PASS: all four data sources read existing objects (" + phase + ")", flush=True)
    return lookups


def exercise(api, terraform, directory, prefix):
    write_configuration(directory, api, prefix)
    terraform.run("validate", "-no-color")
    terraform.run("apply", "-auto-approve", "-no-color")
    terraform.run("plan", "-detailed-exitcode", "-no-color")
    repo_id, label_id = verify(api, prefix, False)
    print("PASS: create all four resources and verify them through Socket GET", flush=True)
    verify_data_sources(api, terraform, directory, "created")

    write_configuration(directory, api, prefix, updated=True)
    terraform.run("apply", "-auto-approve", "-no-color")
    terraform.run("plan", "-detailed-exitcode", "-no-color")
    require(verify(api, prefix, True) == (repo_id, label_id), "Updates unexpectedly replaced a repository or label")
    print("PASS: rule/license removal, repository update, and label disassociation converge", flush=True)
    verify_data_sources(api, terraform, directory, "updated")

    api.request("POST", "/settings/security-policy?custom_rules_only=true", {"policyRules": {"criticalCVE": {"action": "ignore"}}})
    drifted = desired_values(True)["license"]
    drifted["allow"].append("BSD-3-Clause")
    api.request("POST", "/settings/license-policy?merge_update=false", drifted)
    api.request("POST", "/repos/" + prefix + "-updated", {"description": "acceptance drift"})
    api.request("POST", "/repos/labels/" + quote(label_id, safe="") + "/associate", {"repository_id": repo_id})
    terraform.run("plan", "-detailed-exitcode", "-no-color", expected=2)
    terraform.run("apply", "-auto-approve", "-no-color")
    terraform.run("plan", "-detailed-exitcode", "-no-color")
    verify(api, prefix, True)
    print("PASS: REST API drift is detected and repaired", flush=True)

    for resource, identifier in (
        ("socket_security_policy.test", api.organization),
        ("socket_license_policy.test", api.organization),
        ("socket_repository.test", api.organization + "/" + prefix + "-updated"),
        ("socket_repository_label.test", api.organization + "/" + label_id),
    ):
        terraform.run("state", "rm", resource)
        terraform.run("import", "-no-color", resource, identifier)
    terraform.run("plan", "-detailed-exitcode", "-no-color")
    print("PASS: import all four resources with an empty plan", flush=True)

    terraform.run("destroy", "-auto-approve", "-no-color")
    require(all(api.request("GET", "/repos/" + slug, missing_ok=True) is None for slug in (prefix, prefix + "-updated")), "Terraform destroy left the test repository")
    require(api.request("GET", "/repos/labels/" + quote(label_id, safe=""), missing_ok=True) is None, "Terraform destroy left the test label")
    require(security_values(api.security()) == desired_values(True)["security"], "Policy destroy changed the live security policy")
    require(canonical_license(api.license()) == canonical_license(desired_values(True)["license"]), "Policy destroy changed the live license policy")
    print("PASS: destroy deletes test resources and retains organization policies", flush=True)


def run_acceptance(api, directory, prefix=None, exercise_fn=exercise):
    directory = Path(directory)
    prefix = prefix or "tfacc-" + uuid.uuid4().hex[:12]
    require(re.fullmatch(r"tfacc-[0-9a-f]{12}", prefix), "Invalid test resource prefix")
    snapshots = {"security": api.security(), "license": api.license()}
    # Preflight every discovery route used for cleanup before changing policy.
    require(all(api.request("GET", "/repos/" + slug, missing_ok=True) is None for slug in (prefix, prefix + "-updated")), "Test repository already exists")
    require(not any(label["name"] in (prefix + "-label", prefix + "-updated-label") for label in api.labels()), "Test label already exists")
    save_private(directory / "policies-before.json", snapshots)
    manifest = {"organization": api.organization, "base_url": api.base_url, "prefix": prefix, "status": "running"}
    save_private(directory / "run.json", manifest)
    terraform = Terraform(directory, api.token)
    failed, cleanup_errors = None, []
    try:
        exercise_fn(api, terraform, directory, prefix)
    except BaseException as error:
        failed = error
    finally:
        # Terraform state may have been removed for import, or creation may have
        # timed out before recording an ID. Also clean up by unique test names.
        try:
            terraform.run("destroy", "-auto-approve", "-no-color")
        except Exception as error:
            cleanup_errors.append("Terraform cleanup: " + redact(error, api.token))
        cleanup_errors.extend(cleanup_resources(api, prefix))
        cleanup_errors.extend(restore_policies(api, snapshots))
        manifest["status"] = "cleanup-failed" if cleanup_errors else ("failed" if failed is not None else "passed")
        manifest["cleanup_errors"] = cleanup_errors
        manifest["failure"] = None if failed is None else redact(str(failed) or type(failed).__name__, api.token)
        save_private(directory / "run.json", manifest)
    if cleanup_errors:
        raise AcceptanceError("Cleanup/restoration needs attention: " + "; ".join(cleanup_errors) + f". Recovery files: {directory}") from failed
    if failed is not None:
        raise failed
    print("PASS: original security and license policies restored and verified", flush=True)


@contextmanager
def local_lock(root):
    root.mkdir(mode=0o700, parents=True, exist_ok=True)
    os.chmod(root, 0o700)
    with open(root / "run.lock", "a") as stream:
        try:
            fcntl.flock(stream, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise AcceptanceError("Another local acceptance run holds the lock") from None
        try:
            yield
        finally:
            fcntl.flock(stream, fcntl.LOCK_UN)


def recover(api, directory):
    manifest = json.loads((directory / "run.json").read_text())
    require(manifest.get("organization") == api.organization and manifest.get("base_url") == api.base_url, "Recovery organization/API does not match the configured credentials")
    prefix = manifest.get("prefix", "")
    require(re.fullmatch(r"tfacc-[0-9a-f]{12}", prefix), "Invalid recovery resource prefix")
    snapshots = json.loads((directory / "policies-before.json").read_text())
    validate_security(snapshots.get("security"))
    validate_license(snapshots.get("license"))
    errors = cleanup_resources(api, prefix) + restore_policies(api, snapshots)
    require(not errors, "Recovery incomplete: " + "; ".join(errors))
    manifest.update(status="recovered", cleanup_errors=[])
    save_private(directory / "run.json", manifest)
    print("Original policies restored; test resources removed.", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--restore", type=Path, metavar="RUN_DIRECTORY", help="Restore saved policies and remove this run's test resources")
    args = parser.parse_args()
    settings = load_settings()
    try:
        run_command(args, settings)
    except (Exception, KeyboardInterrupt) as error:
        message = str(error) or "Acceptance run interrupted"
        raise AcceptanceError(redact(message, settings["token"])) from None


def run_command(args, settings):
    require(args.restore is not None or (ROOT / "bin/terraform-provider-socket").is_file(), "Build the provider first: make build")
    api = SocketAPI(settings["token"], settings["organization"])
    root = ROOT / ".acceptance"
    with local_lock(root):
        if args.restore is not None:
            directory = args.restore.resolve()
            require(directory.parent == root.resolve(), "Recovery directory must be a run directly inside .acceptance/")
            recover(api, directory)
        else:
            stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
            directory = root / (stamp + "-" + uuid.uuid4().hex[:8])
            directory.mkdir(mode=0o700)
            print(f"Live acceptance organization: {api.organization}; private recovery files: {directory}", flush=True)
            run_acceptance(api, directory)


def interrupted(_signum, _frame):
    raise KeyboardInterrupt("Acceptance run interrupted; attempting cleanup")


if __name__ == "__main__":
    old_umask = os.umask(0o077)
    signal.signal(signal.SIGTERM, interrupted)
    token = ""
    try:
        # Do not echo credentials or let exception tracebacks expose HTTP state.
        token = os.environ.get("SOCKET_API_TOKEN", "")
        main()
    except (Exception, KeyboardInterrupt) as error:
        print("Acceptance failed: " + redact(error, token), file=sys.stderr)
        sys.exit(1)
    finally:
        os.umask(old_umask)
