---
page_title: "socket_security_policy Resource - Socket"
subcategory: "Security policy"
description: "Authoritatively manages all custom security policy rules for one organization. Writes reset overrides before applying the desired rules; these requests are not atomic. Destroy leaves the live policy in place."
---

# socket_security_policy (Resource)

Authoritatively manages all custom security policy rules for one organization. Writes reset overrides before applying the desired rules; these requests are not atomic. Destroy leaves the live policy in place.

Manage this organization policy from one resource in one Terraform state. Import existing settings and review the complete desired policy before applying. Read [policy ownership and convergence](../../README.md#policy-ownership-and-convergence) before use.

Supported actions: `defer`, `error`, `warn`, `monitor`, `ignore`. Alert types come from the [v0 alert catalog](../../internal/socket/security_rules.go). Reset and apply are separate requests. If apply fails after reset, inspect the next plan and apply again. `rules = {}` removes all custom overrides. Destroy preserves the live policy.

## Example

```terraform
resource "socket_security_policy" "organization" {
  organization = "example-org"
  default      = "medium"

  # This is the COMPLETE set of custom rules. Omitted overrides are removed.
  rules = {
    criticalCVE    = "error"
    installScripts = "warn"
  }
}
```

## Schema

### Required

- `organization` (string) — Socket organization slug. Changing this creates a new resource.
- `rules` (map of string) — Complete map of custom alert type to action: defer, error, warn, monitor, or ignore. An empty map resets all overrides. Omitting a previously managed rule removes its override.

### Optional

- `default` (string) — Baseline policy: low, medium, or high. Defaults to medium. Use an explicit baseline; the API value default does not round-trip.

### Read-only

- `id` (string) — Resource identifier.

## Import

```sh
terraform import socket_security_policy.organization example-org
```
