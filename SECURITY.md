# Security policy for PengGit

This implementation is undergoing validation. Do not expose a new instance to public registration until the owner reviews [launch requirements](docs/production-checklist.md). There is no independent security certification.

## Reporting

Use private vulnerability reporting on the GitHub repository if enabled, or contact the repository owner privately through a verified channel. Do not publish private source, account data, secrets or reproduction data from a live installation. Include the affected version, expected boundary, observed behavior and safe steps from a disposable instance. The owner must designate and monitor an official security contact before launch.

## Operator responsibilities

* Keep Linux, Git, Go, SQLite, the container runtime and JavaScript dependencies patched. Run make scan and scan the built image separately.
* Maintain an isolated HTTPS origin. Do not publish the origin port or share the data volume with other services. Disallow interactive challenges and caching on Git protocol routes. Protect login and registration against distributed abuse. Do not log authorization headers, cookies or URL queries.
* Restrict data, outbox and backups to the service account. Use encrypted storage. TOTP seeds and personal data are recoverable from the database. Only restore trusted snapshots. Revoke sessions and credentials that might be resurrected by a restore.
* Never allow users to control hooks, Git config, deployment scripts or executable paths. No working tree, builds, CI or arbitrary archive extraction should run on the Git host. Verify downloaded code before running it locally.
* A pushed commit can publish author email addresses and embedded secrets. Revoking credentials is essential if sensitive content is committed. Removing a ref does not securely erase Git objects.
* Use the principle of least privilege, ideally one short-lived token per repository. Review account sessions and connected Git grants regularly.

## Review before launch

Fixed-window rate limits are per instance and address. SMTP sends, password hashing and writes currently share serialized execution. Badly behaved clients can consume CPU, storage and worker slots before Git can reject a pack. Git processes share the service UID and filesystem access. Evaluate stronger process isolation, independent filesystem quotas and front-door request budgets. Test large histories, decompression pressure and slow clients. Edge failures can interrupt the response after a successful update.

Consent and session identifiers, API token secrets and recovery codes use random values with stored verifiers. SMTP timing and registration outcomes may reveal account existence. Account recovery, TOTP enrollment, audit retention, abuse handling and OAuth client identity need an independent review. Review approvals name the reviewed commit and are advisory. There is no signed attestation or merge gate. A service restart clears IP limits. Database and repository filesystem changes do not form a distributed transaction. Monitor for orphaned stores after interruptions. Report unexpected errors without sensitive logs.
