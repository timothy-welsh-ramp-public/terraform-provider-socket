---
page_title: "socket_repository_label Data Source - Socket"
subcategory: "Repository labels"
description: "Looks up an existing repository label by organization and label ID. Reads its name and membership without managing either. A missing label returns an error."
---

# socket_repository_label (Data Source)

Looks up an existing repository label by organization and label ID. Reads its name and membership without managing either. A missing label returns an error.

This data source sends GET requests only. It does not take ownership of the object. Lookup failures, including HTTP 404, stop the plan; use a resource when Terraform should create or manage an object.

## Example

```terraform
data "socket_repository_label" "production" {
  organization = "example-org"
  label_id     = "1234"
}

output "repository_ids" {
  value = data.socket_repository_label.production.repository_ids
}
```

## Schema

### Required

- `label_id` (string) — Socket repository label ID.
- `organization` (string) — Socket organization slug.

### Read-only

- `id` (string) — Identifier of the existing Socket object.
- `name` (string) — Repository label name.
- `repository_ids` (set of string) — Socket repository UUIDs associated with this label.
