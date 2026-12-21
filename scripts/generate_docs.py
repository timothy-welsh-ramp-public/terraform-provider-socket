#!/usr/bin/env python3
"""Generate Registry-style reference pages from the compiled provider schema."""
import json
import os
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
ADDRESS = "registry.terraform.io/timothy-welsh-ramp-public/socket"
RESOURCES = {
    "socket_security_policy": ("Security policy", "organization", "example-org"),
    "socket_license_policy": ("License policy", "organization", "example-org"),
    "socket_repository": ("Repositories", "service", "example-org/payments-api"),
    "socket_repository_label": ("Repository labels", "production", "example-org/label-id"),
    "socket_alert_triage": ("Alert triage", "exception", "example-org/00000000-0000-4000-8000-000000000001"),
}


def fields(block):
    lines = ["## Schema", ""]
    attributes = block["attributes"]
    for title, key in (("Required", "required"), ("Optional", "optional"), ("Read-only", "computed")):
        items = [(name, attr) for name, attr in sorted(attributes.items()) if attr.get(key) and (key != "computed" or not attr.get("optional"))]
        if not items:
            continue
        lines += [f"### {title}", ""]
        for name, attr in items:
            kind = attr["type"]
            if isinstance(kind, list):
                kind = f"{kind[0]} of {kind[1]}"
            if attr.get("sensitive"):
                kind += ", sensitive"
            lines += [f"- `{name}` ({kind}) — {attr.get('description', '')}"]
        lines += [""]
    return lines


def main():
    with tempfile.TemporaryDirectory(prefix="socket-docs-") as directory:
        work = Path(directory)
        (work / "main.tf").write_text('terraform {\n  required_providers {\n    socket = { source = "timothy-welsh-ramp-public/socket" }\n  }\n}\n')
        config = work / "terraform.rc"
        config.write_text(f'provider_installation {{\n  dev_overrides {{\n    "{ADDRESS}" = {json.dumps(str(ROOT / "bin"))}\n  }}\n  direct {{}}\n}}\n')
        env = dict(os.environ, TF_CLI_CONFIG_FILE=str(config), CHECKPOINT_DISABLE="1")
        for key in list(env):
            if key.startswith("TF_CLI_ARGS") or key in ("TF_REATTACH_PROVIDERS", "TF_LOG", "TF_LOG_PATH", "TF_DATA_DIR", "TF_WORKSPACE"):
                del env[key]
        result = subprocess.run(["terraform", "providers", "schema", "-json"], cwd=work, env=env, capture_output=True, text=True, timeout=60, check=True)
        provider = json.loads(result.stdout)["provider_schemas"][ADDRESS]
    doc = ["---", 'page_title: "Socket Provider"', 'description: "Manage Socket organization policies, alert triage, repositories, and repository labels."', "---", "", "# Socket Provider", "", provider["provider"]["block"]["description"], "", "Unofficial community provider. See the [README](../README.md) for installation, token scopes, feature availability, and policy ownership.", "", "## Example", "", "```terraform", (ROOT / "examples/provider/provider.tf").read_text().rstrip(), "```", ""]
    doc += fields(provider["provider"]["block"])
    doc += ["## Resources", ""]
    for name, (title, _, _) in RESOURCES.items():
        doc += [f"- [{name}](resources/{name.removeprefix('socket_')}.md) — {title}"]
    doc += ["", "## Data Sources", ""]
    for name, (title, _, _) in RESOURCES.items():
        doc += [f"- [{name}](data-sources/{name.removeprefix('socket_')}.md) — {title}"]
    (ROOT / "docs/index.md").write_text("\n".join(doc) + "\n")
    for name, (title, example_name, import_id) in RESOURCES.items():
        block = provider["resource_schemas"][name]["block"]
        doc = ["---", f'page_title: "{name} Resource - Socket"', f'subcategory: "{title}"', f'description: {json.dumps(block["description"])}', "---", "", f"# {name} (Resource)", "", block["description"], ""]
        if "policy" in name:
            doc += ["Manage this organization policy from one resource in one Terraform state. Import existing settings and review the complete desired policy before applying. Read [policy ownership and convergence](../../README.md#policy-ownership-and-convergence) before use.", ""]
        if name == "socket_security_policy":
            doc += ["Supported actions: `defer`, `error`, `warn`, `monitor`, `ignore`. Alert types come from the [v0 alert catalog](../../internal/socket/security_rules.go). Reset and apply are separate requests. If apply fails after reset, inspect the next plan and apply again. `rules = {}` removes all custom overrides. Destroy preserves the live policy.", ""]
        if name == "socket_license_policy":
            doc += ["All lists default to empty sets. An omitted list clears that category on apply. The deny category is determined by Socket and is not writable. Destroy preserves the live policy. The adapter reads `/settings/license-policy/view` and explicitly writes with `merge_update=false`. Computed `deny` entries are omitted from writes.", ""]
        if name == "socket_alert_triage":
            doc += ["This resource manages entries from the dashboard organization **Settings → Alert triage** page, separately from security-policy baselines and overrides. Read/import needs `triage:alerts-list`; writes also need `triage:alerts-update`. Import existing entries before applying. `force` defaults to false; set it explicitly to permit broad writes. Null wildcard enums are read as `*`; empty package namespaces remain empty strings.", "", "The API does not return a created UUID. Creation compares before/after listings and accepts only a unique new matching entry. If a POST has an uncertain outcome or UUID discovery is ambiguous, inspect the dashboard and import the entry before retrying. Updates address the existing UUID and send nulls for removed filters. Destroy deletes that entry. Other triage entries are preserved. See [alert triage](../../README.md#alert-triage) for availability and validation limits.", ""]
        if name == "socket_repository_label":
            doc += ["The membership set defaults to empty; omitted IDs are disassociated on apply. Importing a label reads its existing membership, so include every desired repository ID before applying. Changes may affect policy scope. Label-scoped policy settings are not managed by this resource.", ""]
        doc += ["## Example", "", "```terraform", (ROOT / f"examples/resources/{name}/resource.tf").read_text().rstrip(), "```", ""]
        doc += fields(block)
        doc += ["## Import", "", "```sh", f"terraform import {name}.{example_name} {import_id}", "```", ""]
        (ROOT / f"docs/resources/{name.removeprefix('socket_')}.md").write_text("\n".join(doc))

    (ROOT / "docs/data-sources").mkdir(exist_ok=True)
    for name, (title, _, _) in RESOURCES.items():
        block = provider["data_source_schemas"][name]["block"]
        doc = ["---", f'page_title: "{name} Data Source - Socket"', f'subcategory: "{title}"', f'description: {json.dumps(block["description"])}', "---", "", f"# {name} (Data Source)", "", block["description"], "", "This data source sends GET requests only. It does not take ownership of the object. Lookup failures, including HTTP 404, stop the plan; use a resource when Terraform should create or manage an object.", "", "## Example", "", "```terraform", (ROOT / f"examples/data-sources/{name}/data-source.tf").read_text().rstrip(), "```", ""]
        doc += fields(block)
        (ROOT / f"docs/data-sources/{name.removeprefix('socket_')}.md").write_text("\n".join(doc))


if __name__ == "__main__":
    main()
