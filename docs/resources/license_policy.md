---
page_title: "socket_license_policy Resource - Socket"
subcategory: "License policy"
description: "Authoritatively manages the configured license policy. Unlisted licenses are denied by Socket. Reads the license-policy view and writes with merge_update=false. Destroy leaves the live policy in place."
---

# socket_license_policy (Resource)

Authoritatively manages the configured license policy. Unlisted licenses are denied by Socket. Reads the license-policy view and writes with merge_update=false. Destroy leaves the live policy in place.

Manage this organization policy from one resource in one Terraform state. Import existing settings and review the complete desired policy before applying. Read [policy ownership and convergence](../../README.md#policy-ownership-and-convergence) before use.

All lists default to empty sets. An omitted list clears that category on apply. The deny category is determined by Socket and is not writable. Destroy preserves the live policy. The adapter uses the deprecated raw GET because the replacement `/view` endpoint is documented as a saturated policy view. Live round-trip validation remains a release prerequisite.

## Example

```terraform
resource "socket_license_policy" "organization" {
  organization = "example-org"
  allow        = ["MIT", "Apache-2.0"]
  warn         = ["GPL-3.0-only"]
  monitor      = []
  options      = ["toplevelOnly"]
}
```

## Schema

### Required

- `organization` (string) — Socket organization slug. Changing this creates a new resource.

### Optional

- `allow` (set of string) — Allowed license identifiers, license classes, or package URLs. Defaults to an empty set and replaces the complete list.
- `monitor` (set of string) — License identifiers, classes, or package URLs to monitor. Defaults to an empty set and replaces the complete list.
- `options` (set of string) — Socket license policy options, for example toplevelOnly or applyToUnidentified. Defaults to an empty set and replaces the complete list.
- `warn` (set of string) — License identifiers, classes, or package URLs that produce warnings. Defaults to an empty set and replaces the complete list.

### Read-only

- `id` (string) — Resource identifier.

## Import

```sh
terraform import socket_license_policy.organization example-org
```
