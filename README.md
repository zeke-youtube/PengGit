# PengGit

**A different way to host your code.** A website and HTTPS Git remote by PikaStudio.

![PengGit overview](reports/screenshots/landing-1440.jpg)

PengGit serves real bare Git repositories through the official Git Smart HTTP backend. Browse files, review changes, discuss issues and manage access on the website. All file changes, branch and tag updates, and merges happen locally through Git. No SSH server, source editor, CI runner, paid plans, ads or analytics are included.

This is a single-server implementation under verification. Read the [delivery report](reports/IMPLEMENTATION_REPORT.md), [security notes](SECURITY.md) and [launch checklist](docs/production-checklist.md) before enabling public registration. The intended production URL is https://git.pikastudio.org. This checkout does not configure DNS or publish a deployment.

## Start on Linux

Install Git, Go 1.26.12 or newer with CGO and a C compiler, Node.js 24, npm, Make and Python 3.12 or newer. From the repository root run the following.

```sh
make setup
make dev
```

Open http://localhost:8080 and register. Local development delivers messages into the private `data/outbox/` directory. Open the verification link locally. Create an empty repository, then create a write token in Settings → Tokens. Use it as the Git password. A repository named example owned by zeke would use the following commands from a new working directory.

```sh
git init -b main
git add .
git commit -m "Initial commit"
git remote add origin http://localhost:8080/zeke/example.git
git push -u origin main
```

HTTP is for loopback development only. Use HTTPS everywhere else. Never include a token in a clone URL. To use a browser for authorization, configure [git-credential-oauth](docs/git-credential-helper.md).

### Docker Compose

On a host where the service UID 1000 owns the data directory, use the local defaults.

```sh
install -d -m 0700 data
cp .env.example .env
docker compose up -d --build
docker compose ps
```

Review [installation](docs/installation.md) for environment variables, [deployment](docs/deployment.md) for the production overlay and [Cloudflare Tunnel](docs/cloudflare-tunnel.md) for edge settings. Do not expose a development instance.

## Project guide

* [Architecture](docs/architecture.md) and [development](docs/development.md)
* [Hosting Git](docs/git-hosting.md), [limits](docs/storage-and-quotas.md), [API](docs/api.md)
* [Authentication](docs/authentication.md) and [administration](docs/administration.md)
* [Backups and recovery](docs/backup-and-recovery.md) and [troubleshooting](docs/troubleshooting.md)
* [Privacy draft](docs/privacy.md) and [terms draft](docs/terms.md) for owner review
* [Brand inventory](assets/manifest.json) and [transparency proof](reports/asset-preview.png)

Run `make lint test` after setup. Run `make test-helper` with the credential helper installed. See [contribution guidance](CONTRIBUTING.md) before changing security-sensitive code. No project license has been granted here.
