# Terraform Provider for Socket

An unofficial Terraform provider for Socket organization security policies, license
policies, alert triage, repositories, and repository labels. Built with the Terraform Plugin
Framework and Socket's v0 REST API.

Version `0.1.0` is published in the Terraform Registry. Alert-triage resources
and data sources are new in this source revision and require the next release
or a local development override. Their writes have been tested against the local
API simulator; live validation has used read-only inventory and import plans.

## Resources

| Resource | Manages | Import ID |
| --- | --- | --- |
| `socket_security_policy` | Organization baseline and all custom alert rules | `organization` |
| `socket_license_policy` | Complete allow, warn, monitor, and options lists | `organization` |
| `socket_repository` | Socket repository metadata | `organization/repository-slug` |
| `socket_repository_label` | Label name and complete repository membership | `organization/label-id` |
| `socket_alert_triage` | One alert-triage rule and its filters, action, and note | `organization/uuid` |

Matching read-only data sources let you reference existing Socket objects without
importing them or managing their lifecycle:

| Data source | Lookup arguments | Returned values |
| --- | --- | --- |
| `socket_security_policy` | `organization` | Baseline and custom rule overrides |
| `socket_license_policy` | `organization` | Allow, warn, monitor, and options sets |
| `socket_repository` | `organization`, `slug` | UUID, name, and repository metadata |
| `socket_repository_label` | `organization`, `label_id` | Label name and repository UUID membership |
| `socket_alert_triage` | `organization`, `id` | Package/alert filters, action, and note |

```hcl
data "socket_repository" "existing" {
  organization = "example-org"
  slug         = "payments-api"
}

output "existing_repository_id" {
  value = data.socket_repository.existing.id
}
```

Data sources issue GET requests only, including during apply and destroy. Missing
objects or incompatible policies fail the lookup; they are never created or
changed. License lookups require a configured policy. Read-only tokens need the
corresponding `security-policy:read`, `license-policy:read`, `repo:list`, or
`repo-label:list` scope. Triage lookups need `triage:alerts-list`. See [data-source examples](examples/data-sources) and
[reference documentation](docs/index.md#data-sources).

Label-scoped policies, newer alert policy resources, scans, and source control
integrations are outside this scope.

## Alert triage

The dashboard **Settings → Alert triage** page is separate from the security-policy
baseline and its custom overrides. Use `socket_alert_triage` for its per-package,
per-alert rules. Each resource owns one UUID; it does not replace the organization's
whole triage list. Import the existing rule before managing it. Multiple rules may
have the same package or alert filters; UUIDs remain their identities.

All documented selectors are supported, including fix and paid-patch availability,
CISA KEV status, reachability, CVE/GHSA identifiers, and CVSS comparisons. Nullable
wildcard enums normalize to `*`. Explicitly empty package namespaces are preserved.
Removing an optional selector sends null on update. Broad writes require explicit
`force = true`; this local control is not stored by Socket and imports default it
to false. Destroy deletes just the managed entry.

The POST API returns no created UUID. The provider compares paginated listings
before and after creation, serializes creates within a provider instance, and
accepts only a unique new matching UUID. It does not retry writes. If a write's
outcome is uncertain, or discovery fails or finds concurrent identical entries,
inspect the dashboard and import the created entry before retrying. Avoid concurrent
creation of identical entries from other clients.

`make integration mock` exercises triage creation, update, deletion, import,
pagination, drift, nullable filters, and data-source reads locally. The current
live acceptance runner covers the original four resource types; it does not
exercise triage writes. Use a disposable organization for any future live triage
write validation.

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
  default      = "medium"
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

Security baselines use `low`, `medium`, or `high`, with `medium` as the provider
default. The API accepts the string `default` but returned `medium` during live
testing, producing a persistent Terraform diff. The provider rejects `default`
before resetting rules; update older configurations to use an explicit baseline.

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

Repository `slug` is computed from the name and changes when Socket renames the
repository. Read it from `socket_repository.example.slug`; omit `slug` from older
resource configurations. The repository UUID remains stable across renames.

The policy adapter reads license lists through `/settings/license-policy/view`,
omits its computed `deny` category, and writes with `merge_update=false` to replace
the whole policy. Live acceptance verified class/PURL round-trips. Policy API
details and the distinction between v0 policies and newer alert-policy APIs are
isolated behind [`socket.PolicyService`](internal/socket/client.go). There is no automatic API
generation detection or fallback. Organizations migrated to an incompatible API
need a new adapter; an authorization or migration error must not trigger a fallback
write. Unrecognized policy response shapes fail refresh rather than being treated
as empty policies.

## Develop locally

Requirements: Go 1.25 or newer, Terraform 1.0 or newer, Python 3, and Make. The
integration suites are exercised with Terraform 1.12.0. Tests run locally; this
repository has no GitHub Actions workflows.

```sh
make check                       # Formatting, vet, Go race tests, Python safety tests
make integration mock            # Terraform CLI against a local API simulator
make integration acceptance      # Terraform CLI against REAL Socket (explicit opt-in)
```

`make integration` remains an alias for the mock suite. Select one mode per command;
combining `mock` and `acceptance` is rejected before any recipes run.

The mock suite needs no Socket credentials. It covers create/update/read/import/
destroy, drift repair, rule and license removal, authoritative label membership,
404 recovery, invalid policy validation, and failure after a security reset. It
also rehearses the acceptance runner against the simulator, including restoring
saved policies. Go tests cover HTTP errors, cancellation, redirects, credential
redaction, and policy writes. Python tests cover acceptance opt-in, credential-file
handling, failure/interrupt restoration, and recovery guards. These checks do not
establish compatibility with the live Socket API.

### Live acceptance tests

**Use a disposable Socket organization with no concurrent policy writers.** The
suite temporarily replaces BOTH organization-wide policies, including resetting
security overrides. Snapshot restoration is best effort; a network outage,
uncatchable process termination, or API migration can require manual recovery.
Running on macOS/Linux, the suite uses a local file lock to prevent simultaneous
acceptance runs from this checkout.

Prepare a local credentials file:

```sh
cp .env.acceptance.example .env.acceptance
chmod 600 .env.acceptance
```

Edit `.env.acceptance` locally:

```dotenv
SOCKET_API_TOKEN=your-organization-token
SOCKET_ACCEPTANCE_ORGANIZATION=your-disposable-org
SOCKET_ACCEPTANCE=1
```

The file is parsed as data, without shell execution or variable expansion. The
three variables may also be supplied in the process environment, which takes
precedence over file values. The runner refuses to start without explicit opt-in,
a token, and an organization slug; it also rejects a credential file readable by
other users. Never put real credentials in the committed `.env.acceptance.example`.
All `.env.*` files are ignored except files ending in `.example`.

Then run:

```sh
make integration acceptance
```

The command builds the provider and targets `https://api.socket.dev/v0` directly;
there is no live CLI endpoint override. It uses the token scopes listed below.
It does not require a Registry installation or `terraform init`, and never puts
the token in generated Terraform configuration or command arguments.

Before its first test write, the runner reads both policies, validates that their
values can be restored, and saves private snapshots. License reads use
`GET /settings/license-policy/view`; the deprecated GET without `/view` returns
an expanded catalog, not the configurable lists. License writes explicitly set
`merge_update=false` and omit the view's computed `deny` list.

The disposable organization must already have an explicit license policy saved
in Socket. A new organization can return HTTP 404 from `/view` while the deprecated
GET returns a default catalog. The suite stops before any test writes in this case:
the API has no documented delete/reset operation to restore an unconfigured policy.
Save a license policy in the disposable organization, then rerun the command.
Incompatible policy generations or missing/null license lists also stop preflight.
Once preflight succeeds, it:

1. Creates all four resources with unique `tfacc-` repository and label names.
2. Checks each resource independently through real Socket GETs and verifies an
   empty Terraform plan, including license class/PURL round-trips. Separate
   configurations exercise all four data sources against existing objects before
   and after updates; destroying those lookup states preserves the objects.
3. Updates policies and repository metadata, removes a security override and
   license entries, and disassociates label membership.
4. Changes all four objects through the REST API and verifies Terraform detects
   and repairs the drift.
5. Imports all four resources and checks the resulting plan is empty.
6. Destroys the test repository/label, verifies policy destroy preserves settings,
   and restores and verifies the original organization policies.

Cleanup/restoration is attempted even after a failed assertion, Terraform command,
or ordinary interrupt. It tries both policies independently and removes uniquely
named test resources even if their IDs were not recorded in Terraform state. Any
cleanup or restoration failure makes the run fail.

### Acceptance artifacts and recovery

Each run retains a private directory under ignored `.acceptance/`, containing:

- `policies-before.json`: the original policies (private organization data).
- `run.json`: organization, unique resource prefix, status, and cleanup errors.
- Terraform configuration/state and token-redacted command logs for debugging.

The live CLI creates its run directory with mode `0700` and uses a restrictive
`0077` umask; snapshots and logs are written with mode `0600`. Terraform debug and
caller CLI overrides are removed from the subprocess environment. Treat the
entire directory as sensitive, even though it does not intentionally store the
API token. `.env.acceptance`, `.acceptance/`, state, and plan files are ignored by
Git. Keep the snapshots until you have verified restoration.

If cleanup was interrupted or failed, use the same organization credentials and
restore the recorded run:

```sh
python3 scripts/acceptance.py --restore .acceptance/RUN_DIRECTORY
```

Recovery verifies the recorded organization/API before writing, removes that
run's uniquely named test resources, and attempts both policy restorations. This
can overwrite policy changes made since the snapshot, which is why a disposable
organization and one writer are required. A passed mock rehearsal does not count
as a live acceptance result.

The live suite passed on December 16, 2026 in a disposable Socket organization,
including class/PURL round-trips, baseline changes, repository renames, all four
data sources before/after updates, drift repair, imports, deletion, and verified
restoration of both original policies.
This validates the API generation exercised by that organization; rerun acceptance
when changing the adapter or targeting a different policy API generation.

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
| Alert triage | `triage:alerts-list`, `triage:alerts-update` |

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
- [Legacy license catalog (deprecated)](https://docs.socket.dev/reference/getorglicensepolicy)
- [License policy view](https://docs.socket.dev/reference/viewlicensepolicy)
- [Write license policy](https://docs.socket.dev/reference/updateorglicensepolicy)
- [Create repository](https://docs.socket.dev/reference/createorgrepo)
- [Create repository label](https://docs.socket.dev/reference/createorgrepolabel)

## Publish to the Terraform Registry

Follow [RELEASING.md](RELEASING.md#release-an-update) for the copyable local release
steps: check, tag, build and sign, upload a draft, publish, and verify a Registry install.
`make release-snapshot VERSION=0.2.1` rehearses all six platform packages without
signing or publishing. The signed path uses `make release`, `make release-verify`,
and `make release-draft`, followed by manual review and publication in GitHub.
Release signing requires an RSA primary signing key of at least 4096 bits.

Before the first public release, register your GPG public key in the Registry,
then register the provider after publishing the first GitHub release. No release
has been published automatically.

## License

[MIT](LICENSE). Copyright (c) 2026 Timothy Welsh. Release ZIPs include the license
text.

Alert-triage API reference: [list](https://docs.socket.dev/reference/getorgtriage), [create/update](https://docs.socket.dev/reference/postorgalerttriage), [delete](https://docs.socket.dev/reference/deleteorgalerttriage).
