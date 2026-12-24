# PengGit V1 implementation and verification

**Overall status — PARTIAL.** The single-server implementation passed local Git, authentication, recovery and browser tests. Production validation is outstanding. No live DNS records, resources, public listeners, paid services or Cloudflare routes were created.

[zeke-youtube/PengGit](https://github.com/zeke-youtube/PengGit) · HTTPS · default branch **main**. Started at `282a38f1a5db3a1eb62146ff51df7af75e1a53d3` with only originals.zip. The initial implementation was pushed as `1638615665afc9b2564541ed5d4b4882a4ff9f28` and verified against GitHub with git ls-remote. The release revision and delivery status appear below. The commit containing this report is identified by Git history, since embedding a commit's own hash would change the hash.

## Acceptance record

PASS indicates evidence for the stated scope. PARTIAL identifies incomplete coverage or a known limitation. BLOCKED requires external access or a missing prerequisite. NOT TESTED means a check has not run. FAILED marks an unsuccessful test without a passing rerun.

| Requirement | Status | Evidence and limits |
| --- | --- | --- |
| 1. Repository | PASS | HTTPS checkout inspected, clean main, original history and ZIP unchanged. Fast-forward push independently read back from GitHub. |
| 2. Product identity | PASS | PengGit by PikaStudio, site headline and tagline, local fonts, no advertising or analytics libraries, external identity provider or native application. |
| 3. Stack | PASS | React, TypeScript, Vite, Tailwind, React Router, Lucide, Go 1.26.12, SQLite with WAL, embedded migrations, official Git. Both build systems have dependency locks. |
| 4. Structure | PASS | One Go package organized by feature under backend/cmd/penggit. Build, secrets and data exclusions checked. |
| 5. Assets | PASS | Both original PNGs inspected and checked byte-for-byte against ZIP. 45 manifest entries including seven requested brand files, derived favicons and seven-layer ICO. Individual bounds and mask modes recorded. Four-background proof reviewed. |
| 6. Visual design | PARTIAL | Responsive views, theme choices, focus and reduced-motion CSS reviewed. Manual assistive technology and device coverage remain. |
| 7. Landing | PASS | Local artwork, interactive labeled sample, navigation, product principles, CLI instructions and FAQ rendered. Hero landscape and scarfed penguin are additional generated decoration. Header and site icons use the supplied branding. |
| 8. Real Git | PASS | Official Git 2.56.1 client and git-http-backend, actual persistent bare repositories. Push, fetch, pull, clone, log, refs, binary and concurrent operations exercised locally. |
| 9. HTTPS authentication | PARTIAL | Real git-credential-oauth v0.18.1 completed PKCE through Chromium, denial, private push and clone. Device grant used for private ls-remote. Rotation, replay, PAT scopes and expiry tested. Transport used HTTP on loopback. Production TLS, OS browser launch and keychain integration remain. |
| 10. No web editing | PASS | Test posts to source, merge and ref actions rejected. Compared refs before and after reviews and web requests. Bare repositories start empty. |
| 11. Accounts | PARTIAL | Real registration, private profiles, email verification and reset via local outbox, sessions, Argon2id, TOTP and one-use recovery tested. External SMTP and complete account lifecycle UI remain to be validated. |
| 12. Dashboard | PASS | Real lists, search, organizations, inbox, server-computed storage, recent visits, stars and audit-derived personal activity. Lists bounded to 500 repositories. |
| 13. Repository management | PARTIAL | Empty creation, rename, deletion, blob/tree, nested branch, history, diff, README, attachments and ZIP tested. No exhaustive coverage of all binary previews, uncommon file encodings or very large histories. |
| 14. Collaboration | PARTIAL | Organization and repository invitations, roles, issues, assignment, comments, notifications, stars, comparisons and commit-specific approvals exercised by API. Same-repository pull discussions only. No web merge. Browser coverage of multi-user workflows is incomplete. |
| 15. Storage | PASS | Server-side checks under small test limits rejected new objects, over-limit blobs, requests, repository byte totals and combined owner usage across personal and organization stores. Direct collaborator slots include invitations. Indexing and host filesystem overhead require operating limits. |
| 16. Administration | PARTIAL | Verified CLI promotion, registration control, user suspension, repository disabling, audit and rate settings. Metadata only. No production monitoring, incident drills or complete admin UI test. |
| 17. Preferences and languages | PARTIAL | English and Traditional Chinese settings tested, localized UI, local and persisted preferences, themes and zone selector. Some API, consent and fallback messages remain English. |
| 18. Cloudflare | PARTIAL | Compose overlay, no published production port, example connector, TLS, DNS, proxy limits and edge rules documented. Live environment unavailable and outside deployment authorization. |
| 19. Security | PARTIAL | Builds, vet, header/origin tests, role boundaries, path and ref validation, quarantine, dependency scans and scoped secret checks. No independent security assessment, image vulnerability review or hostile load testing. |
| 20. Backups | PARTIAL | Offline snapshots, WAL, checksums, manifest, retention, tamper detection, guarded restores and local rclone crypt test passed. Restored a running private remote and pushed to it. No live R2 test. |
| 21. Errors | PASS | All eight branded error views captured. Git endpoints return protocol or HTTP failures independently of the SPA. Edge-generated errors are outside the application. |
| 22. Commands and deployment | PARTIAL | Make targets and environment templates provided. Native builds, tests and recovery run. See container evidence below. |
| 23. Real Git integration | PASS | tests/integration.py, tests/accounts.py, tests/helper.py and tests/recovery.py ran with isolated loopback servers, temporary accounts and repositories. Git fsck passed. |
| 24. Browser QA | PARTIAL | Chromium on Linux, all seven specified landing dimensions, desktop and mobile product flows, 37 saved screenshots. No outstanding console errors or document overflow in tested flows. No native Safari, iPad, Windows or macOS sessions. |
| 25. Documentation | PASS | README, security, contribution guidance, requested operations guides and two legal drafts provided. Owner and legal approval outstanding. |
| 26–27. Execution | PASS | Work continued in parallel with blocked external services. Real Git testing preceded final UI acceptance. Outstanding checks recorded. |
| 28. GitHub | PASS | Default branch and authorized HTTPS remote checked before push. Prior main was an ancestor. No force, rewrite or branch protection workaround. |
| 29. Delivery | PARTIAL | Report and continuation instructions provided. Launch requirements remain open. |

## Reproducible evidence

Run from the repository root after installing the documented prerequisites. The test commands use private temporary data, never a live instance.

```sh
make setup
make build
make lint
make test
make test-helper
TEST_BROWSER=chromium make test-helper
python3 frontend/visual.py
make scan
```

* **PASS** Go server compilation with CGO, Go tests, go vet, gofmt checks, TypeScript type checks and Vite production build.
* **PASS** Initial push and anonymous read, authenticated private read, denied private read and write, multiple commits, binary files, Unicode and nested paths, nested refs, annotated tag creation and deletion, branch creation and deletion, checkout, switch, fetch, pull, parallel pushes and clones, chunked requests, collaborator permission changes, revoked and expired credentials, rename, deletion and integrity checks. Tests use smaller configured caps to force the limit paths.
* **PASS** Website history was compared to local Git hashes and the rendered diff and README were checked. Approval records capture the reviewed SHA. The browser cannot merge or submit source.
* **PASS** A real-browser test found Chromium supplied a null Origin for the initial consent form policy. Switching that page to same-origin referrers preserved origin verification, and the Chromium helper rerun passed.
* **PASS** The first Go scan reported 15 reachable standard-library findings under Go 1.26.4. The patched Go 1.26.12 archive was checked against the published SHA-256 digest. The subsequent govulncheck scan found no vulnerabilities and npm audit reported zero known findings. These scans cover dependencies within their respective databases. They do not certify the deployment.
* **PASS** Local rclone crypt round-trip and SQLite WAL backup. A separate end-to-end recovery test created and pushed a private project, stopped the service, verified the snapshot, restored to an unused directory, authenticated, cloned and pushed a second commit. The original stayed unchanged. Both stores passed git fsck --full.
* **BLOCKED** Live SMTP relay delivery and R2 tests require separately configured accounts and credentials. Live Cloudflare setup requires authorization, tunnel token and zone control.
* **NOT TESTED** Production load, high availability, cross-platform credential stores, real-device compatibility and complete accessibility audit.

## Visual evidence

[Asset proof](asset-preview.png) · [Asset manifest](../assets/manifest.json) · [All screenshots](screenshots/)

[Desktop landing](screenshots/landing-1440.jpg) · [Mobile landing](screenshots/landing-390.jpg) · [Registration](screenshots/register.jpg) · [Sign in](screenshots/sign-in.jpg) · [Dashboard](screenshots/dashboard.jpg) · [Create repository](screenshots/create.jpg) · [Repository](screenshots/repository.jpg) · [Source](screenshots/source.jpg) · [History](screenshots/history.jpg) · [Diff](screenshots/commit.jpg) · [Settings](screenshots/settings.jpg) · [Traditional Chinese](screenshots/settings-zh-TW.jpg) · [Tokens](screenshots/tokens.jpg) · [Administration](screenshots/admin.jpg) · [Dark mode](screenshots/dark.jpg) · [404](screenshots/error-404.jpg)

Landing sizes tested were 1920 × 1080, 1440 × 900, 1366 × 768, 1180 × 820, 1024 × 768, 768 × 1024 and 390 × 844. Screenshots contain disposable test identities. Login artwork positioning and a tablet background seam were corrected.

## Startup and launch

Start with `make setup && make dev` and visit http://localhost:8080. Local verification messages appear in data/outbox. Stop the process before using `make admin ADMIN_USER=yourname` for an existing verified account. For Docker create the private data directory owned by UID 1000, copy .env.example to .env and follow [deployment](../docs/deployment.md).

For production provide the HTTPS origin, STARTTLS SMTP relay and authorized sender, relay credentials where applicable, and a dedicated Cloudflare connector token. Use the [tunnel guide](../docs/cloudflare-tunnel.md) and isolated Compose overlay. Optional encrypted off-site copies need bucket-scoped R2 credentials and independent rclone crypt keys. The default 50 MiB blob limit and 90 MiB push cap are different controls. Check actual edge request and timeout limits before publishing. Keep registration closed until the [production checklist](../docs/production-checklist.md) and [continuation steps](CONTINUE.md) are resolved.

## Container and clean-install results

**PASS** A clean source export at application revision 28260d5 ran make setup, make build, make migrate and TEST_BROWSER=chromium make test-helper. The interactive Chromium path used the actual login and approval forms with git-credential-oauth. Device grant consent used the automated HTTP client.

**PASS** Docker Compose development configuration validated. The production overlay validated with temporary settings, removed all published application ports and rejected missing required values. The initial Docker build exhausted space with the workspace's VFS storage driver. The replacement Dockerfile mounts the Go compiler during the build, reducing layer overhead. The environment's TLS proxy required the host public CA bundle as an ephemeral BuildKit secret. The full build completed with TLS verification enabled. No trust bundle was committed.

**PASS** The isolated Docker image test ran with no external network, read-only root, dropped capabilities, temporary storage and UID 1000. It exercised Git 2.47.3, health, static frontend and logo, registration, empty repository creation, personal token creation, push, anonymous clone, byte comparison and git fsck. The [smoke test](../tests/container.sh) and exact [command](../docs/deployment.md) are included.

**NOT TESTED** The Docker build context was captured before the last native quota and dashboard adjustments. Those adjustments were verified with the clean native build, regression suite and browser run. Rebuild the image from the final tree before deployment. Persistent-volume restart under production Compose and live services remain outstanding.

## GitHub delivery

**PASS** The release implementation and container checks were pushed to [main at af639fd912f90732631d9171155777d40dc8f814](https://github.com/zeke-youtube/PengGit/commit/af639fd912f90732631d9171155777d40dc8f814). Both local git rev-parse HEAD and remote git ls-remote origin refs/heads/main returned this exact SHA before committing the two report files. The final delivery commit adds these reports. Verify its GitHub identity from a fresh checkout with the commands below.

```sh
git log -1 --format=%H -- reports/IMPLEMENTATION_REPORT.md
git ls-remote origin refs/heads/main
```

The two values match on this delivery until subsequent work advances main. No license was added. No public deployment was made.
