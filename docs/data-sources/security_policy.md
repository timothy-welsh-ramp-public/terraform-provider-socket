---
page_title: "socket_security_policy Data Source - Socket"
subcategory: "Security policy"
description: "Reads the organization's security baseline and custom rules without managing or modifying its policy."
---

# socket_security_policy (Data Source)

Reads the organization's security baseline and custom rules without managing or modifying its policy.

This data source sends GET requests only. It does not take ownership of the object. Lookup failures, including HTTP 404, stop the plan; use a resource when Terraform should create or manage an object.

## Example

```terraform
data "socket_security_policy" "organization" {
  organization = "example-org"
}

output "security_rules" {
  value = data.socket_security_policy.organization.rules
}
```

## Schema

### Required

- `organization` (string) — Socket organization slug.

### Read-only

- `default` (string) — Current security baseline: low, medium, or high.
- `id` (string) — Identifier of the existing Socket object.
- `rules` (map of string) — Custom alert type overrides and their actions. Inherited rules are excluded.
