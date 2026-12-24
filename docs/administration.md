# Administration

1. Keep the instance private. Create a named operator account and verify the email address via the link sent to its mailbox.
2. Stop PengGit gracefully. As the service account, select the correct data directory and run the command below from the project root.
3. Restart and visit /admin. Review the promotion audit record, set registration as intended, and enable TOTP. Save recovery codes offline.

```sh
PENGGIT_DATA_DIR="$PWD/data" make admin ADMIN_USER=alice
```

For a container, use the equivalent stopped-service instructions in [deployment](deployment.md). The CLI checks that the user exists, is verified and is not suspended. No public registration automatically grants operator rights. Limit shell access to trusted operators. Administrators cannot suspend themselves or each other through the Web API.

Use /admin to inspect users, repository metadata and storage sizes, abuse reports, backup timestamps, Git version and recent audit lines. Confirm suspensions. Suspension revokes credentials but does not remove public repositories. Disable a specific repository to suspend browser and Git access. Type the exact name when prompted. Re-enable it after review. Owners must perform ordinary repository deletion. Administrators have no implicit access to private source.

The registration toggle affects new accounts only. The per-IP mutation limit defaults to 30 requests per minute. Configure 5–10000 from the panel. Git HTTP has a separate allowance ten times this value. These are fixed windows. Protect the service at the edge too. Never enable trusting Cloudflare client addresses on a reachable origin.

Monitor GET /healthz, logs, free disk space, inode count, upload latency, backups and SMTP delivery. Health checks verify database connectivity. They do not verify a complete Git operation. Keep an independently monitored test repository. Pause registration and isolate the origin on suspected abuse. Preserve sanitized diagnostics, rotate affected credentials and verify backups before recovery.
