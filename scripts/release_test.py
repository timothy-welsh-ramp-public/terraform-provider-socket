"""Release asset layout, signing policy, tamper detection, and upload guards."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import release as rel


class ReleaseTests(unittest.TestCase):
    def test_versions_reject_ambiguous_or_unsafe_tags(self):
        for version in ("", "1.2", "01.2.3", "1.2.3-01", "1.2.3+metadata", "1.2.3/other", "1.2.3;command"):
            with self.subTest(version=version), self.assertRaises(rel.ReleaseError):
                rel.parse_version(version)
        for version in ("0.1.0", "v1.2.3", "1.2.3-rc.1"):
            self.assertEqual(rel.parse_version(version), version.removeprefix("v"))

    def test_release_requires_matching_local_tag(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            with patch.object(rel, "ROOT", root):
                rel.run(["git", "init", "--template="])
                (root / "LICENSE").write_text("Test license fixture")
                rel.run(["git", "add", "LICENSE"])
                commit_command = ["git", "-c", "user.name=Release test", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "Fixture"]
                rel.run(commit_command)
                with self.assertRaisesRegex(rel.ReleaseError, "Missing local tag v0.1.0.*git tag -a v0.1.0"):
                    rel.clean_commit("0.1.0")
                rel.run(["git", "-c", "tag.gpgsign=false", "tag", "v0.1.0"])
                self.assertEqual(rel.clean_commit("0.1.0"), rel.run(["git", "rev-parse", "HEAD"]))
                rel.run(commit_command)
                with self.assertRaisesRegex(rel.ReleaseError, "tag must point to HEAD"):
                    rel.clean_commit("0.1.0")

    def test_small_or_non_rsa_signing_keys_are_rejected(self):
        fingerprint = "A" * 40
        for algorithm, bits in (("1", "2048"), ("1", "3072"), ("22", "4096")):
            output = f"pub:u:{bits}:{algorithm}:key:0:0:::::sc:\nfpr:::::::::{fingerprint}:\n"
            with self.subTest(algorithm=algorithm, bits=bits), patch.object(rel, "run", return_value=output):
                with self.assertRaisesRegex(rel.ReleaseError, "at least 4096 bits"):
                    rel.validate_signing_key(fingerprint)

    def test_snapshot_receipt_is_not_eligible_for_upload(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "dist").mkdir()
            (root / "dist/0.1.0.json").write_text(json.dumps({"version": "0.1.0", "snapshot": True, "includes_license": True}))
            args = argparse.Namespace(version="0.1.0", signing_key="A" * 40)
            with patch.object(rel, "ROOT", root), patch.object(rel, "run") as run:
                with self.assertRaisesRegex(rel.ReleaseError, "snapshots cannot be uploaded"):
                    rel.load_release(args)
                run.assert_not_called()

    def test_draft_upload_refuses_another_github_account(self):
        with tempfile.TemporaryDirectory() as directory:
            notes = Path(directory) / "notes.md"
            notes.write_text("Test release notes")
            args = argparse.Namespace(notes_file=str(notes))
            with patch.object(rel, "load_release", return_value=(Path(directory), {})), patch.object(rel, "run", return_value="different-account") as run:
                with self.assertRaisesRegex(rel.ReleaseError, "authenticate as timothy-welsh-ramp-public"):
                    rel.draft(args)
                self.assertEqual(run.call_count, 1)
                self.assertNotIn("create", run.call_args.args[0])

    def test_draft_upload_refuses_wrong_remote_tag(self):
        with tempfile.TemporaryDirectory() as directory:
            notes = Path(directory) / "notes.md"
            notes.write_text("Test release notes")
            args = argparse.Namespace(notes_file=str(notes))
            replies = [rel.ACCOUNT, json.dumps({"private": False}), json.dumps({"object": {"type": "commit", "sha": "wrong"}})]
            with patch.object(rel, "load_release", return_value=(Path(directory), {"version": "0.1.0", "commit": "expected"})), patch.object(rel, "run", side_effect=replies) as run:
                with self.assertRaisesRegex(rel.ReleaseError, "remote commit must match"):
                    rel.draft(args)
                self.assertTrue(all("create" not in call.args[0] for call in run.call_args_list))


@unittest.skipUnless(shutil.which("gpg") and shutil.which("gpgconf"), "GnuPG is required for release signing tests")
class SignedArtifactTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.keyring = tempfile.TemporaryDirectory(prefix="socket-key-", dir="/tmp")
        Path(cls.keyring.name).chmod(0o700)
        cls.environment = patch.dict(os.environ, {"GNUPGHOME": cls.keyring.name})
        cls.environment.start()
        try:
            rel.run(["gpg", "--batch", "--pinentry-mode", "loopback", "--passphrase", "", "--quick-generate-key", "Socket test fixture <fixture@example.invalid>", "rsa4096", "sign", "1d"])
            records = rel.run(["gpg", "--with-colons", "--list-keys"]).splitlines()
            cls.fingerprint = next(line.split(":")[9] for line in records if line.startswith("fpr:"))
        except BaseException:
            cls.tearDownClass()
            raise

    @classmethod
    def tearDownClass(cls):
        subprocess.run(["gpgconf", "--kill", "gpg-agent"], capture_output=True)
        cls.environment.stop()
        cls.keyring.cleanup()

    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="socket-release-test-assets-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.assets = self.root / "assets"
        self.assets.mkdir()
        self.version = "0.1.0"
        binary, license_path = self.root / "binary", self.root / "LICENSE"
        binary.write_bytes(b"test binary fixture")
        license_path.write_text("Test license fixture")
        archives, manifest, self.sums = rel.names(self.version)
        for (system, _), name in zip(rel.PLATFORMS, archives):
            rel.write_zip(self.assets / name, binary, self.version, system, 1700000000, license_path)
        (self.assets / manifest).write_text('{"version":1,"metadata":{"protocol_versions":["6.0"]}}')
        self.sign()

    def sign(self):
        sums = self.assets / self.sums
        sums.write_text(rel.checksums(self.assets, self.version))
        rel.run(["gpg", "--batch", "--yes", "--no-armor", "--local-user", self.fingerprint + "!", "--detach-sign", "--output", str(sums) + ".sig", str(sums)])

    def verify(self):
        rel.verify_artifacts(self.assets, self.version, self.fingerprint)

    def test_signed_release_verifies_with_binary_signature(self):
        self.verify()
        self.assertFalse((self.assets / (self.sums + ".sig")).read_bytes().startswith(b"-----BEGIN"))

    def test_modified_archive_fails_checksum_validation(self):
        archive = next(self.assets.glob("*.zip"))
        archive.write_bytes(archive.read_bytes() + b"tamper")
        with self.assertRaisesRegex(rel.ReleaseError, "checksums"):
            self.verify()

    def test_modified_checksums_fail_signature_validation(self):
        archive = next(self.assets.glob("*.zip"))
        archive.write_bytes(archive.read_bytes() + b"tamper")
        (self.assets / self.sums).write_text(rel.checksums(self.assets, self.version))
        with self.assertRaises(rel.ReleaseError):
            self.verify()

    def test_unexpected_asset_is_not_eligible_for_upload(self):
        (self.assets / ".env").write_text("fixture")
        with self.assertRaisesRegex(rel.ReleaseError, "unexpected files"):
            self.verify()

    def test_signed_archive_with_path_traversal_is_rejected(self):
        archive = next(self.assets.glob("*.zip"))
        with zipfile.ZipFile(archive, "a") as zipped:
            zipped.writestr("../outside", b"fixture")
        self.sign()
        with self.assertRaisesRegex(rel.ReleaseError, "ZIP layout"):
            self.verify()

    def test_signed_manifest_with_wrong_protocol_is_rejected(self):
        manifest = self.assets / rel.names(self.version)[1]
        manifest.write_text('{"version":1,"metadata":{"protocol_versions":["5.0"]}}')
        self.sign()
        with self.assertRaisesRegex(rel.ReleaseError, "protocol 6.0"):
            self.verify()


if __name__ == "__main__":
    unittest.main()
