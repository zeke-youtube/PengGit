"""PengGit backup drill. All data, credentials and remotes are temporary."""
import fcntl
import os
from pathlib import Path
import secrets
import shutil
import sqlite3
import subprocess
import sys
import tarfile
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]


class BackupTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.live = self.root / "data"
        self.out = self.root / "copies"
        self.target = self.root / "restored"
        self.env = dict(PATH=os.environ["PATH"], HOME=str(self.root),
                        PENGGIT_DATA_DIR=str(self.live), BACKUP_DIR=str(self.out),
                        RESTORE_DIR=str(self.target), BACKUP_KEEP="2",
                        GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL="/dev/null",
                        GIT_AUTHOR_NAME="Fixture", GIT_AUTHOR_EMAIL="test@example.invalid",
                        GIT_COMMITTER_NAME="Fixture", GIT_COMMITTER_EMAIL="test@example.invalid")
        self.live.mkdir()
        # Leave SQLite open to exercise the WAL case.
        db = sqlite3.connect(self.live / "penggit.db")
        self.addCleanup(db.close)
        db.execute("PRAGMA journal_mode=WAL")
        db.executescript((ROOT / "backend/cmd/penggit/schema.sql").read_text())
        self.repo = Path("repositories/fixture.git")
        db.execute("INSERT INTO repos (id, owner, name, branch) VALUES ('fixture','alice','test','main')")
        db.commit()
        self.assertGreater((self.live / "penggit.db-wal").stat().st_size, 0)
        self.git("init", "--bare", "--template=", "-b", "main", self.live/self.repo)
        hooks = self.live / self.repo / "hooks"
        hooks.mkdir()
        (hooks / "pre-receive").write_text('#!/bin/sh\nexit 0\n')
        (hooks / "pre-receive").chmod(0o700)
        self.git("init", "-b", "main")
        (self.root / "readme").write_text("Backup drill\n")
        self.git("add", "readme")
        self.git("commit", "-m", "Fixture")
        self.git("push", self.live / self.repo, "main")

    def git(self, *args):
        return subprocess.run(["git", *args], cwd=self.root, env=self.env, capture_output=True,
                              text=True, check=True).stdout.strip()

    def action(self, verb, fail=False, **opts):
        cmd = [sys.executable, str(ROOT / "scripts/backup.py"), verb]
        result = subprocess.run(cmd, env={**self.env, **opts}, capture_output=True, text=True)
        self.assertEqual(result.returncode != 0, fail, result.stderr)
        return result.stdout.strip()

    def test_recovery(self):
        with (self.live / ".lock").open("a+") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX)
            self.action("backup", fail=True)
        copy = Path(self.action("backup"))
        self.assertTrue((self.live / "last-backup").is_file())
        self.env["BACKUP"] = str(copy)
        self.action("verify")
        self.action("restore")
        self.assertEqual(self.git("rev-parse", "HEAD"),
                         self.git("--git-dir", self.target/self.repo, "rev-parse", "main"))
        self.git("--git-dir", self.target/self.repo, "fsck", "--full")
        db = sqlite3.connect(self.target / "penggit.db")
        self.addCleanup(db.close)
        self.assertEqual(db.execute("SELECT name FROM repos").fetchone()[0], "test")
        self.assertTrue(os.access(self.target/self.repo/"hooks/pre-receive", os.X_OK))
        self.action("restore", fail=True)
        self.action("restore", fail=True, RESTORE_DIR=str(self.live))
        (copy / "payload" / self.repo / "HEAD").write_text("broken")
        self.action("verify", fail=True)
        self.action("restore", fail=True, RESTORE_DIR=str(self.root/"fresh"))
        self.assertFalse((self.root / "fresh").exists())

    def test_retention(self):
        self.action("backup", fail=True, BACKUP_KEEP="0")
        oldest = Path(self.action("backup"))
        other = self.out / "unrelated"
        other.mkdir()
        newer = Path(self.action("backup"))
        newest = Path(self.action("backup"))
        self.assertEqual(set(self.out.iterdir()), {newer, newest, other})
        self.assertFalse(oldest.exists())
        (self.live / self.repo / "link").symlink_to(self.root)
        self.action("backup", fail=True)
        self.assertTrue(newer.exists())

    @unittest.skipUnless(shutil.which("rclone"), "optional rclone unavailable")
    def test_crypt(self):
        self.env.update(RCLONE_CONFIG=str(self.root / "rclone.conf"),
                        RCLONE_CONFIG_LOCAL_TYPE="local",
                        RCLONE_CONFIG_VAULT_TYPE="crypt",
                        RCLONE_CONFIG_VAULT_REMOTE=str(self.root / "encrypted"))
        result = subprocess.run(["rclone", "obscure", "-"], input=secrets.token_hex(32),
                                capture_output=True, text=True, env=self.env, check=True)
        self.env["RCLONE_CONFIG_VAULT_PASSWORD"] = result.stdout.strip()
        self.action("backup", fail=True, BACKUP_R2_REMOTE="local")
        copy = Path(self.action("backup", BACKUP_R2_REMOTE="vault"))
        self.assertFalse(list((self.root / "encrypted").rglob("*.tar")))
        archive = self.root / "download.tar"
        subprocess.run(["rclone", "copyto", "vault:penggit/"+copy.name+".tar", archive],
                       check=True, capture_output=True, env=self.env)
        with tarfile.open(archive) as tar:
            tar.extractall(self.root / "download", filter="data")
        self.action("verify", BACKUP=str(self.root/"download"/copy.name))


if __name__ == "__main__":
    unittest.main()
