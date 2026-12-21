---
page_title: "Socket Provider"
description: "Manage Socket organization policies, alert triage, repositories, and repository labels."
---

# Socket Provider

Manage Socket organization policies, repositories, and repository labels.

Unofficial community provider. See the [README](../README.md) for installation, token scopes, feature availability, and policy ownership.

## Example

```terraform
terraform {
  required_providers {
    socket = {
      source = "timothy-welsh-ramp-public/socket"
    }
  }
}

# Set SOCKET_API_TOKEN in the environment.
provider "socket" {}
```

## Schema

### Optional

- `api_token` (string, sensitive) — Socket organization API token. Defaults to SOCKET_API_TOKEN. Prefer the environment variable to keep credentials out of configuration.
- `base_url` (string) — Socket API base URL. Defaults to https://api.socket.dev/v0. Override for testing or a compatible API proxy.

## Resources

- [socket_security_policy](resources/security_policy.md) — Security policy
- [socket_license_policy](resources/license_policy.md) — License policy
- [socket_repository](resources/repository.md) — Repositories
- [socket_repository_label](resources/repository_label.md) — Repository labels
- [socket_alert_triage](resources/alert_triage.md) — Alert triage

## Data Sources

- [socket_security_policy](data-sources/security_policy.md) — Security policy
- [socket_license_policy](data-sources/license_policy.md) — License policy
- [socket_repository](data-sources/repository.md) — Repositories
- [socket_repository_label](data-sources/repository_label.md) — Repository labels
- [socket_alert_triage](data-sources/alert_triage.md) — Alert triage
