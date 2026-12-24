#!/bin/sh
# Run inside the disposable, offline container in docs/deployment.md only.
set -eu
test "${PENGGIT_SMOKE_TEST:-}" = "temporary"
test ! -e /data/penggit.db
umask 077
mkdir /tmp/private
export HOME=/tmp/private GIT_TERMINAL_PROMPT=0
cd /app
test "$(id -u)" -eq 1000
test -x "$(git --exec-path)/git-http-backend"
git --version
penggit &
server=$!
trap 'kill "$server"; wait "$server"' EXIT
url=http://localhost:8080
curl -fs --retry 4 --retry-connrefused "$url/healthz"
curl -fsS "$url/" | grep -q PengGit
curl -fsS "$url/assets/branding/logo.png" > /dev/null
echo 'Health and static files OK'
request() {
 curl -fsS -c "$HOME/cookies" -b "$HOME/cookies" -H 'X-PengGit: 1' -H 'Content-Type: application/json' --data-binary @- "$url/api/$1"
}
secret=$(head -c24 /dev/urandom | base64)
printf '{"name":"fixture","email":"fixture@example.invalid","password":"%s"}' "$secret" | request register >/dev/null
printf '{"name":"project","private":false,"branch":"main"}' | request repos >/dev/null
printf '{"name":"test","scope":"write","days":1}' | request tokens | sed -n 's/.*"token":"\([^"]*\)".*/machine localhost login fixture password \1/p' > "$HOME/.netrc"
test -s "$HOME/.netrc"
test -f /data/penggit.db
echo 'Registration, repository and token OK'
cd "$HOME"
git init -q -b main project
cd project
echo check > README
git add README
git -c user.name=fixture -c user.email=fixture@example.invalid commit -qm Fixture
git push -q "$url/fixture/project.git" main
mv "$HOME/.netrc" "$HOME/unused"
git clone -q "$url/fixture/project.git" "$HOME/clone"
cmp README "$HOME/clone/README"
git --git-dir="$(echo /data/repositories/*.git)" fsck --full
echo 'Push, clone and bare fsck OK'
