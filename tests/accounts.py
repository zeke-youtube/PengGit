"""Black box account, OAuth and moderation checks. Uses only disposable data."""
import base64
import hashlib
import hmac
import json
import os
from pathlib import Path
import re
import secrets
import socket
import subprocess
import tempfile
import time
from urllib import parse, request, error

from integration import Client, ROOT, BINARY


def start(env):
    proc = subprocess.Popen([BINARY], env=env, cwd=ROOT)
    for _ in range(100):
        if proc.poll() is not None:
            raise RuntimeError("server stopped")
        try:
            Client(env["PENGGIT_PUBLIC_URL"]).request("me")
            return proc
        except error.URLError:
            time.sleep(.05)
    proc.terminate()
    raise RuntimeError("startup timeout")


def oauth(user):
    def submit(endpoint, fields, status=200):
        req = request.Request(user.origin + "/oauth/" + endpoint, parse.urlencode(fields).encode(),
                              {"Origin": user.origin})
        try:
            response = user.http.open(req, timeout=5)
        except error.HTTPError as err:
            response = err
        with response:
            assert response.status == status
            if response.headers.get_content_type() == "application/json":
                return json.load(response)
            return response.read()

    client = dict(client_id="penggit-cli")
    d = submit("device/code", dict(**client, scope="read_repository"))
    fields = dict(**client, grant_type="urn:ietf:params:oauth:grant-type:device_code",
                  device_code=d["device_code"])
    assert submit("token", fields, 400)["error"] == "authorization_pending"
    with user.http.open(d["verification_uri_complete"]) as reply:
        ticket = re.search(rb'name="ticket" value="([0-9a-f]+)"', reply.read())[1].decode()
    consent = dict(ticket=ticket, decision="allow")
    submit("device", consent)
    submit("device", consent, 400)
    # Device polling has a minimum interval.
    time.sleep(5)
    result = submit("token", fields)
    submit("token", fields, 400)
    renew = dict(**client, grant_type="refresh_token", refresh_token=result["refresh_token"])
    new = submit("token", renew)
    assert result["access_token"] != new["access_token"] and result["refresh_token"] != new["refresh_token"]
    submit("token", renew, 400)
    tokens = user.request("tokens")
    assert len(tokens) == 1 and tokens[0]["scope"] == "read"
    user.request("revoke", dict(id=tokens[0]["id"]))
    submit("token", dict(renew, refresh_token=new["refresh_token"]), 400)
    print("PASS device approval, replay rejection, refresh rotation and revocation")


def test(tmp):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = str(sock.getsockname()[1])
    origin = "http://127.0.0.1:" + port
    env = dict(PATH=os.environ["PATH"], HOME=str(tmp), PENGGIT_PORT=port,
               PENGGIT_DATA_DIR=str(tmp), PENGGIT_PUBLIC_URL=origin)
    root, other = Client(origin), Client(origin)
    pwd = secrets.token_urlsafe(24)
    user = dict(name="polar", password=pwd, email="polar@example.test")

    def link(kind):
        for path in (tmp / "outbox").glob("*.txt"):
            msg = path.read_text()
            if "/" + kind + "?" in msg and user["email"] in msg:
                return dict(token=msg.split("token=")[1].strip())
        raise AssertionError("missing developmental email")

    server = start(env)
    try:
        root.request("register", user)
        assert not root.request("me")["admin"]
        root.request("admin", status=403)
        root.request("verify", link("verify"))
        root.request("verify", link("verify"), 400)
        root.request("forgot", dict(email=user["email"]))
        user["password"] = secrets.token_urlsafe(24)
        root.request("reset", dict(**link("reset"), password=user["password"]))
        assert root.request("me") is None
        root.request("login", dict(name=user["name"], password=pwd), 401)
        root.request("login", user)
        root.request("profile", dict(bio="Ice", prefs='{"private":true}'))
        other.request("users/polar", status=404)
        second = dict(password=user["password"])
        key = root.request("totp", second)["secret"]
        raw = base64.b32decode(key)
        mac = hmac.new(raw, (int(time.time()/30)).to_bytes(8, 'big'), hashlib.sha1).digest()
        offset = mac[-1] & 15
        code = f'{(int.from_bytes(mac[offset:offset+4], "big") & 0x7fffffff)%1000000:06d}'
        recovery = root.request("totp", dict(**second, code=code))["recovery"]
        root.request("logout", {})
        root.request("login", dict(**user, code=code), 401)
        root.request("login", dict(**user, code=recovery[0]))
        other.request("login", dict(**user, code=recovery[0]), 401)
        root.request("totp", dict(**second, code=recovery[1]))
        assert not root.request("me")["totp"]
        print("PASS verification, reset, profile privacy, TOTP, recovery, code replay rejection")
        oauth(root)
    finally:
        server.terminate()
        server.wait()
    subprocess.run([BINARY, "admin", "polar"], check=True, env=env)
    server = start(env)
    try:
        assert root.request("me")["admin"]
        root.request("admin", dict(action="limit", value=120))
        other.register("seal")
        root.request("orgs", dict(name="temporary"))
        other.request("orgs/temporary/delete", dict(confirm="temporary"), 403)
        root.request("orgs/temporary/delete", dict(confirm="temporary"))
        assert root.request("orgs") == []
        root.request("orgs", dict(name="antarctic"))
        root.request("orgs/antarctic/members", dict(name="seal", role="write"))
        other.request("orgs/antarctic/members", dict(action="accept"))
        assert not other.request("inbox")
        repo = root.request("repos", dict(owner="antarctic", name="station", private=True))
        path = "repos/antarctic/station"
        assert other.request(path)["role"] == "write"
        assert root.request("usage")["used"] == other.request(path)["size"] > 0
        assert other.request("usage")["used"] == 0
        root.request("orgs/antarctic/delete", dict(confirm="antarctic"), 409)
        assert other.request("recent")[0]["id"] == repo["id"]
        other.request(path + "/settings", dict(name="oops"), 403)
        other.request(path + "/star", {})
        assert other.request("repos")[0]["starred"]
        issues = path + "/issues"
        other.request(issues, dict(title="test", body="details", label="bug", assignee="polar"))
        issue = root.request(issues)[0]
        root.request(issues, dict(id=issue["id"], action="comment", body="noted"))
        assert other.request(issues)[0]["comments"][0]["body"] == "noted"
        assert root.request("inbox")
        root.request("admin", dict(action="disable", id=repo["id"], confirm="station"))
        other.request(path, status=404)
        root.request("admin", dict(action="enable", id=repo["id"], confirm="station"))
        other.request(path)
        root.request("admin", dict(action="suspend", name="seal"))
        assert other.request("me") is None
        root.request("admin", dict(action="registration", value=0))
        other.request("register", user, 403)
        assert root.request("activity")
        print("PASS admin bootstrap, organizations, discussions, notifications, role boundaries, suspension")
    finally:
        server.terminate()
        server.wait()


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as folder:
        test(Path(folder))
