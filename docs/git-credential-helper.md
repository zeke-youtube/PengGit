# Browser authorization for Git

A Git server can challenge for credentials. Only the client can launch the browser. PengGit supports [git-credential-oauth](https://github.com/hickford/git-credential-oauth). You can also supply your PengGit username and a personal access token when Git prompts for username and password.

## Set up a desktop Git client

The commands below use a POSIX shell. Install Git and `git-credential-oauth` v0.18.1. With Go and a standard Go binary directory, run these commands.

```sh
go install github.com/hickford/git-credential-oauth@v0.18.1
export PATH="$(go env GOPATH)/bin:$PATH"
git credential-oauth version
```

Keep the binary directory on PATH for future shells. Use your operating system's normal browser launcher. Linux requires a working `xdg-open` in a graphical session. Use device authorization on a server without a desktop.

Set these options once per user. Replace the origin throughout for a self-hosted instance. These commands set the helper list for PengGit only. An empty helper entry clears inherited helpers for this host, including any existing password store. Review any previous host-specific configuration before changing it.

```sh
host=https://git.pikastudio.org
key=credential.$host
git config --global "$key.oauthClientId" penggit-cli
git config --global "$key.oauthScopes" 'read_repository write_repository'
git config --global "$key.oauthAuthURL" /oauth/authorize
git config --global "$key.oauthTokenURL" /oauth/token
git config --global "$key.oauthDeviceAuthURL" /oauth/device/code
git config --global --replace-all "$key.helper" ''
git config --global --add "$key.helper" oauth
```

Choose `read_repository` alone if you only need clone and fetch. No client secret or fixed callback URL is required. Never disable TLS verification. For isolated local development only, use `host=http://127.0.0.1:8080` if that is also the server's configured public URL.

Run a private clone or a push. An anonymous public clone will not prompt.

```sh
git clone https://git.pikastudio.org/zeke/example.git
```

Sign in to PengGit if needed. Check the origin, active account and requested permissions before approving. These grants cover all repositories within the account's permissions. Use a repository-restricted personal access token for narrower access. The browser returns a one-time code to the helper on a temporary loopback port. Keep Git running until the operation finishes. Only authorize requests that you initiated. If you deny a request, Git may display an authentication error, as expected.

The helper uses PKCE with S256 and returns a temporary password to Git over its credential protocol. Git uses HTTP Basic over HTTPS. The helper does not persist tokens itself. With these settings, expect a new prompt on future commands. For a short-lived in-memory cache on Linux, rerun the helper configuration with the following order.

```sh
git config --global --replace-all "$key.helper" ''
git config --global --add "$key.helper" 'cache --timeout=1800'
git config --global --add "$key.helper" oauth
```

Access tokens expire after one hour. PengGit issues a rotating refresh token within a 30-day grant. Reuse depends on helper and credential storage support. Revoke unwanted grants in account token settings. Never run the helper in verbose mode or share authentication logs. They may contain credentials.

## Device flow

For a headless client, keep the same endpoint settings and swap the helper command.

```sh
git config --global --replace-all "$key.helper" ''
git config --global --add "$key.helper" 'oauth -device'
git ls-remote https://git.pikastudio.org/zeke/example.git
```

Use the verification page shown by Git on another device. Sign in, enter the code and compare it with your own terminal before approving. Codes expire in ten minutes. Never use a device code sent by someone else. Restore the desktop configuration by repeating the two helper lines with `oauth` in place of `oauth -device`.

## Diagnostics and compatibility

- If no browser opens, check that the host and scheme match exactly and that `git credential-oauth version` works in the same shell as Git. Check the browser launcher, or use device mode. Browser and client must share the same loopback interface for the desktop flow.
- If Git repeatedly prompts, check repository membership, token scope, expiry and email verification. If using cached credentials, remove the relevant entry from the credential store and retry.
- For unsupported clients and CI, create an expiring token in PengGit settings. Use a secure credential provider or CI secret facility. Keep secrets out of repository URLs, scripts and logs.
- The Linux integration test uses a temporary data directory, isolated Git configuration, and the real helper v0.18.1. It runs private push and clone via PKCE and a private ls-remote via device flow. By default a Python HTTP client signs in and submits consent. The optional Chromium path drives the actual sign-in and consent forms through Playwright. This test does not exercise an OS browser launcher, production HTTPS, the Cloudflare edge or a platform keychain.

Run `make build` and then `python3 tests/helper.py` with the helper on PATH.

For browser-level verification on Linux install Playwright for Python and Chromium, then run `TEST_BROWSER=chromium make test-helper`. The helper launches the test browser adapter in an isolated HOME. Device approval still uses the HTTP driver.
