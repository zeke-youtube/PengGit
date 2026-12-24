# Linux deployment

Use Docker Engine and Docker Compose 2.24.4 or later. The image builds the frontend with Node 24 and the server with Go 1.26.12, CGO and the pinned dependency files. The runtime includes Git and its HTTP backend. It runs as UID/GID 1000 with a read-only root filesystem, a small temporary filesystem, dropped capabilities and resource limits. Only one application process may own a data directory.

## Local container

From the repository root, prepare an empty directory on a local Linux filesystem. If your account is UID 1000, run the following once on a **new** installation.

```sh
install -d -m 0700 data
cp .env.example .env
chmod 600 .env
docker compose up -d --build
docker compose ps
curl --fail http://localhost:8080/healthz
```

If the account differs, arrange for UID and GID 1000 to own the directory first. With user namespace remapping use the corresponding host IDs. On existing installations preserve both `.env` and the data directory. The bind mount intentionally fails if the directory is missing. The application needs local SQLite WAL and file locking semantics and permission to execute its own server-managed pre-receive hook. Do not mount the data directory with `noexec`. Restrict direct filesystem access to administrators and the service account. Budget for temporary packs, repository growth and backups. The example limits memory to 2 GiB, CPU to two cores and tasks to 256. Test those ceilings against realistic loads.

Visit http://localhost:8080. Without SMTP, local testing writes private verification messages to `data/outbox`. Never share this directory. The default Compose service binds only to host loopback. To promote an existing verified user, stop the server first.

```sh
docker compose stop penggit
docker compose run --rm --no-deps penggit admin verified_username
docker compose start penggit
```

## Production

Use the [Cloudflare overlay](cloudflare-tunnel.md) for the public hostname. The overlay removes all host ports, requires HTTPS and SMTP, and enables trust of Cloudflare client IP headers. Keep this network isolated from other applications. Restrict Docker daemon access. Privileged Docker operators can see container environment variables. Use a secret management system or a mode 0600 environment file outside source control. Never post rendered Compose configuration or diagnostic dumps containing secrets.

| Variable | Purpose |
| --- | --- |
| `PENGGIT_PUBLIC_URL` | Exact external origin without trailing slash. Use `https://git.pikastudio.org` in production. |
| `PENGGIT_PORT` | Listener port, default 8080. Update local URL or tunnel route if changed. |
| `PENGGIT_BIND` | Host process defaults to loopback. The container listens on its private interfaces. |
| `PENGGIT_DATA_DIR` | Defaults to `data` on host. Compose fixes this to `/data`, backed by host `./data`. |
| `PENGGIT_WEB` | Built web directory, default `frontend/dist`. |
| `PENGGIT_PRODUCTION` | Set to 1 for HTTPS and SMTP startup checks. Set by the production overlay. |
| `PENGGIT_TRUST_CLOUDFLARE` | Set to 1 only behind the trusted connector. |
| `SMTP_ADDR`, `SMTP_FROM` | STARTTLS server such as `smtp.example.org:587` and authorized sender. Implicit TLS on port 465 is unsupported. |
| `SMTP_USER`, `SMTP_PASSWORD` | Credentials for an authenticated relay. Leave empty only for an authorized unauthenticated relay. |
| `CLOUDFLARE_TUNNEL_TOKEN` | Secret connector token consumed by the overlay. |
| `PENGGIT_USER_BYTES`, `PENGGIT_REPO_BYTES` | Default 1 GiB for each limit. |
| `PENGGIT_BLOB_BYTES`, `PENGGIT_PUSH_BYTES` | Defaults 50 MiB per blob and 90 MiB per Git POST. |
| `PENGGIT_OBJECTS`, `PENGGIT_COLLABORATORS` | Defaults 100000 objects and five collaborators. |

Before upgrading, save the previous image, configuration and a [verified offline backup](backup-and-recovery.md). Run backups from the host as the owner of `./data`. Stop the application cleanly with the same Compose files used to launch. Rebuild and bring it back up, check health and test sign-in and Git using a disposable repository. Review dependency advisories, pin reviewed deployment images by digest and keep an independent copy of the released source. If rollback is necessary, restore into a fresh directory and switch its bind mount together with the matching image and configuration.

## Isolated container verification

For a standalone build, run `docker build -t penggit-build:verify .` using Docker BuildKit. In a build environment that uses a private TLS proxy, supply the approved public CA bundle as a temporary build secret. For example, if the host's public trust bundle includes the proxy CA, use `docker build --secret id=builder_ca,src=/etc/ssl/certs/ca-certificates.crt -t penggit-build:verify .`. No private key is needed. The optional mount provides trust to the npm and Go download steps only. It is absent from the runtime.

Use the following smoke test on a Linux Docker host. The test creates temporary users and Git objects in a new isolated container with no external networking. Do not mount an existing data directory.

```sh
docker run --rm -i --init --network none --read-only --cap-drop ALL \
  --security-opt no-new-privileges --tmpfs /data:rw,exec,nosuid,uid=1000,gid=1000,mode=0700,size=128m \
  --tmpfs /tmp:rw,noexec,nosuid,mode=1777,size=64m -e PENGGIT_SMOKE_TEST=temporary \
  --entrypoint /bin/sh penggit-build:verify < tests/container.sh
```
