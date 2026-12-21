---
page_title: "socket_alert_triage Resource - Socket"
subcategory: "Alert triage"
description: "Manages one organization alert-triage rule from the dashboard triage settings. Imports use organization/uuid. Updates and deletes affect only this UUID, preserving other triage entries."
---

# socket_alert_triage (Resource)

Manages one organization alert-triage rule from the dashboard triage settings. Imports use organization/uuid. Updates and deletes affect only this UUID, preserving other triage entries.

This resource manages entries from the dashboard organization **Settings → Alert triage** page, separately from security-policy baselines and overrides. Read/import needs `triage:alerts-list`; writes also need `triage:alerts-update`. Import existing entries before applying. `force` defaults to false; set it explicitly to permit broad writes. Null wildcard enums are read as `*`; empty package namespaces remain empty strings.

The API does not return a created UUID. Creation compares before/after listings and accepts only a unique new matching entry. If a POST has an uncertain outcome or UUID discovery is ambiguous, inspect the dashboard and import the entry before retrying. Updates address the existing UUID and send nulls for removed filters. Destroy deletes that entry. Other triage entries are preserved. See [alert triage](../../README.md#alert-triage) for availability and validation limits.

## Example

```terraform
resource "socket_alert_triage" "exception" {
  organization    = "example-org"
  package_type    = "npm"
  package_name    = "example-package"
  package_version = "1.*"
  alert_type      = "highCVE"
  state           = "warn"
  note            = "Temporary exception while upgrading."
}
```

## Schema

### Required

- `organization` (string) — Socket organization slug. Changing this creates a new resource.
- `state` (string) — Triage action: block, ignore, inherit, monitor, or warn.

### Optional

- `alert_key` (string) — Specific alert key. Null matches any key.
- `alert_type` (string) — Alert type, for example criticalCVE. Null matches any alert type.
- `cve_or_ghsa_id` (string) — CVE or GHSA identifier. Null matches any identifier.
- `cvss_score_cmp` (string) — CVSS comparison, for example >=7.5. Null applies no comparison.
- `fix_available` (string) — Match fix availability: available, unavailable, or * for any.
- `force` (bool) — Permit broad writes through the API force parameter. Set explicitly when a rule lacks a specific alert key or granular package filters. This is a local write control, not a server setting.
- `kevs` (string) — Match CISA KEV status: exist, none, or * for any.
- `note` (string) — Explanation for the triage action.
- `package_name` (string) — Package name. Null or * matches any name.
- `package_namespace` (string) — Package namespace or scope. Null or * is a wildcard; an empty string is preserved for unscoped packages.
- `package_type` (string) — Package ecosystem, for example npm or pypi. Null or * matches any ecosystem.
- `package_version` (string) — Package version; a trailing * matches a version prefix. Null matches any version.
- `patch_available` (string) — Match paid Socket Patches access: available, unavailable, or * for any.
- `reachability` (string) — Match reachable, unreachable, other, or * for any.

### Read-only

- `id` (string) — Resource identifier.

## Import

```sh
terraform import socket_alert_triage.exception example-org/00000000-0000-4000-8000-000000000001
```
