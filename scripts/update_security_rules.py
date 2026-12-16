#!/usr/bin/env python3
"""Refresh the v0 alert catalog from a local copy of Socket's OpenAPI JSON."""
from datetime import date
import json
from pathlib import Path
import subprocess
import sys

spec = json.loads(Path(sys.argv[1]).read_text())
rules = spec["paths"]["/orgs/{org_slug}/settings/security-policy"]["post"]["requestBody"]["content"]["application/json"]["schema"]["properties"]["policyRules"]["properties"]
if not rules:
    raise SystemExit("Refusing to generate an empty alert catalog")
lines = [f"// Code generated from Socket v0 OpenAPI on {date.today()}. DO NOT EDIT.", "package socket", "", "// SecurityRuleNames returns the alert types supported by the v0 policy adapter.", "func SecurityRuleNames() []string {", " return []string{"]
lines += ["  " + json.dumps(name) + "," for name in sorted(rules)]
lines += [" }", "}", ""]
output = Path(__file__).resolve().parents[1] / "internal/socket/security_rules.go"
output.write_text("\n".join(lines))
subprocess.run(["gofmt", "-w", str(output)], check=True)
