#!/usr/bin/env python3
"""Prepare and verify Registry releases locally; upload only with the draft command."""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
REPOSITORY = "timothy-welsh-ramp-public/terraform-provider-socket"
ACCOUNT = "timothy-welsh-ramp-public"
PROVIDER = "terraform-provider-socket"
PLATFORMS = (("darwin", "amd64"), ("darwin", "arm64"), ("linux", "amd64"), ("linux", "arm64"), ("windows", "amd64"), ("windows", "arm64"))
MIN_RSA_BITS = 4096
DEFAULT_SIGNING_KEY = "3CE455FEBDB696410A66220D614FA360A50AE5FF"
VERSION = re.compile(r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?")


class ReleaseError(Exception):
    pass


def require(condition, message):
    if not condition:
        raise ReleaseError(message)


def run(args, env=None, capture=True):
    result = subprocess.run(args, cwd=ROOT, env=env, text=True, capture_output=capture)
    if result.returncode:
        detail = (result.stderr or result.stdout or "").strip() if capture else ""
        raise ReleaseError(f"{args[0]} failed (exit {result.returncode}): {detail}")
    return result.stdout.strip() if capture else ""


def parse_version(value):
    value = value.removeprefix("v")
    match = VERSION.fullmatch(value)
    require(match is not None, "Set VERSION to a semantic version such as 0.1.0 or 0.1.0-rc.1 (no build metadata).")
    require(not match[4] or all(not part.isdigit() or part == "0" or not part.startswith("0") for part in match[4].split(".")), "Numeric prerelease identifiers must not have leading zeros.")
    return value


def clean_commit(version):
    require(not run(["git", "status", "--porcelain"]), "Commit or stash all source changes before preparing a release.")
    commit = run(["git", "rev-parse", "HEAD"])
    try:
        tagged_commit = run(["git", "rev-parse", "--verify", "--quiet", f"refs/tags/v{version}^{{commit}}"])
    except ReleaseError:
        raise ReleaseError(f'Missing local tag v{version}. Create it at the intended release commit: git tag -a v{version} -m "Release v{version}"') from None
    require(tagged_commit == commit, "The local version tag must point to HEAD.")
    branches = run(["git", "for-each-ref", "--format=%(refname)", f"refs/heads/v{version}"])
    require(not branches, "A branch must not have the same name as the version tag.")
    require((ROOT / "LICENSE").is_file() and (ROOT / "LICENSE").read_text().strip(), "Choose a project license, add LICENSE, and commit it before a public release.")
    return commit


def validate_signing_key(fingerprint, secret=False):
    fingerprint = fingerprint.replace(" ", "").upper()
    require(re.fullmatch(r"[0-9A-F]{40}(?:[0-9A-F]{24})?", fingerprint), "Set GPG_FINGERPRINT to the full fingerprint of an RSA-4096 signing key.")
    output = run(["gpg", "--batch", "--with-colons", "--list-secret-keys" if secret else "--list-keys", fingerprint])
    records = [line.split(":") for line in output.splitlines()]
    primary = next((row for row in records if row[0] in ("pub", "sec")), None)
    actual = next((row[9] for row in records if row[0] == "fpr"), None)
    require(primary is not None and actual == fingerprint, "Use the full primary-key fingerprint.")
    require(primary[1] not in ("r", "e", "d", "i") and (primary[6] in ("", "0") or int(primary[6]) > int(datetime.now(timezone.utc).timestamp())), "The signing key is revoked, expired, disabled, or invalid.")
    require(primary[3] in ("1", "3") and int(primary[2]) >= MIN_RSA_BITS, f"The primary signing key must be RSA with at least {MIN_RSA_BITS} bits.")
    require("s" in primary[11], "The primary RSA key must have signing capability; this process pins that exact key.")
    return fingerprint


def checksum(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def names(version):
    stem = f"{PROVIDER}_{version}"
    archives = [f"{stem}_{system}_{arch}.zip" for system, arch in PLATFORMS]
    return archives, stem + "_manifest.json", stem + "_SHA256SUMS"


def checksums(directory, version):
    archives, manifest, _ = names(version)
    return "".join(f"{checksum(directory / name)}  {name}\n" for name in sorted([*archives, manifest]))


def write_zip(path, binary, version, system, timestamp, license_path=None):
    binary_name = f"{PROVIDER}_v{version}" + (".exe" if system == "windows" else "")
    entries = [(binary_name, binary, 0o755)]
    if license_path is not None:
        entries.append(("LICENSE", license_path, 0o644))
    with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
        for name, source, mode in entries:
            info = zipfile.ZipInfo(name, datetime.fromtimestamp(max(timestamp, 315532800), timezone.utc).timetuple()[:6])
            info.create_system = 3
            info.external_attr = (0o100000 | mode) << 16
            info.compress_type = zipfile.ZIP_DEFLATED
            archive.writestr(info, source.read_bytes())


def verify_artifacts(directory, version, fingerprint=None, snapshot=False, includes_license=True):
    archives, manifest, sums = names(version)
    expected = {*archives, manifest, sums}
    if not snapshot:
        expected.add(sums + ".sig")
    require(directory.is_dir(), f"Release directory does not exist: {directory}")
    require({path.name for path in directory.iterdir()} == expected, "Release assets are incomplete or contain unexpected files.")
    require(all(path.is_file() and not path.is_symlink() for path in directory.iterdir()), "Release assets must be regular files.")
    require((directory / sums).read_text() == checksums(directory, version), "Release checksums do not match the archives and manifest.")
    data = json.loads((directory / manifest).read_text())
    require(data.get("version") == 1 and data.get("metadata", {}).get("protocol_versions") == ["6.0"], "The Registry manifest must declare protocol 6.0.")
    for (system, _), name in zip(PLATFORMS, archives):
        binary = f"{PROVIDER}_v{version}" + (".exe" if system == "windows" else "")
        with zipfile.ZipFile(directory / name) as archive:
            expected_entries = {binary, "LICENSE"} if includes_license else {binary}
            require(len(archive.infolist()) == len(expected_entries) and set(archive.namelist()) == expected_entries, f"Unexpected ZIP layout: {name}")
            require(archive.testzip() is None and archive.getinfo(binary).file_size > 0, f"Corrupt or empty binary: {name}")
            require(archive.getinfo(binary).external_attr >> 16 & 0o111, f"Binary is not executable: {name}")
    if not snapshot:
        fingerprint = validate_signing_key(fingerprint)
        signature = directory / (sums + ".sig")
        require(not signature.read_bytes().startswith(b"-----BEGIN"), "The checksum signature must be binary, not ASCII-armored.")
        status = run(["gpg", "--batch", "--no-auto-key-retrieve", "--no-auto-key-import", "--status-fd", "1", "--verify", str(signature), str(directory / sums)])
        valid = [line.split() for line in status.splitlines() if line.startswith("[GNUPG:] VALIDSIG ")]
        require(any(row[2] == fingerprint for row in valid), "The release was not signed by the exact configured primary key.")


def locations(version, snapshot):
    parent = ROOT / "dist" / "snapshots" if snapshot else ROOT / "dist"
    return parent / version, parent / (version + ".json")


def build(args):
    version = parse_version(args.version)
    commit = run(["git", "rev-parse", "HEAD"])
    fingerprint = None
    if args.snapshot:
        version += ".snapshot." + commit[:8] if "-" in version else "-snapshot." + commit[:8]
    else:
        commit = clean_commit(version)
        fingerprint = validate_signing_key(args.signing_key, secret=True)
    directory, receipt = locations(version, args.snapshot)
    require(not directory.exists() and not receipt.exists(), "Release output already exists. Never overwrite a released version; choose a new version or move an unpublished local build aside.")
    directory.parent.mkdir(parents=True, exist_ok=True)
    timestamp = int(run(["git", "show", "-s", "--format=%ct", commit]))
    license_path = ROOT / "LICENSE" if (ROOT / "LICENSE").is_file() else None
    with tempfile.TemporaryDirectory(prefix=".prepare-", dir=directory.parent) as temporary:
        stage = Path(temporary) / "assets"
        stage.mkdir()
        for system, arch in PLATFORMS:
            print(f"Building {system}/{arch} ({version})", flush=True)
            binary = Path(temporary) / "provider"
            env = dict(os.environ, CGO_ENABLED="0", GOOS=system, GOARCH=arch, GOWORK="off", GOFLAGS="", GOAMD64="v1", GOARM64="v8.0")
            run(["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=true", "-ldflags", f"-s -w -X main.version={version}", "-o", str(binary), "."], env=env)
            write_zip(stage / f"{PROVIDER}_{version}_{system}_{arch}.zip", binary, version, system, timestamp, license_path)
        _, manifest, sums = names(version)
        shutil.copyfile(ROOT / "terraform-registry-manifest.json", stage / manifest)
        (stage / sums).write_text(checksums(stage, version))
        if not args.snapshot:
            # Pin the validated primary key, even if GnuPG prefers another subkey.
            run(["gpg", "--no-armor", "--digest-algo", "SHA256", "--local-user", fingerprint + "!", "--output", str(stage / (sums + ".sig")), "--detach-sign", str(stage / sums)], capture=False)
        verify_artifacts(stage, version, fingerprint, args.snapshot, license_path is not None)
        require(run(["git", "rev-parse", "HEAD"]) == commit, "HEAD changed during the build.")
        if not args.snapshot:
            clean_commit(version)
        stage.rename(directory)
    receipt.write_text(json.dumps({"version": version, "commit": commit, "snapshot": args.snapshot, "fingerprint": fingerprint, "includes_license": license_path is not None}, indent=2) + "\n")
    print(f"{'UNSIGNED SNAPSHOT (cannot upload)' if args.snapshot else 'Signed release prepared'}: {directory}", flush=True)


def load_release(args):
    version = parse_version(args.version)
    directory, receipt = locations(version, False)
    require(receipt.is_file(), "Prepare this version first: make release VERSION=...")
    data = json.loads(receipt.read_text())
    require(data.get("version") == version and data.get("snapshot") is False and data.get("includes_license") is True, "Invalid release receipt; snapshots cannot be uploaded.")
    fingerprint = args.signing_key.replace(" ", "").upper()
    require(fingerprint and fingerprint == data.get("fingerprint"), "GPG_FINGERPRINT does not match the prepared release.")
    require(clean_commit(version) == data.get("commit"), "The prepared release does not match the tagged source commit.")
    verify_artifacts(directory, version, fingerprint)
    return directory, data


def draft(args):
    directory, data = load_release(args)
    notes = Path(args.notes_file).resolve()
    require(args.notes_file and notes.is_file() and notes.read_text().strip(), "Set NOTES_FILE to a nonempty release-notes file.")
    account = run(["gh", "api", "--hostname", "github.com", "user", "--jq", ".login"])
    require(account == ACCOUNT, f"GitHub must authenticate as {ACCOUNT} before uploading a release.")
    repo = json.loads(run(["gh", "api", "--hostname", "github.com", f"repos/{REPOSITORY}"]))
    require(repo.get("private") is False, "The Terraform Registry requires a public GitHub repository.")
    version = data["version"]
    remote = json.loads(run(["gh", "api", "--hostname", "github.com", f"repos/{REPOSITORY}/git/ref/tags/v{version}"]))["object"]
    for _ in range(8):
        if remote["type"] != "tag":
            break
        remote = json.loads(run(["gh", "api", "--hostname", "github.com", f"repos/{REPOSITORY}/git/tags/{remote['sha']}"]))["object"]
    require(remote["type"] == "commit" and remote["sha"] == data["commit"], "Push the matching version tag before uploading; its remote commit must match the build.")
    env = dict(os.environ, GH_HOST="github.com")
    command = ["gh", "release", "create", "v" + version, "--repo", REPOSITORY, "--verify-tag", "--draft", "--title", "v" + version, "--notes-file", str(notes)]
    if "-" in version:
        command.append("--prerelease")
    run([*command, *[str(path) for path in sorted(directory.iterdir())]], env=env, capture=False)
    print("Draft uploaded. Review its assets and notes before publishing from GitHub Releases.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    subparsers = parser.add_subparsers(dest="command", required=True)
    for command in ("build", "verify", "draft"):
        sub = subparsers.add_parser(command)
        sub.add_argument("--version", required=True)
        sub.add_argument("--signing-key", default=os.environ.get("GPG_FINGERPRINT") or DEFAULT_SIGNING_KEY)
        if command == "build":
            sub.add_argument("--snapshot", action="store_true")
        if command == "draft":
            sub.add_argument("--notes-file", required=True)
    args = parser.parse_args()
    try:
        if args.command == "build":
            build(args)
        elif args.command == "verify":
            directory, _ = load_release(args)
            print(f"Verified release: {directory}")
        else:
            draft(args)
    except (ReleaseError, OSError, ValueError, zipfile.BadZipFile) as error:
        parser.exit(1, f"Release failed: {error}\n")


if __name__ == "__main__":
    main()
