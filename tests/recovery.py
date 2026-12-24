"""Restore an offline snapshot and use it as a new, independent Git server."""
from contextlib import contextmanager
import os
from pathlib import Path
import secrets
import socket
import subprocess
import sys
import tempfile

from accounts import start
from integration import Client, ROOT


@contextmanager
def running(data):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = str(sock.getsockname()[1])
    origin = "http://127.0.0.1:" + port
    server = start(dict(PATH=os.environ["PATH"], HOME=str(data.parent), PENGGIT_PORT=port,
                        PENGGIT_PUBLIC_URL=origin, PENGGIT_DATA_DIR=str(data)))
    try:
        yield Client(origin)
    finally:
        server.terminate()
        server.wait(timeout=20)


def recovery(tmp):
    live, restored = tmp / "data", tmp / "restored"
    work, clone = tmp / "work", tmp / "clone"
    account = dict(name="snow", email="snow@example.test", password=secrets.token_urlsafe(24))
    env = dict(PATH=os.environ["PATH"], HOME=str(tmp), GIT_CONFIG_NOSYSTEM="1",
               GIT_CONFIG_GLOBAL="/dev/null", GIT_TERMINAL_PROMPT="0")
    askpass = tmp / "askpass"
    askpass.write_text('#!/bin/sh\ncase "$1" in *Username*) echo snow;; *) printf "%s\\n" "$TEMP_PAT";; esac\n')
    askpass.chmod(0o700)

    def git(*args, cwd=tmp, token="", denied=False):
        config = dict(env, TEMP_PAT=token, GIT_ASKPASS=str(askpass) if token else "/bin/false")
        command = ["git", "-c", "user.name=Test", "-c", "user.email=snow@example.test", *args]
        result = subprocess.run(command, cwd=cwd, env=config, capture_output=True, timeout=30)
        assert (result.returncode != 0) == denied, f"Unexpected result for git {args[0]}"
        return result.stdout.strip().decode()

    def commit(folder, text):
        (folder / "README.md").write_text(text)
        git("add", "README.md", cwd=folder)
        git("commit", "-m", text, cwd=folder)
        return git("rev-parse", "HEAD", cwd=folder)

    with running(live) as original:
        original.request("register", account)
        repo = original.request("repos", dict(name="backup", private=True, branch="main"))
        token = original.token("recovery test", repo=repo["id"])
        git("init", "-b", "main", work)
        first = commit(work, "Before backup")
        git("push", original.origin + "/snow/backup.git", "main", cwd=work, token=token)

    def snapshot(action, **params):
        config = dict(env, PENGGIT_DATA_DIR=str(live), RESTORE_DIR=str(restored),
                      BACKUP_DIR=str(tmp / "snapshots"), **params)
        command = [sys.executable, ROOT / "scripts/backup.py", action]
        return subprocess.run(command, env=config, check=True, capture_output=True,
                              text=True, timeout=30).stdout.strip()

    backup = snapshot("backup")
    snapshot("verify", BACKUP=backup)
    snapshot("restore", BACKUP=backup)
    with running(restored) as recovered:
        url = recovered.origin + "/snow/backup.git"
        git("clone", url, tmp / "denied", denied=True)
        recovered.request("login", account)
        assert recovered.request("repos/snow/backup")["id"] == repo["id"]
        git("clone", url, clone, token=token)
        assert git("rev-parse", "HEAD", cwd=clone) == first
        assert (clone / "README.md").read_text() == "Before backup"
        second = commit(clone, "After recovery")
        git("push", "origin", "main", cwd=clone, token=token)
        history = recovered.request("repos/snow/backup/commits")["commits"]
        assert [item["sha"] for item in history] == [second, first]
    for folder, expected in ((live, first), (restored, second)):
        bare = folder / "repositories" / (repo["id"] + ".git")
        assert git("rev-parse", "main", cwd=bare) == expected
        git("fsck", "--full", cwd=bare)
    print("PASS independent restore, original credentials, private clone, push, history and fsck")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="penggit-recovery-") as directory:
        recovery(Path(directory))
