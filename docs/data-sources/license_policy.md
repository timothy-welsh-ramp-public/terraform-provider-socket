---
page_title: "socket_license_policy Data Source - Socket"
subcategory: "License policy"
description: "Reads an existing license policy without managing it. Uses the license-policy view; computed deny entries are excluded. An unconfigured policy or unsupported API generation returns an error."
---

# socket_license_policy (Data Source)

Reads an existing license policy without managing it. Uses the license-policy view; computed deny entries are excluded. An unconfigured policy or unsupported API generation returns an error.

This data source sends GET requests only. It does not take ownership of the object. Lookup failures, including HTTP 404, stop the plan; use a resource when Terraform should create or manage an object.

## Example

```terraform
data "socket_license_policy" "organization" {
  organization = "example-org"
}

output "allowed_licenses" {
  value = data.socket_license_policy.organization.allow
}
```

## Schema

### Required

- `organization` (string) — Socket organization slug.

### Read-only

- `allow` (set of string) — Allowed license identifiers, classes, or package URLs.
- `id` (string) — Identifier of the existing Socket object.
- `monitor` (set of string) — License identifiers, classes, or package URLs being monitored.
- `options` (set of string) — Current Socket license policy options.
- `warn` (set of string) — License identifiers, classes, or package URLs that produce warnings.
