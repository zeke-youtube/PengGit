"""Exercise a disposable PengGit instance through its HTTP API and the Git CLI."""

import concurrent.futures
import http.cookiejar
import io
import json
import os
from pathlib import Path
import secrets
import socket
import sqlite3
import subprocess
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
import zipfile

ROOT = Path(__file__).resolve().parents[1]
BINARY = ROOT / "bin" / "penggit"
MIB = 1024 * 1024


class Client:
    def __init__(self, origin):
        self.origin = origin
        self.http = urllib.request.build_opener(
            urllib.request.ProxyHandler({}),
            urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()),
        )

    def request(self, path, body=None, status=200):
        request = urllib.request.Request(
            self.origin + "/api/" + path,
            None if body is None else json.dumps(body).encode(),
            {"Content-Type": "application/json", "X-PengGit": "1"},
        )
        try:
            answer = self.http.open(request, timeout=15)
        except urllib.error.HTTPError as error:
            answer = error
        with answer:
            assert answer.status == status, f"{path}: HTTP {answer.status}, wanted {status}"
            if status != 200:
                return None
            if answer.headers.get_content_type() == "application/json":
                return json.load(answer)
            assert answer.headers["Content-Disposition"].startswith("attachment;")
            assert answer.headers["X-Content-Type-Options"] == "nosniff"
            return answer.read()

    def register(self, name):
        self.request("register", dict(name=name, email=name + "@example.test",
                                      password=secrets.token_urlsafe(24)))

    def token(self, name, scope="write", repo=""):
        item = self.request("tokens", dict(name=name, days=1, scope=scope, repo=repo))
        return item["token"]


def exercise(tmp, origin):
    owner, guest, public = [Client(origin) for _ in range(3)]
    owner.register("ice")
    guest.register("snow")
    repo = owner.request("repos", dict(name="demo", private=False, branch="main"))
    other = owner.request("repos", dict(name="team", private=True))
    base = "repos/ice/demo/"
    team = "repos/ice/team/"
    assert owner.request(base + "tree")["sha"] == ""
    public.request(team + "tree", status=404)
    write = owner.token("all")
    readonly = owner.token("view", "read")
    restricted = owner.token("one", repo=repo["id"])
    share = guest.token("guest")
    db = tmp / "server" / "penggit.db"
    store = db.parent / "repositories"
    bare = store / (repo["id"] + ".git")
    private = store / (other["id"] + ".git")
    assert (bare / "HEAD").read_text().strip() == "ref: refs/heads/main"

    askpass = tmp / "askpass"
    askpass.write_text('#!/bin/sh\ncase "$1" in *Username*) echo penggit;; *) printf "%s\\n" "$TEMP_PAT";; esac\n')
    askpass.chmod(0o700)
    work, clone = tmp / "local", tmp / "anonymous"
    work.mkdir()
    remote = origin + "/ice/demo.git"
    secret = origin + "/ice/team.git"

    def git(*args, cwd=work, token="", reject=False):
        env = dict(PATH=os.environ["PATH"], HOME=str(tmp), LC_ALL="C",
                   GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL="/dev/null",
                   GIT_TERMINAL_PROMPT="0", GIT_ASKPASS=str(askpass) if token else "/bin/false",
                   TEMP_PAT=token)
        result = subprocess.run(["git", *args], cwd=cwd, env=env, timeout=30, capture_output=True)
        if reject:
            assert result.returncode != 0, f"Unexpected success: {args}"
            return result.stderr.decode(errors="replace")
        if result.returncode:
            message = result.stderr.decode(errors="replace")
            if token:
                message = message.replace(token, "[redacted]")
            raise AssertionError(f"{args}: {message}")
        return result.stdout.decode().strip()

    def commit(message):
        git("add", ".")
        git("commit", "-m", message)
        return git("rev-parse", "HEAD")

    git("init")
    git("config", "user.name", "PengGit Test")
    git("config", "user.email", "test@example.test")
    readme = "# Penguins\n\n**Welcome**\n"
    (work / "README.md").write_text(readme)
    path = "nested/雪/測試.txt"
    (work / path).parent.mkdir(parents=True)
    (work / path).write_text("PengGit\n")
    binary = b"\0\xff" + os.urandom(128)
    (work / "test.bin").write_bytes(binary)
    (work / "link").symlink_to("README.md")
    first = commit("First commit")
    git("branch", "-M", "main")
    git("remote", "add", "origin", remote)
    for token in ("", readonly, share):
        git("push", "origin", "main", token=token, reject=True)
    git("push", "-u", "origin", "main", token=write)
    git("clone", remote, str(clone))
    assert (clone / path).read_text() == "PengGit\n"
    assert (clone / "test.bin").read_bytes() == binary
    assert public.request(base + "tree")["readme"] == readme
    assert public.request(base + "blob?path=test.bin")["binary"]
    assert public.request(base + "raw?path=test.bin") == binary
    assert public.request(base + "blob?path=link")["content"] == "README.md"
    with zipfile.ZipFile(io.BytesIO(public.request(base + "zip"))) as archive:
        assert archive.read(path) == b"PengGit\n"
        assert archive.read("link") == b"README.md"
        assert archive.read("test.bin") == binary
    print("PASS empty repo, push authorization, public clone, README API, binary, Unicode, symlink, ZIP")

    (work / path).write_text("PengGit V1\n")
    second = commit("Second commit")
    git("push", token=restricted)
    git("fetch", cwd=clone)
    git("pull", "--ff-only", cwd=clone)
    assert git("rev-parse", "HEAD", cwd=clone) == second
    git("switch", "-c", "feature/nested")
    git("push", "origin", "feature/nested", token=write)
    git("tag", "-a", "v1", "-m", "Release")
    git("push", "--tags", token=write)
    query = urllib.parse.urlencode(dict(path=path, ref="feature/nested"))
    assert public.request(base + "blob?" + query)["content"] == "PengGit V1\n"
    history = public.request(base + "commits?" + query)["commits"]
    assert [c["sha"] for c in history] == git("log", "--format=%H").splitlines()
    diff = owner.request(base + "commit?ref=" + second)
    assert diff["commits"][0]["parents"] == [first] and diff["files"] == [path]
    assert diff["added"] == diff["removed"] == 1 and "+PengGit V1" in diff["diff"]
    assert owner.request(base + "tree?ref=v1")["sha"] == second
    git("checkout", "main")
    git("push", "origin", "--delete", "feature/nested", token=write)
    git("push", "origin", "--delete", "v1", token=write)
    refs = owner.request(base + "refs")
    assert refs["tags"] == [] and refs["branches"] == ["main"]
    print("PASS fetch, pull, branches, annotated tags, history parity, diff and file views")

    git("push", secret, "main", token=write)
    for token in ("", restricted, share):
        git("clone", secret, str(tmp / "denied"), token=token, reject=True)
    git("clone", secret, str(tmp / "private"), token=readonly)
    owner.request(team + "members", dict(name="snow", role="read"))
    guest.request(team + "members", dict(action="accept"))
    git("clone", secret, str(tmp / "shared"), token=share)
    git("push", secret, "HEAD:refs/heads/collab", token=share, reject=True)
    owner.request(team + "members", dict(name="snow", role="write"))
    git("push", secret, "HEAD:refs/heads/collab", token=share)
    before_review = git("show-ref", cwd=private)
    pr = guest.request(team + "pulls", dict(title="Review branch", base="main", head="collab"))[0]
    guest.request(team + "pulls", dict(id=pr["id"], action="approve"), 403)
    owner.request(team + "pulls", dict(id=pr["id"], action="approve"))
    assert guest.request(team + "pulls")[0]["approvals"] == [{"author": "ice", "sha": second}]
    assert owner.request(team + "compare?base=main&ref=collab")["sha"] == second
    assert git("show-ref", cwd=private) == before_review
    print("PASS commit-specific review, comparison, no ref changes")
    owner.request(team + "members", dict(name="snow", role=""))
    git("ls-remote", secret, token=share, reject=True)
    tokens = {t["name"]: t for t in owner.request("tokens")}
    assert tokens["view"]["last"] > 0
    owner.request("revoke", dict(id=tokens["view"]["id"]))
    git("ls-remote", secret, token=readonly, reject=True)
    with sqlite3.connect(db) as con:
        con.execute("UPDATE tokens SET expires=1 WHERE id=?", (tokens["all"]["id"],))
    git("ls-remote", secret, token=write, reject=True)
    write = owner.token("renewed")
    print("PASS private clone, restricted token, collaborator roles, revocation, expiry")

    before = git("show-ref", cwd=bare)
    for action in ("tree", "blob", "commit", "refs", "merge", "upload"):
        owner.request(base + action, dict(name="main", body="denied"), status=405)
    assert git("show-ref", cwd=bare) == before
    owner.request(base + "tree?path=..%2Fother", status=400)
    owner.request(base + "tree?ref=--help", status=404)
    with concurrent.futures.ThreadPoolExecutor(max_workers=6) as pool:
        jobs = [pool.submit(git, "clone", remote, str(tmp / f"reader{i}")) for i in range(4)]
        jobs.extend(pool.submit(git, "push", "origin", "HEAD:refs/heads/w" + str(i),
                                token=write) for i in range(2))
        for job in jobs:
            job.result()
    assert set(owner.request(base + "refs")["branches"]) == {"main", "w0", "w1"}
    print("PASS read-only web routes, path validation, concurrent clones and pushes")

    (work / "huge").write_bytes(b"x" * (MIB + 1))
    commit("Oversized")
    assert "object too large" in git("push", token=write, reject=True)
    assert git("rev-parse", "main", cwd=bare) == second
    git("switch", "-c", "many", second)
    for i in range(24):
        (work / f"object-{i}").write_text(str(i))
    commit("Too many objects")
    assert "too many objects" in git("push", "origin", "many", token=write, reject=True)
    git("switch", "-c", "bigpack", second)
    (work / "pack").write_bytes(os.urandom(960000))
    commit("Over repository quota")
    assert "storage quota" in git("push", "origin", "bigpack", token=write, reject=True)
    (work / "pack").write_bytes(os.urandom(960000))
    commit("Over request limit")
    assert "413" in git("-c", "http.postBuffer=3000000", "push", "origin", "bigpack",
                        token=write, reject=True)
    git("switch", "-c", "budget", second)
    (work / "random").write_bytes(os.urandom(820000))
    commit("Within limits")
    # Force chunked transport for a valid upload, then test the cumulative cap.
    git("-c", "http.postBuffer=65536", "push", secret, "budget", token=write)
    git("switch", "-c", "excess", second)
    (work / "random").write_bytes(os.urandom(820000))
    commit("Over combined quota")
    assert "storage quota" in git("push", "origin", "excess", token=write, reject=True)
    owner.request("orgs", dict(name="nest"))
    owner.request("repos", dict(owner="nest", name="overflow", private=True))
    assert "storage quota" in git("push", origin + "/nest/overflow.git", "excess", token=write, reject=True)
    print("PASS shared owner quota across personal and organization repositories")
    assert set(owner.request(base + "refs")["branches"]) == {"main", "w0", "w1"}
    print("PASS chunked upload, blob/count/request limits and repository/owner quotas")

    owner.request(base + "settings", dict(name="renamed", private=False))
    git("ls-remote", remote, reject=True)
    git("clone", origin + "/ice/renamed.git", str(tmp / "renamed"))
    assert owner.request("repos/ice/renamed")["id"] == repo["id"]
    for path in (bare, private):
        git("fsck", "--full", cwd=path)
    delete = "repos/ice/renamed/delete"
    owner.request(delete, dict(confirm="demo"), status=403)
    owner.request(delete, dict(confirm="renamed"))
    assert not bare.exists() and private.exists()
    git("ls-remote", origin + "/ice/renamed.git", token=write, reject=True)
    print("PASS rename, confirmed deletion, git fsck --full")


def main():
    with tempfile.TemporaryDirectory(prefix="penggit-test-") as tmpdir:
        tmp = Path(tmpdir)
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            port = str(sock.getsockname()[1])
        origin = "http://127.0.0.1:" + port
        env = dict(PATH=os.environ["PATH"], HOME=tmpdir, PENGGIT_PORT=port,
                   PENGGIT_DATA_DIR=str(tmp / "server"), PENGGIT_PUBLIC_URL=origin,
                   PENGGIT_USER_BYTES="1500000", PENGGIT_BLOB_BYTES=str(MIB),
                   PENGGIT_OBJECTS="20", PENGGIT_REPO_BYTES="900000",
                   PENGGIT_PUSH_BYTES="1500000")
        server = subprocess.Popen([BINARY], cwd=ROOT, env=env)
        try:
            for _ in range(100):
                if server.poll() is not None:
                    raise RuntimeError("Test instance exited during startup")
                try:
                    Client(origin).request("me")
                    break
                except urllib.error.URLError:
                    time.sleep(0.05)
            else:
                raise RuntimeError("Test instance unavailable")
            exercise(tmp, origin)
        finally:
            server.terminate()
            server.wait(timeout=20)


if __name__ == "__main__":
    main()
