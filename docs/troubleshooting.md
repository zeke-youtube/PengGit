# Troubleshooting

| Symptom | Check |
| --- | --- |
| go reports an unknown option | Run go version and verify the official toolchain comes first in PATH. Install GCC and enable CGO. |
| SQLite is locked or startup fails | Stop the other PengGit process on that volume. Keep .lock in place. Check ownership, permissions, local filesystem locking and free space. |
| Git rejects a push | Confirm the remote namespace, token lifetime, write permission and accepted invitation. Read the remote hook message. Missing or non-executable server hooks prevent writes. |
| Private clone returns 401 | Clear the stale host credential in the configured credential store. Use a PengGit personal token or configure git-credential-oauth. Check account and repository status. |
| Browser never opens | An anonymous public read needs no login. Verify git credential-oauth version, PATH and host-specific setup. Use device authorization on headless systems. |
| 400 or 403 after sign-in | Use the exact configured public origin. Do not mix localhost, IP address and alternate ports. Ensure the reverse proxy preserves Host, Origin and cookies. |
| A verification email is missing | Check data/outbox in local mode, or STARTTLS relay connectivity and authorized sender settings. Review the relay's delivery logs privately. Use Resend. |
| Clone has no checked-out files | Push the configured initial branch. Check git ls-remote --symref origin HEAD. Branch names are case-sensitive. |
| 413 or Cloudflare timeout | Check total pack length and proxy plan limits. Push incremental history in smaller groups. Check remote refs before retrying a timeout. A file removed from the latest tree may still be present in history. |
| 429 or 503 | Wait for the fixed rate window, inspect Git process load and free space, then check healthz. Verify database and tunnel connectivity. |
| Restore refuses the destination | Choose a new path outside the data and snapshot trees. Stop the service and verify the restored copy before switching paths. |
| Serving the SPA returns a missing file | Build the UI and run the binary from the project root. Check PENGGIT_WEB and bundled assets. |

Do not post unredacted credential helper traces or request URLs. Record versions, sanitized statuses and timestamps. Use a temporary repository for reproduction.
