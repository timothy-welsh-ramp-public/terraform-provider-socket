---
page_title: "socket_repository Resource - Socket"
subcategory: "Repositories"
description: "Manages a repository in Socket. Destroy removes it from Socket; scans may recreate it. The source repository is unaffected."
---

# socket_repository (Resource)

Manages a repository in Socket. Destroy removes it from Socket; scans may recreate it. The source repository is unaffected.

## Example

```terraform
resource "socket_repository" "service" {
  organization   = "example-org"
  name           = "Payments API"
  description    = "Payments service"
  homepage       = "https://github.com/example-org/payments-api"
  visibility     = "private"
  archived       = false
  default_branch = "main"
  workspace      = "services"
}
```

## Schema

### Required

- `name` (string) — Repository display name.
- `organization` (string) — Socket organization slug. Changing this creates a new resource.

### Optional

- `archived` (bool) — Whether the repository is archived.
- `default_branch` (string) — Default branch name.
- `description` (string) — Repository description.
- `homepage` (string) — Repository homepage URL.
- `visibility` (string) — Repository visibility: private or public.
- `workspace` (string) — Repository workspace.

### Read-only

- `id` (string) — Resource identifier.
- `slug` (string) — Current Socket repository slug, derived from the name. Socket changes this value when the repository is renamed.

## Import

```sh
terraform import socket_repository.service example-org/payments-api
```
