---
page_title: "socket_repository Data Source - Socket"
subcategory: "Repositories"
description: "Looks up an existing Socket repository by organization and current slug. Reads metadata without managing the repository. A missing repository returns an error."
---

# socket_repository (Data Source)

Looks up an existing Socket repository by organization and current slug. Reads metadata without managing the repository. A missing repository returns an error.

This data source sends GET requests only. It does not take ownership of the object. Lookup failures, including HTTP 404, stop the plan; use a resource when Terraform should create or manage an object.

## Example

```terraform
data "socket_repository" "service" {
  organization = "example-org"
  slug         = "payments-api"
}

output "repository_id" {
  value = data.socket_repository.service.id
}
```

## Schema

### Required

- `organization` (string) — Socket organization slug.
- `slug` (string) — Current Socket repository slug. Renaming a repository changes its slug.

### Read-only

- `archived` (bool) — Whether the repository is archived.
- `default_branch` (string) — Default branch name.
- `description` (string) — Repository description.
- `homepage` (string) — Repository homepage URL.
- `id` (string) — Identifier of the existing Socket object.
- `name` (string) — Repository display name.
- `visibility` (string) — Repository visibility: private or public.
- `workspace` (string) — Repository workspace.
