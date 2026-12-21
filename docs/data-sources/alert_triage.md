---
page_title: "socket_alert_triage Data Source - Socket"
subcategory: "Alert triage"
description: "Reads one existing organization alert-triage rule by UUID without modifying it."
---

# socket_alert_triage (Data Source)

Reads one existing organization alert-triage rule by UUID without modifying it.

This data source sends GET requests only. It does not take ownership of the object. Lookup failures, including HTTP 404, stop the plan; use a resource when Terraform should create or manage an object.

## Example

```terraform
data "socket_alert_triage" "existing" {
  organization = "example-org"
  id           = "00000000-0000-4000-8000-000000000001"
}
```

## Schema

### Required

- `id` (string) — Existing alert-triage UUID.
- `organization` (string) — Socket organization slug.

### Read-only

- `alert_key` (string) — Specific alert key. Null matches any key.
- `alert_type` (string) — Alert type, for example criticalCVE. Null matches any alert type.
- `cve_or_ghsa_id` (string) — CVE or GHSA identifier. Null matches any identifier.
- `cvss_score_cmp` (string) — CVSS comparison, for example >=7.5. Null applies no comparison.
- `fix_available` (string) — Match fix availability: available, unavailable, or * for any.
- `kevs` (string) — Match CISA KEV status: exist, none, or * for any.
- `note` (string) — Explanation for the triage action.
- `package_name` (string) — Package name. Null or * matches any name.
- `package_namespace` (string) — Package namespace or scope. Null or * is a wildcard; an empty string is preserved for unscoped packages.
- `package_type` (string) — Package ecosystem, for example npm or pypi. Null or * matches any ecosystem.
- `package_version` (string) — Package version; a trailing * matches a version prefix. Null matches any version.
- `patch_available` (string) — Match paid Socket Patches access: available, unavailable, or * for any.
- `reachability` (string) — Match reachable, unreachable, other, or * for any.
- `state` (string) — Current triage action.
