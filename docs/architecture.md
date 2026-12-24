# Architecture

A single Go process serves the built React application, same-origin JSON API, credential authorization pages and Smart HTTP endpoints. Vite bundles fonts and styles locally. React Router handles browser history. The server sends the SPA entry point for navigable paths. The UI translates English keys through a Traditional Chinese dictionary. Theme choices follow local or signed-in preferences.

## Persistence and lifecycle

The Linux process sets umask 077 and holds an exclusive advisory lock on the data root. Do not run multiple replicas sharing this volume. SQLite uses WAL, foreign keys, full synchronous mode and a busy timeout. On startup the executable embeds and reapplies the idempotent DDL in `backend/cmd/penggit/schema.sql` inside a transaction. It refuses newer schema versions. Database changes beyond additive DDL require writing an explicit migration and testing upgrades from existing snapshots. A successful backup covers SQLite and every bare repository.

Repository names are mutable metadata. Storage paths are built from random immutable IDs only. The application uses a shared database projection for owner, organization and direct member access. Pending invitations confer no access. Organization ownership confers the owner role. The most permissive accepted role applies. Repository disablement prevents browsing and transport. Suspension invalidates sessions and credentials. An admin role offers service moderation, without a private source permission bypass.

## Boundaries

* Account and collaboration mutations are serialized per process. Password hashing and synchronous SMTP can delay unrelated mutations. Scale testing is required.
* Browser reads use Git plumbing with validated revisions and bounded output. Attachments use octet-stream, CSP sandbox, nosniff and forced download. The application does not run checked-in scripts or checkout the working tree.
* Smart HTTP uses per-request subprocesses with a small environment. Basic authentication uses an opaque token over HTTPS. Only receive-pack may submit updates. Pre-receive runs from a server-managed hooks directory while objects are quarantined.
* Git reads share a lock. Push and delete operations take it exclusively to protect storage accounting. Current writes serialize across repositories. An authorized in-flight operation may finish after credentials or access are revoked.
* IP counters reset each minute and on restart. Headers from Cloudflare can be trusted only when the origin is unreachable except through that tunnel. The process uses structured JSON logs without URLs, secrets or request bodies. Application audit records live in SQLite.

The default limits and list bounds prioritize small installations. The project includes no external worker queue, HA coordinator, object-storage primary, cross-fork merge engine or automated workflow execution.
