# Authentication

## Website

Register with a valid email address, a 1–39 character lowercase username (letters, digits and interior underscores or hyphens) and a password of 12–512 bytes. System routes are reserved. Use a unique passphrase. Sign in by username or email. In HTTPS mode, verify your email before creating repositories, issuing Git tokens or approving OAuth requests. Development email is in data/outbox if SMTP is omitted. Verification and password reset links expire in 30 minutes. The reset invalidates existing sessions, tokens and pending grants. TOTP remains required after reset.

Passwords use Argon2id with 64 MiB, three passes, two lanes and a unique random salt. Successful registration and login issue fresh 256-bit identifiers. Session cookies use HttpOnly, SameSite Lax and Secure on HTTPS. The absolute lifetime is seven days. View and revoke sessions in Settings → Security. API mutations need a custom header and a matching Origin when supplied. No cross-origin API access is enabled.

Enable TOTP in Security. Enter the password, save the displayed secret in an authenticator, then submit a generated code and password. Store the eight one-use recovery codes separately. An accepted time step cannot be used again. TOTP secrets must be available to the verifier and are stored in the database. Use encrypted disks and backups. A lost authenticator without recovery codes has no automated bypass.

## Git

A public read requires no credentials. Use a scoped personal token as the HTTPS password or follow [helper setup](git-credential-helper.md). A Git login password from the website will not work. Token checks authenticate the secret and derive identity from the associated user. The supplied Basic username is informational, supporting helpers that send oauth2. Permissions are intersected with the account's current access at each Git request.

In Settings → Tokens select a name, read or read/write permission, a repository or all repositories, and a lifetime from 1 to 365 days. Copy the token immediately to a trusted secret manager. The database retains its SHA-256 verifier, scope and metadata. Revocation applies to subsequent requests. The last-use timestamp reflects authenticated transport access, including discovery.

## Public client

The registered public client is penggit-cli. The only permitted redirect is an exact HTTP loopback IP origin on a dynamic port from 1024 through 65535, without userinfo, path, query or fragment. Authorization requires state and S256 PKCE. The browser has five minutes to use a single-use, session-bound consent form. The authorization code is valid for 90 seconds and bound to the redirect and PKCE challenge. The client must check state. Device codes expire in ten minutes and have a five-second polling interval. Verify the displayed device code before approving. Never authorize an operation someone else started.

Access tokens last one hour. Refresh rotation consumes the previous token row, including its access token, and preserves a 30-day absolute refresh deadline. Revoke from the website. No general-purpose OAuth client registration, external identity provider or OpenID Connect is included. Protect browser history, helper logs and reverse proxy logs from disclosing authorization parameters. Validate TLS and lock down DNS before use.
