# Installation and configuration

Use Linux with Git including `git http-backend`, Go ≥1.26.12 with CGO, GCC and libc headers, Node.js 24 with npm, Python ≥3.12 and GNU Make. Confirm `git --exec-path` contains git-http-backend. Ensure the data filesystem permits the server-managed executable pre-receive hook. The Git service account must own the private data directory. No other users or services should write it.

```sh
git clone https://github.com/zeke-youtube/PengGit.git
cd PengGit
make setup
make build
make migrate
./bin/penggit
```

Visit http://localhost:8080. Check `curl -fsS http://localhost:8080/healthz`. For another local port use `PENGGIT_PORT=8089 make dev` and visit localhost on that port. Keep local data outside version control.

## Configuration reference

The binary reads exported environment variables. It does not automatically source .env. Compose uses .env for interpolation. Check both Compose files before changing host settings.

| Variable | Default and behavior |
| --- | --- |
| PENGGIT_PUBLIC_URL | http://localhost:8080 adjusted to the selected port. Set https://git.pikastudio.org in production without trailing slash. Must match the browser origin. |
| PENGGIT_PORT | 8080 |
| PENGGIT_BIND | 127.0.0.1 locally. Container binds 0.0.0.0 inside its network. |
| PENGGIT_DATA_DIR | data relative to working directory. Container uses /data. Never serve this directory. |
| PENGGIT_WEB | frontend/dist. Serve trusted build output only. Start from the repository root for asset paths. |
| PENGGIT_PRODUCTION | Set 1 to require HTTPS and SMTP settings. |
| PENGGIT_TRUST_CLOUDFLARE | Set 1 only with an isolated trusted tunnel. Enables CF-Connecting-IP rate counters. |
| SMTP_ADDR | SMTP host:port with STARTTLS, usually port 587. Omit only for local filesystem mail. |
| SMTP_FROM | Verified sender address. Local SMTP defaults to noreply@localhost. |
| SMTP_USER, SMTP_PASSWORD | Relay credentials. Empty user skips authentication. Use secret injection and restrict relay access. |
| CLOUDFLARE_TUNNEL_TOKEN | Token for cloudflared in production only. |
| PENGGIT_USER_BYTES, PENGGIT_REPO_BYTES | 1073741824 each. Owner and project stored bytes. |
| PENGGIT_BLOB_BYTES, PENGGIT_PUSH_BYTES | 52428800 per new blob and 94371840 per request. |
| PENGGIT_OBJECTS, PENGGIT_COLLABORATORS | 100000 objects per push and 5 direct collaborators per repository. |
| BACKUP_DIR, BACKUP_KEEP | Host backup directory (backups) and retention count (7). |
| BACKUP_R2_REMOTE | Optional configured rclone crypt remote name. See backup guide. |
| BACKUP, RESTORE_DIR | Explicit snapshot path and fresh destination for recovery. |
| ADMIN_USER | Existing verified username to promote through the offline Make target. |

The transport supplies PENGGIT_EXEC and PENGGIT_AVAILABLE internally. Do not set them yourself. Defaults for local mail write private text files containing one-time links. Delete development mail after use. Never point local tests at production volumes.
