---
page_title: "socket_repository_label Resource - Socket"
subcategory: "Repository labels"
description: "Manages a repository label and its complete repository membership. Membership changes can affect any policies scoped by the label."
---

# socket_repository_label (Resource)

Manages a repository label and its complete repository membership. Membership changes can affect any policies scoped by the label.

The membership set defaults to empty; omitted IDs are disassociated on apply. Importing a label reads its existing membership, so include every desired repository ID before applying. Changes may affect policy scope. Label-scoped policy settings are not managed by this resource.

## Example

```terraform
resource "socket_repository_label" "production" {
  organization = "example-org"
  name         = "production"

  # Socket repository UUIDs, not source repository names or Socket slugs.
  repository_ids = [socket_repository.service.id]
}
```

## Schema

### Required

- `name` (string) — Label name.
- `organization` (string) — Socket organization slug. Changing this creates a new resource.

### Optional

- `repository_ids` (set of string) — Authoritative set of Socket repository IDs associated with this label. Defaults to no repositories. IDs differ from repository slugs.

### Read-only

- `id` (string) — Resource identifier.

## Import

```sh
terraform import socket_repository_label.production example-org/label-id
```
