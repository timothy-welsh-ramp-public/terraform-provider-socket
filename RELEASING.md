# Releasing the Socket provider

Releases are built, signed, and uploaded locally using `scripts/release.py` and
its Make targets. The provider publishes as `timothy-welsh-ramp-public/socket`
from `timothy-welsh-ramp-public/terraform-provider-socket`. There is no release CI.

## Release an update

Run these commands from the repository root in the same terminal. Choose a new,
unused semantic version without the `v` prefix; `0.2.1` below is an example.
Merge the intended code and documentation changes to `main` before starting.

### 1. Prepare and check

You need Go (see `go.mod`), Python 3.11+, Terraform, GnuPG, Git, GitHub CLI, and
the project's private signing key in your local GnuPG keyring.

```sh
git switch main
git pull --ff-only
export RELEASE_VERSION=0.2.1
export GPG_TTY="$(tty)"
gh auth switch --hostname github.com --user timothy-welsh-ramp-public
gh api --hostname github.com user --jq .login

make docs
make check
make integration mock
git diff --check
git status --short
```

Review and commit any generated documentation changes before continuing. The
signed release commands require a clean checkout, and the version tag must point
to `HEAD`. Keep that checkout at the tagged commit through draft upload.

Live acceptance is a separate, optional check: `make integration acceptance`.
It requires a disposable organization and can temporarily replace its policies;
see [live acceptance testing](README.md#live-acceptance-tests). Do not use a
production organization. No Socket token is needed for the release commands.

### 2. Tag, build, sign, and verify

Create the local tag **before** running `make release`:

```sh
test -z "$(git status --porcelain)"
git tag -a "v${RELEASE_VERSION}" -m "Release v${RELEASE_VERSION}"
make release VERSION="$RELEASE_VERSION"
make release-verify VERSION="$RELEASE_VERSION"
```

The script uses the project's signing fingerprint automatically:

```text
3CE4 55FE BDB6 9641 0A66 220D 614F A360 A50A E5FF
```

GnuPG may prompt for the key's passphrase. The script builds six ZIPs (macOS,
Linux, and Windows, each for amd64 and arm64), a protocol-6 manifest, a checksum
file, and its binary GPG signature. These nine assets go in
`dist/$RELEASE_VERSION/`. The adjacent `dist/$RELEASE_VERSION.json` is a local
receipt and is not uploaded. Each ZIP includes the provider binary and MIT license.

### 3. Write notes and upload a draft

Keep release notes outside the version's asset directory:

```sh
cat > "dist/notes-v${RELEASE_VERSION}.md" <<'NOTES'
Describe the changes in this version, including any upgrade instructions.
NOTES
```

Edit that file to replace the placeholder, then push the release commit and tag
and upload the draft:

```sh
git push origin main
git push origin "refs/tags/v${RELEASE_VERSION}"
make release-draft VERSION="$RELEASE_VERSION" \
  NOTES_FILE="dist/notes-v${RELEASE_VERSION}.md"
gh release view "v${RELEASE_VERSION}" \
  --repo timothy-welsh-ramp-public/terraform-provider-socket --web
```

The upload script rechecks the artifacts, authenticated GitHub account, and remote
tag's source commit. It creates a draft; it does not publish it. Versions with a
prerelease suffix, such as `0.3.0-rc.1`, are marked as prereleases.

### 4. Publish

Review the draft's notes and all nine assets, then click **Publish release** in
GitHub, or run:

```sh
gh release edit "v${RELEASE_VERSION}" \
  --repo timothy-welsh-ramp-public/terraform-provider-socket --draft=false
```

The registered provider's GitHub release webhook notifies the Terraform Registry.
Allow time for ingestion, then verify the version can actually be installed.

### 5. Verify a Registry install

Use a fresh directory and a direct-install CLI configuration to avoid local
provider overrides, stale caches, or a filesystem mirror. This downloads the
published provider without using Socket credentials or changing organization settings.

```sh
release_smoke_dir="$(mktemp -d)"
cat > "$release_smoke_dir/main.tf" <<TF
terraform {
  required_providers {
    socket = {
      source  = "timothy-welsh-ramp-public/socket"
      version = "= ${RELEASE_VERSION}"
    }
  }
}
TF
printf 'provider_installation { direct {} }\n' > "$release_smoke_dir/terraform.rc"
TF_CLI_CONFIG_FILE="$release_smoke_dir/terraform.rc" \
  terraform -chdir="$release_smoke_dir" init -backend=false
TF_CLI_CONFIG_FILE="$release_smoke_dir/terraform.rc" \
  terraform -chdir="$release_smoke_dir" providers schema -json > /dev/null
```

Confirm installation reports the expected version and signing key
`614FA360A50AE5FF`. A successful local build or draft upload alone does not
establish Registry availability. Consumers using a filesystem provider mirror
also need that version added to their mirror and deployed to their workers.

## Troubleshooting

- **Missing local tag:** create `v$RELEASE_VERSION` at the intended release commit
  before building. Both the build and draft upload require that tag at `HEAD`.
- **Dirty checkout:** review and commit or stash source changes before building.
- **GnuPG cannot prompt:** run `export GPG_TTY="$(tty)"` in your interactive
  terminal and retry. Keep the signing key in your normal GnuPG keyring.
- **Release output already exists:** builds refuse to overwrite output. For an
  unpublished attempt, move both `dist/$RELEASE_VERSION/` and its adjacent JSON
  receipt aside before rebuilding. Never replace published assets or move a
  published tag; fix mistakes in a new version.
- **Wrong GitHub account:** switch `gh` to `timothy-welsh-ramp-public` and confirm
  with `gh api --hostname github.com user --jq .login`. Environment overrides such
  as `GH_TOKEN` or `GITHUB_TOKEN` may take precedence over stored credentials.
- **Registry does not see the release:** confirm it is published rather than a
  draft, inspect the provider's Registry settings and GitHub release-webhook
  deliveries, and resync the webhook if needed. Repeat the direct-install check.

## Rehearse packaging

```sh
make release-snapshot VERSION=0.2.1
```

This builds unsigned packages under `dist/snapshots/`, permits a dirty checkout,
and requires no signing key. Snapshots cannot be uploaded with `release-draft`.

## First-time setup and signing-key rotation

The existing provider and signing key are already registered. These steps are
needed only for a new publisher or a replacement signing key.

1. Authenticate GitHub CLI as `timothy-welsh-ramp-public` with `gh auth login`.
2. Keep a passphrase-protected RSA primary signing key of at least 4096 bits in
   your local GnuPG keyring, with a secure offline backup and revocation certificate.
   The script pins the primary key and requires its signing capability.
3. Export only the public key with `gpg --armor --export FULL_FINGERPRINT`, and
   add it under Terraform Registry **User Settings → Signing Keys** for the
   publisher namespace before publishing with it.
4. When rotating keys, update `DEFAULT_SIGNING_KEY` in `scripts/release.py` and
   this guide. A one-off override is available via
   `GPG_FINGERPRINT=FULL_FINGERPRINT make release VERSION=...`; use the same
   override for verification and draft upload.
5. For a new provider, publish its first GitHub release, then use Terraform
   Registry **Publish → Provider** to register the public repository. Subsequent
   published releases use the release webhook.

Keep private keys outside this checkout. `dist/`, `.release/`, `.gnupg/`, and
common key-export extensions are ignored; ignored files still need careful handling.
GoReleaser and GitHub Actions secrets are not required by this process.

Reference: [HashiCorp provider publishing requirements](https://developer.hashicorp.com/terraform/registry/providers/publishing).
