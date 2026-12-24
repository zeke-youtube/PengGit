#!/usr/bin/env python3
"""Test Git and git-credential-oauth with a temporary loopback PengGit instance."""
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request

from integration import ROOT, BINARY, Client


def consent(client, url, decision):
    with client.http.open(url, timeout=5) as page:
        html = page.read().decode()
    ticket = re.search('name="ticket" value="([a-f0-9]+)"', html).group(1)
    data = urllib.parse.urlencode(dict(ticket=ticket, decision=decision)).encode()
    req = urllib.request.Request(url, data, {"Origin": client.origin})
    with client.http.open(req, timeout=5) as callback:
        assert callback.status == 200


def browser(url):
    # This process stands in only for the browser UI. The helper starts the
    # real PKCE listener, exchanges the authorization code and replies to Git.
    origin = os.environ["TEST_ORIGIN"]
    assert re.fullmatch(r"http://127\.0\.0\.1:[0-9]+", origin)
    assert url.startswith(origin + "/oauth/authorize?")
    query = urllib.parse.parse_qs(urllib.parse.urlparse(url).query)
    assert query["code_challenge_method"] == ["S256"]
    assert query["client_id"] == ["penggit-cli"]
    if os.environ.get("TEST_BROWSER") == "chromium":
        from playwright.sync_api import sync_playwright
        with sync_playwright() as pw:
            app = pw.chromium.launch(executable_path=shutil.which("chromium"))
            page = app.new_page()
            page.set_default_timeout(10000)
            page.goto(url)
            page.fill('input[name=name]', 'ice')
            page.fill('input[name=password]', os.environ["TEST_PASSWORD"])
            page.click('form button')
            with page.expect_response(lambda res: res.request.method == "POST" and "/oauth/authorize" in res.url) as result:
                page.click('button[value="' + os.environ["TEST_DECISION"] + '"]')
            assert result.value.status == 303
            page.wait_for_url(lambda address: not address.startswith(origin + "/"))
            app.close()
        return
    client = Client(origin)
    client.request("login", dict(name="ice", password=os.environ["TEST_PASSWORD"]))
    consent(client, url, os.environ["TEST_DECISION"])


def check(directory, origin):
    client = Client(origin)
    password = secrets.token_urlsafe(24)
    client.request("register", dict(name="ice", email="ice@example.test", password=password))
    client.request("repos", dict(name="sample", private=True, branch="main"))
    env = dict(HOME=str(directory), PATH=os.environ["PATH"], GIT_TERMINAL_PROMPT="0",
               GIT_CONFIG_NOSYSTEM="1", TEST_ORIGIN=origin, TEST_PASSWORD=password,
               TEST_DECISION="allow", TEST_BROWSER=os.environ.get("TEST_BROWSER",""))

    def git(*args, deny=False):
        result = subprocess.run(["git", *args], cwd=directory, env=env,
                                capture_output=True, timeout=45)
        assert (result.returncode != 0) == deny, f"Unexpected result for git {args[0]}"
        return result.stdout

    key = "credential." + origin + "."
    for option, value in {
        "helper": "oauth", "oauthClientId": "penggit-cli",
        "oauthScopes": "read_repository write_repository",
        "oauthAuthURL": "/oauth/authorize", "oauthTokenURL": "/oauth/token",
        "oauthDeviceAuthURL": "/oauth/device/code", "oauthBrowser": str(Path(__file__).resolve()),
    }.items():
        git("config", "--global", key + option, value)
    remote = origin + "/ice/sample.git"
    git("init", "-b", "main")
    git("config", "user.name", "Test")
    git("config", "user.email", "ice@example.test")
    (directory / "README.md").write_text("OAuth test")
    git("add", "README.md")
    git("commit", "-m", "Initial")
    env["TEST_DECISION"] = "deny"
    git("ls-remote", remote, deny=True)
    assert client.request("tokens") == []
    env["TEST_DECISION"] = "allow"
    git("push", remote, "main")
    git("clone", remote, "copy")
    assert (directory / "copy" / "README.md").read_text() == "OAuth test"
    tokens = client.request("tokens")
    assert len(tokens) == 2 and all(t["scope"] == "write" and t["last"] for t in tokens)
    print("PASS OAuth helper PKCE, denial, authorized private push and clone")

    git("config", "--global", key + "helper", "oauth -device")
    git("config", "--global", key + "oauthScopes", "read_repository")
    with tempfile.TemporaryFile() as log:
        proc = subprocess.Popen(["git", "ls-remote", remote], cwd=directory, env=env,
                                stdout=subprocess.DEVNULL, stderr=log)
        try:
            for _ in range(100):
                data = os.pread(log.fileno(), 4096, 0)
                code = re.search(rb"enter code ([A-F0-9]+) at ", data)
                if code:
                    consent(client, origin + "/oauth/device?user_code=" + code[1].decode(), "allow")
                    break
                time.sleep(0.1)
            else:
                raise AssertionError("Helper did not produce a device authorization request")
            assert proc.wait(timeout=20) == 0
        finally:
            if proc.poll() is None:
                proc.terminate()
                proc.wait()
    assert client.request("tokens")[0]["scope"] == "read"
    print("PASS OAuth helper device grant for private ls-remote")


def main():
    if not shutil.which("git-credential-oauth"):
        sys.exit("Install git-credential-oauth v0.18.1 and add it to PATH.")
    subprocess.run(["git-credential-oauth", "version"], check=True)
    with tempfile.TemporaryDirectory(prefix="penggit-helper-") as directory:
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            port = str(sock.getsockname()[1])
        origin = "http://127.0.0.1:" + port
        env = dict(PATH=os.environ["PATH"], HOME=directory, PENGGIT_PORT=port,
                   PENGGIT_DATA_DIR=directory + "/data", PENGGIT_PUBLIC_URL=origin)
        server = subprocess.Popen([BINARY], cwd=ROOT, env=env)
        try:
            for _ in range(100):
                if server.poll() is not None:
                    raise RuntimeError("Server startup failed")
                try:
                    Client(origin).request("me")
                    break
                except urllib.error.URLError:
                    time.sleep(0.05)
            else:
                raise RuntimeError("Test server unavailable")
            check(Path(directory), origin)
        finally:
            server.terminate()
            server.wait(timeout=20)


if __name__ == "__main__":
    if len(sys.argv) == 2:
        # The helper starts receiving callbacks only after oauthBrowser exits.
        # Match an asynchronous OS browser launcher on the Linux test host.
        if os.fork() == 0:
            browser(sys.argv[1])
    else:
        main()
