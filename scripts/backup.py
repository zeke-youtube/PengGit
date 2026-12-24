#!/usr/bin/env python3
"""Offline PengGit snapshots. Use only on trusted, owner-controlled filesystems."""
import argparse
from contextlib import closing, contextmanager
from datetime import datetime, timezone
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import sqlite3
import subprocess
import sys
import tarfile
import tempfile
import uuid

NAME = re.compile(r"penggit-\d{8}T\d{12}Z-[a-f0-9]{12}")
FORMAT = "penggit-offline-v1"


def require(condition, message):
    if not condition:
        raise ValueError(message)


@contextmanager
def offline(data):
    with (data / ".lock").open("a+b") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise ValueError("PengGit is running. Stop the server before backup or restore.")
        yield


def sha256(path):
    digest = hashlib.sha256()
    with path.open("rb") as f:
        for block in iter(lambda: f.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def inventory(root):
    # Keep empty ref directories and the execute bit on server-managed hooks.
    result = {}
    require(not root.is_symlink() and root.is_dir(), "Missing payload or unexpected symlink")
    for path in sorted(root.rglob("*")):
        require(not path.is_symlink(), "Symlink in snapshot")
        name = path.relative_to(root).as_posix()
        if path.is_dir():
            result[name] = {"dir": True}
        else:
            require(path.is_file(), "Unexpected special file")
            result[name] = {"sha256": sha256(path), "exec": bool(path.stat().st_mode & 0o100)}
    return result


def manifest(path):
    file = path / "manifest.json"
    require(not file.is_symlink() and file.is_file(), "Missing manifest")
    record = json.loads(file.read_text())
    require(record.get("format") == FORMAT, "Unknown backup format")
    return record


def check_payload(root, record):
    require(inventory(root) == record["files"], "Snapshot integrity mismatch")
    db = root / "penggit.db"
    with closing(sqlite3.connect(db.as_uri()+"?mode=ro&immutable=1", uri=True)) as con:
        con.execute("PRAGMA trusted_schema=OFF")
        require(con.execute("PRAGMA integrity_check").fetchall() == [("ok",)],
                "SQLite integrity check failed")
        require(not con.execute("PRAGMA foreign_key_check").fetchone(),
                "SQLite foreign key violation")
        repos = {row[0]+".git" for row in con.execute("SELECT id FROM repos")}
    directory = root / "repositories"
    require({p.name for p in directory.iterdir()} == repos, "Git directories disagree with database")
    for repo in sorted(directory.iterdir()):
        require(repo.is_dir() and (repo / "HEAD").is_file(), "Missing bare repository")
        require((repo / "hooks/pre-receive").is_file() and
                (repo / "hooks/pre-receive").stat().st_mode & 0o100,
                "Missing executable receive hook")
        subprocess.run(["git", "--git-dir", str(repo), "fsck", "--full"], check=True,
                       env={"PATH": os.environ["PATH"], "GIT_CONFIG_NOSYSTEM": "1",
                            "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_NO_REPLACE_OBJECTS": "1"},
                       stdout=subprocess.DEVNULL)


def verify(path):
    record = manifest(path)
    check_payload(path / "payload", record)
    return record


def upload(snapshot, remote):
    # Fail closed on typos and on plain storage remotes. Never remove remote objects.
    require(re.fullmatch("[a-zA-Z][a-zA-Z0-9_-]*", remote), "Use a bare rclone remote name")
    remotes = subprocess.check_output(["rclone", "listremotes", "--long"], text=True)
    require([remote+":", "crypt"] in [line.split() for line in remotes.splitlines()],
            "BACKUP_R2_REMOTE must name a configured rclone crypt remote")
    with tempfile.TemporaryDirectory(dir=snapshot.parent) as tmp:
        archive = Path(tmp) / (snapshot.name+".tar")
        with tarfile.open(archive, "w") as tar:
            tar.add(snapshot, arcname=snapshot.name)
        destination = remote+":penggit"
        subprocess.run(["rclone", "copy", "--immutable", tmp, destination], check=True)
        subprocess.run(["rclone", "check", "--download", "--one-way", tmp, destination],
                       check=True)


def retain(output, keep, source):
    candidates = []
    for path in output.iterdir():
        if not NAME.fullmatch(path.name) or path.is_symlink() or not path.is_dir():
            continue
        try:
            record = manifest(path)
            if record.get("source") == source and record.get("id") == path.name:
                candidates.append(path)
        except (ValueError, OSError):
            continue
    for old in sorted(candidates, reverse=True)[keep:]:
        shutil.rmtree(old)


def backup(data, output):
    keep = int(os.getenv("BACKUP_KEEP") or "7")
    require(keep > 0, "BACKUP_KEEP must be positive")
    require(output != data and data not in output.parents and output not in data.parents,
            "Use separate backup and data directories")
    require(data.is_dir(), "Missing data directory")
    output.mkdir(mode=0o700, parents=True, exist_ok=True)
    source = hashlib.sha256(os.fsencode(data)).hexdigest()
    with offline(data), tempfile.TemporaryDirectory(dir=output) as tmp:
        stamp = datetime.now(timezone.utc)
        name = stamp.strftime("penggit-%Y%m%dT%H%M%S%fZ-") + uuid.uuid4().hex[:12]
        stage = Path(tmp) / name
        payload = stage / "payload"
        payload.mkdir(parents=True)
        db = data / "penggit.db"
        require(db.is_file() and not db.is_symlink(), "Missing PengGit database")
        with closing(sqlite3.connect(db.as_uri()+"?mode=ro", uri=True)) as con, \
                closing(sqlite3.connect(payload / "penggit.db")) as dest:
            con.backup(dest)
        # Never follow links into files outside the data root.
        repos = data / "repositories"
        require(repos.is_dir() and not repos.is_symlink(), "Missing repository root")
        shutil.copytree(repos, payload / "repositories", symlinks=True)
        record = {"format": FORMAT, "id": name, "source": source, "created": stamp.isoformat(),
                  "files": inventory(payload)}
        (stage / "manifest.json").write_text(json.dumps(record, sort_keys=True, indent=2)+"\n")
        verify(stage)
        final = output / name
        stage.rename(final)
        print(final, flush=True)
        remote = os.getenv("BACKUP_R2_REMOTE")
        if remote:
            upload(final, remote)
        retain(output, keep, source)
        with tempfile.NamedTemporaryFile(dir=data, mode="w", delete=False) as status:
            status.write(stamp.isoformat()+"\n")
        os.replace(status.name, data / "last-backup")


def restore(snapshot, target):
    require(not target.exists() and not target.is_symlink(), "RESTORE_DIR must not already exist")
    require(snapshot != target and snapshot not in target.parents, "Restore outside the snapshot")
    record = verify(snapshot)
    # Validate the second copy before making any data visible.
    target.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=target.parent) as tmp:
        stage = Path(tmp) / "restored"
        shutil.copytree(snapshot / "payload", stage, symlinks=True)
        check_payload(stage, record)
        # Reserve a fresh destination atomically. Refuse even an empty existing one.
        target.mkdir(mode=0o700)
        with offline(target):
            (stage / "repositories").rename(target / "repositories")
            (stage / "penggit.db").rename(target / "penggit.db")
    print(target)


def main():
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["backup", "verify", "restore"])
    args = parser.parse_args()
    data = Path(os.getenv("PENGGIT_DATA_DIR") or "data").resolve()
    if args.action == "backup":
        backup(data, Path(os.getenv("BACKUP_DIR") or "backups").resolve())
    else:
        require(os.getenv("BACKUP"), "Set BACKUP to an existing snapshot directory")
        snapshot = Path(os.environ["BACKUP"]).resolve()
        if args.action == "verify":
            verify(snapshot)
            print("Verified", snapshot)
        else:
            require(os.getenv("RESTORE_DIR"), "Set RESTORE_DIR to a fresh path")
            target = Path(os.environ["RESTORE_DIR"]).absolute()
            require(target.resolve() != data and data not in target.resolve().parents,
                    "Choose a restore path outside the live data directory")
            restore(snapshot, target)


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, KeyError, sqlite3.Error, subprocess.SubprocessError) as exc:
        sys.exit(f"Backup operation failed: {exc}")
