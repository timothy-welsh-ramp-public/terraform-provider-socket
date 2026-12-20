# Publish a community provider from your laptop

This repository publishes as `timothy-welsh-ramp-public/socket` in the public
Terraform Registry. Community publication does not require HashiCorp's partner
program or the "Official" badge. All builds, signing, and uploads run locally;
there are no GitHub Actions workflows.

The local tools prepare macOS, Linux, and Windows builds for `amd64` and `arm64`,
using `CGO_ENABLED=0`. They embed the release version in the provider, package the
protocol-6 Registry manifest, generate SHA-256 checksums, and sign those checksums
with an RSA key of **at least 4096 bits**. GnuPG pins the exact primary signing key;
a different signing subkey is not selected implicitly.

RSA sizes here are in bits: 4096 bits is a 512-byte modulus. This implements a
minimum stronger than 3076 **bits**, not a literal 3076-byte modulus.

## One-time setup

Install Go (the version required by `go.mod`), Python 3.11+, Terraform, GnuPG
(`gpg` and `gpgconf`), and GitHub CLI (`gh`). GoReleaser is not required.

1. This project uses the [MIT License](LICENSE). Signed release preparation
   requires a committed, nonempty `LICENSE` file and includes it in each platform
   ZIP.
2. Authenticate GitHub CLI as the repository owner:

   ```sh
   gh auth switch --hostname github.com --user timothy-welsh-ramp-public
   gh auth status --active
   ```

   If the account is not connected yet, use `gh auth login --hostname github.com`
   and sign in as `timothy-welsh-ramp-public`. The upload script verifies the actual
   authenticated account before uploading. It uses GitHub CLI's existing credential
   storage; no GitHub token file is needed in the repository.
3. The release script defaults to the project’s public signing fingerprint:

   ```text
   3CE4 55FE BDB6 9641 0A66 220D 614F A360 A50A E5FF
   ```

   You do not need to export `GPG_FINGERPRINT` for normal releases. To rotate the
   key, generate a passphrase-protected **RSA-4096 primary signing key** in your normal
   GnuPG keyring. Replace the example identity with your release-signing identity:

   ```sh
   export GPG_TTY="$(tty)"
   gpg --quick-generate-key 'Your Name (Socket provider releases) <you@example.com>' rsa4096 sign 2y
   gpg --list-secret-keys --keyid-format=long
   ```

   Copy the full primary-key fingerprint, not the short key ID:

   ```sh
   export GPG_FINGERPRINT='YOUR_FULL_PRIMARY_KEY_FINGERPRINT'
   gpg --armor --export "$GPG_FINGERPRINT"
   ```

   Sign in to the Terraform Registry with `timothy-welsh-ramp-public`. Under
   **User Settings → Signing Keys**, add this ASCII-armored **public** key for the
   `timothy-welsh-ramp-public` namespace. Keep the private key and its passphrase in
   your GnuPG keyring, and maintain an offline backup and revocation certificate.
   Never upload the private key to GitHub or the Registry. If you rotate keys,
   register the replacement public key before publishing releases signed with it.
   Update `DEFAULT_SIGNING_KEY` in `scripts/release.py` when adopting the replacement.
   For a one-off override, pass `GPG_FINGERPRINT=FULL_FINGERPRINT` to any release
   Make target, or `--signing-key FULL_FINGERPRINT` directly to the script.

The release tools reject ECC/DSA keys, RSA keys below 4096 bits, expired/revoked
keys, and keys without primary signing capability. The Registry itself accepts
RSA/DSA; this project's RSA-4096 policy is intentionally stricter.

`dist/`, `.release/`, `.gnupg/`, and common key-export extensions (`*.key`,
`*.gpg`, `*.asc`) are ignored. Private key material should remain outside this
checkout, even when a filename happens to be ignored. No Socket token is used by
release preparation or upload.

## Rehearse packaging without a signing key

```sh
make release-snapshot VERSION=0.1.0
```

This builds and verifies all six ZIP layouts, checksums, and the manifest under
`dist/snapshots/0.1.0-snapshot.COMMIT/`. A prerelease input instead gets a
`.snapshot.COMMIT` suffix. This command permits a dirty working tree and does not
require a license or signing key. The result is clearly unsigned, has a separate
local receipt, and cannot be uploaded by `make release-draft`.

Move an unpublished local output directory and its adjacent JSON receipt aside
before repeating the same snapshot. Normal version outputs are never overwritten.

## Prepare each version

Run the checks, review generated documentation, and commit the intended release
contents, including `LICENSE`:

```sh
make check
make integration mock
make integration acceptance
make docs
git diff --check
```

The live acceptance command uses the ignored `.env.acceptance` and a disposable
organization; see the [README](README.md#live-acceptance-tests). Release commands
do not run destructive acceptance tests implicitly. If `gpg` is installed, the
local Python tests generate an isolated temporary RSA-4096 fixture key, verify
signatures and tamper rejection, then remove that test keyring. They do not change
your personal keyring.

After committing, select a new semantic version and create a local annotated tag:

```sh
export RELEASE_VERSION=0.1.0
export GPG_TTY="$(tty)"
git tag -a "v${RELEASE_VERSION}" -m "Release v${RELEASE_VERSION}"
make release VERSION="$RELEASE_VERSION"
make release-verify VERSION="$RELEASE_VERSION"
```

`VERSION` accepts `0.1.0`, `v0.1.0`, or a prerelease such as `0.1.0-rc.1`.
Do not create a branch with the same name as a version tag. Preparation requires a
clean working tree and a tag pointing to `HEAD`. GnuPG prompts for your passphrase
through its normal pinentry; the passphrase is never passed on the command line.

For `0.1.0`, `dist/0.1.0/` contains exactly these nine upload assets:

```text
terraform-provider-socket_0.1.0_darwin_amd64.zip
terraform-provider-socket_0.1.0_darwin_arm64.zip
terraform-provider-socket_0.1.0_linux_amd64.zip
terraform-provider-socket_0.1.0_linux_arm64.zip
terraform-provider-socket_0.1.0_windows_amd64.zip
terraform-provider-socket_0.1.0_windows_arm64.zip
terraform-provider-socket_0.1.0_manifest.json
terraform-provider-socket_0.1.0_SHA256SUMS
terraform-provider-socket_0.1.0_SHA256SUMS.sig
```

Each ZIP contains `LICENSE` and `terraform-provider-socket_v0.1.0` (with `.exe`
on Windows). The checksum file includes **all six ZIPs and the manifest**. Its
signature is binary, not ASCII-armored. `dist/0.1.0.json` is a local build receipt
recording the source commit and signing fingerprint; it is not uploaded.
Verification checks the complete asset list, archive layouts and executable bits,
protocol manifest, checksums, RSA strength, and the exact signing fingerprint.

## Upload a draft, review, then publish

Write release notes to `dist/notes-v0.1.0.md` (outside the asset directory), then:

```sh
git push origin main
git push origin "v${RELEASE_VERSION}"
make release-draft VERSION="$RELEASE_VERSION" \
  NOTES_FILE="dist/notes-v${RELEASE_VERSION}.md"
```

The upload command revalidates signatures and checksums, checks the GitHub account,
requires a public repository, and checks that the remote tag points to the exact
prepared source commit. It creates a **draft** GitHub release and uploads only the
nine validated assets. It does not finalize the release or register the provider.
Prerelease versions are marked as GitHub prereleases.

Open the draft to review the assets and notes:

```sh
gh release view "v${RELEASE_VERSION}" \
  --repo timothy-welsh-ramp-public/terraform-provider-socket --web
```

When ready, click **Publish release** in GitHub, or run this explicit final step:

```sh
gh release edit "v${RELEASE_VERSION}" \
  --repo timothy-welsh-ramp-public/terraform-provider-socket --draft=false
```

For the **first** release, sign into the Terraform Registry as the same GitHub
account and choose **Publish → Provider**, then select
`timothy-welsh-ramp-public/terraform-provider-socket`. Complete that registration
and wait for the version and documentation to be ingested. Publishing creates a
GitHub release webhook; later finalized releases are ingested automatically. If
an existing provider does not ingest a new version, use its Registry settings to
inspect errors and resync the webhook.

Never replace assets or move a tag for a version that has already been published.
Terraform relies on stable checksums. Fix mistakes in a new version.

## Check a Registry installation

Once the Registry shows the version, test installation outside the development
override. No Socket token or API writes are needed for `terraform init`:

```sh
release_smoke_dir="$(mktemp -d)"
cat > "$release_smoke_dir/main.tf" <<'TF'
terraform {
  required_providers {
    socket = {
      source  = "timothy-welsh-ramp-public/socket"
      version = "= 0.1.0"
    }
  }
}
TF
printf 'provider_installation { direct {} }\n' > "$release_smoke_dir/terraform.rc"
TF_CLI_CONFIG_FILE="$release_smoke_dir/terraform.rc" \
  terraform -chdir="$release_smoke_dir" init -backend=false
```

Use the version you actually released. Confirm Terraform downloads the provider
from the Registry and reports a signature from your registered key. Keep the
resulting lock file for inspection. The local build receipt alone does not prove
Registry publication; only a successful Registry installation does.

## HashiCorp references

- [Publishing providers and manual release asset requirements](https://developer.hashicorp.com/terraform/registry/providers/publishing)
- [Provider classifications](https://developer.hashicorp.com/terraform/registry/providers)
- [Registry documentation layout](https://developer.hashicorp.com/terraform/registry/providers/docs)
- [Official provider scaffolding release configuration](https://github.com/hashicorp/terraform-provider-scaffolding-framework/blob/main/.goreleaser.yml)
