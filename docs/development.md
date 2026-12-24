# Development

Run commands from the root. Dependency resolution uses backend/go.sum and frontend/package-lock.json. Build with CGO enabled. On machines that have a different program named go, check `go version` before setup.

| Command | Behavior |
| --- | --- |
| make setup | Download modules and install npm dependencies with npm ci |
| make dev | Rebuild and serve both UI and API at the configured origin |
| make build | Generate frontend/dist and bin/penggit |
| make server / make web | Recompile one side. Restart the Go process after a backend change. |
| make lint | Go vet, gofmt check and TypeScript checks |
| make test | Go tests, frontend type checks, real Git integration, account/authorization tests and backup/restore |
| make test-helper | Test with git-credential-oauth in PATH, temporary HOME and automated approval |
| make scan | Run installed govulncheck and npm audit with network access |
| make migrate | Apply the embedded schema offline |
| make admin ADMIN_USER=alice | Promote an existing verified user offline |
| make backup | Snapshot stopped storage |
| make verify-backup BACKUP=/path/to/snapshot | Verify a snapshot |
| make restore BACKUP=/path/to/snapshot RESTORE_DIR=/new/path | Restore to a fresh directory |

Use `make web` for UI changes with the Go server running. This keeps browser API writes on the exact origin required for CSRF validation. Test at desktop and mobile widths with light and dark themes. Include the keyboard, expired sessions, anonymous browsing, loading and error states. Use disposable identities, offline email and local Git CLI operations. Never capture secrets or real account details in test artifacts.

For backend changes, inspect subprocess permissions, check all four role levels and public access, and verify git fsck on disposable repositories. Tests bind loopback sockets and require permission to launch Git subprocesses. The helper test uses real authorization and token endpoints with a scripted browser substitute. Integration tests do not reach the production domain.
