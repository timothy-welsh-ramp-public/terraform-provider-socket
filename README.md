# Terraform Provider for Socket

An unofficial Terraform provider for Socket organization security policies, license
policies, repositories, and repository labels. Built with the Terraform Plugin
Framework and Socket's v0 REST API.

This is an initial implementation, tested against a local API simulator. It has
**not been validated against a live Socket organization**, released, or published
to the Terraform Registry. The source address below is the intended address for
this repository; use the development installation instructions until a release
exists.

## Resources

| Resource | Manages | Import ID |
| --- | --- | --- |
| `socket_security_policy` | Organization baseline and all custom alert rules | `organization` |
| `socket_license_policy` | Complete allow, warn, monitor, and options lists | `organization` |
| `socket_repository` | Socket repository metadata | `organization/repository-slug` |
| `socket_repository_label` | Label name and complete repository membership | `organization/label-id` |

There are no data sources in this initial scope. Label-scoped policies, newer alert
policy resources, scans, and source control integrations are outside this scope.

## Example

Set `SOCKET_API_TOKEN` to a Socket **organization** token. Environment-based
authentication keeps the token out of Terraform configuration; never commit tokens
or state files.

```hcl
terraform {
  required_providers {
    socket = {
      source = "timothy-welsh-ramp-public/socket"
    }
  }
}

provider "socket" {}

resource "socket_security_policy" "organization" {
  organization = "example-org"
  default      = "default"
  rules = {
    criticalCVE    = "error"
    installScripts = "warn"
  }
}

resource "socket_license_policy" "organization" {
  organization = "example-org"
  allow        = ["MIT", "Apache-2.0"]
  warn         = ["GPL-3.0-only"]
  options      = ["toplevelOnly"]
}

resource "socket_repository" "service" {
  organization = "example-org"
  slug         = "payments-api"
  name         = "Payments API"
}

resource "socket_repository_label" "production" {
  organization   = "example-org"
  name           = "production"
  repository_ids = [socket_repository.service.id]
}
```

See [the complete example](examples/complete/main.tf) and the
[resource documentation](docs/index.md).

## Policy ownership and convergence

Manage each organization's security policy and license policy from **one resource
of each type in one Terraform state**. Import an existing policy before changing
it, and review the complete configuration. Creation also takes ownership of the
whole policy. Unlisted security overrides are removed; unspecified license lists
are sent as empty arrays. An empty license policy denies unlisted licenses.

Socket merges security rule writes. A successful security create/update therefore:

1. Sends `resetPolicyRules: true` without `policyRules`.
2. Sends the configured `policyDefault` and the complete `policyRules` map.

Reads use `custom_rules_only=true` so inherited rules do not enter state. Rule
names and actions are validated before resetting anything. Known alert types are
pinned to the December 16, 2026 v0 OpenAPI catalog in
[security_rules.go](internal/socket/security_rules.go). New alert types require
updating that catalog before they can be managed. After downloading the current
Socket v0 OpenAPI JSON, regenerate it with
`python3 scripts/update_security_rules.py /path/to/openapi.json`.

The two requests are **not atomic**. The policy temporarily uses inherited
rules between requests. If the second request fails, diagnostics explain that the
reset succeeded; refresh, inspect the plan, and apply again. A request timeout
has an uncertain outcome, so inspect remote state before reapplying. Writes are
not automatically retried. A mutex serializes policy writes through a single
provider instance; other Terraform states, provider aliases, and dashboard/API
writers can still race. Use one writer and run policy applies serially.

Organization policies have no DELETE endpoint. Destroying either policy resource
removes it from Terraform state and **preserves the live policy**. To reset
security overrides, first apply `rules = {}` (and the desired baseline), then
remove the resource if needed. Removing a repository or label resource does call
the corresponding Socket DELETE endpoint. Future scans can recreate repositories.
Label membership is authoritative and can affect policy scope.

The policy adapter reads the deprecated **raw** license GET endpoint intentionally:
its newer `/view` replacement is documented as a saturated policy view with a
computed deny category. We have not verified whether it preserves configured
classes and PURLs, so it is not used for state refresh. This dependency and the distinction
between v0 policies and newer alert-policy APIs are isolated behind
[`socket.PolicyService`](internal/socket/client.go). There is no automatic API
generation detection or fallback. Organizations migrated to an incompatible API
need a new adapter; an authorization or migration error must not trigger a fallback
write. Unrecognized policy response shapes fail refresh rather than being treated
as empty policies.

## Develop locally

Requirements: Go 1.25 or newer, Terraform 1.0 or newer, Python 3, and Make. The
integration suite is currently exercised with Terraform 1.12.0. Tests run locally
with the commands below. No live Socket credentials are needed to run tests.

```sh
make build
make check
make integration
```

`make integration` runs the real Terraform CLI with the compiled provider against
a local HTTP server. It verifies create/update/read/import/destroy, drift repair,
rule and license removal, authoritative label membership, 404 recovery, invalid
policy validation, and failure after a security reset. Go tests cover HTTP errors,
context cancellation, redirect rejection, credential redaction, and the policy
write contract. The simulator is not a substitute for a live API acceptance test.

For development with a Socket organization, create a local CLI config at the
repository root (ignored by Git):

```sh
cat > terraform.rc <<EOF_CONFIG
provider_installation {
  dev_overrides {
    "registry.terraform.io/timothy-welsh-ramp-public/socket" = "$PWD/bin"
  }
  direct {}
}
EOF_CONFIG
export TF_CLI_CONFIG_FILE="$PWD/terraform.rc"
export SOCKET_API_TOKEN='your-organization-token'
cd examples/complete
terraform plan
```

Edit the example organization and desired policy before running commands against
a live organization. `dev_overrides` loads the local binary directly; skip
`terraform init` for these examples until the provider is published. Terraform
will display its normal development-override warning.

## Token scopes

Use only the scopes needed for the resources you manage:

| Area | Required scopes |
| --- | --- |
| Security policy | `security-policy:read`, `security-policy:update` |
| License policy | `license-policy:read`, `license-policy:update` |
| Repositories | `repo:list`, `repo:create`, `repo:update`, `repo:delete` |
| Repository labels | `repo-label:list`, `repo-label:create`, `repo-label:update`, `repo-label:delete` |

The provider authenticates with a bearer token. `api_token` can also be set in the
provider block and is marked sensitive. `base_url` defaults to
`https://api.socket.dev/v0` and can be overridden for a compatible proxy or local
tests; the token is sent to that configured URL. Requests time out after 60 seconds.
Redirects are rejected to avoid following a write to an unintended destination.
API error bodies are omitted from diagnostics because they can echo credentials.

## API references

The implementation follows Socket's published contracts, retrieved December 16,
2026:

- [v0 OpenAPI specification](https://api.socket.dev/v0/openapi.json)
- [Read security policy](https://docs.socket.dev/reference/getorgsecuritypolicy)
- [Write security policy](https://docs.socket.dev/reference/updateorgsecuritypolicy)
- [Raw license policy (deprecated)](https://docs.socket.dev/reference/getorglicensepolicy)
- [Expanded license policy view](https://docs.socket.dev/reference/viewlicensepolicy)
- [Write license policy](https://docs.socket.dev/reference/updateorglicensepolicy)
- [Create repository](https://docs.socket.dev/reference/createorgrepo)
- [Create repository label](https://docs.socket.dev/reference/createorgrepolabel)

Before a first release, validate all operations in a disposable Socket organization,
including raw license round-trips (classes, PURLs, options, and monitor), reset
semantics, and behavior for the organization's policy API generation. Then choose
a project license and configure signed release artifacts for Registry publication.
