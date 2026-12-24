# Storage and quotas

Settings are positive decimal integers in the application environment. Missing, invalid or nonpositive values use defaults. Changing limits requires restarting the process. Lower limits can prevent pushes to existing repositories.

| Variable | Default | Meaning |
| --- | ---: | --- |
| PENGGIT_USER_BYTES | 1073741824 | Stored bytes per owner namespace, including organizations as separate owners |
| PENGGIT_REPO_BYTES | 1073741824 | Stored bytes per repository |
| PENGGIT_BLOB_BYTES | 52428800 | Uncompressed size per new blob |
| PENGGIT_PUSH_BYTES | 94371840 | Maximum HTTP receive request and Git input pack bytes |
| PENGGIT_OBJECTS | 100000 | New objects in quarantine per push, including unreachable objects |
| PENGGIT_COLLABORATORS | 5 | Direct collaborators, including outstanding invitations |

There is no fixed repository count. Each creation consumes quota and is subject to rate limiting. A single server serializes pushes and deletion. Concurrent reads share a limited pool of twelve Git requests with writes. Each transport subprocess has a two-minute timeout and browsing subprocesses share a thirty-second budget per request.

Known-length pushes stream into Git. Unknown-length pushes first spool to a bounded, unlinked temporary file on the data volume so the HTTP size check precedes acceptance. A 413 response indicates that the request is too large. Reverse proxies may reject a request earlier. Split large changes into smaller pushes and keep individual blobs below the configured limit. A file in an earlier incoming commit still counts even if later deleted.

Git checks incoming objects with receive.fsckObjects and indexes the pack before the server-managed pre-receive hook runs. The hook accepts up to 512 branch and tag updates, checks uncompressed sizes via cat-file in quarantine, and limits non-blob objects to 10 MiB. It charges the repository's actual regular file lengths including temporary pack and index data plus a loose-ref allowance, against both owner and repository limits before accepting any refs. This conservative estimate may reject borderline pushes. Deleted refs and unreachable objects can still consume storage. Automatic maintenance during receive is disabled. Plan offline maintenance with backups and integrity verification.

## Operational boundaries

Application limits are not filesystem or kernel resource limits. Budget space separately for SQLite, backups, filesystem overhead, up to twelve concurrent request buffers, and Git's indexing and quarantine work. An input pack can require substantially more working space or CPU than its network length before the hook can inspect it. Use a dedicated quota-limited filesystem with inode monitoring and apply container memory, CPU and PID limits. Alert well before disk exhaustion. Test worst-case workloads before opening registration. Owner accounting walks directories on disk, so fleets with many repositories or refs need additional performance testing. Run one writer per volume. Do not change repository contents, hooks or configuration behind the application.
