# Backup and recovery

Use Python 3.12+ on Linux with Git and the standard library. The utilities operate on **trusted local directories** owned by the service user. Keep your deployment configuration, the application release or source bundle, deployment secrets and recovery keys separately in protected off-site storage. Keep this document and the recovery script there too. The operation does not depend on the PengGit website being online.

## Take a snapshot

1. Schedule downtime. Drain uploads and stop the only PengGit process cleanly. Leave it stopped until the command exits. No other process should write the SQLite database or repository tree. The script and server both take an exclusive lock on `.lock`. Do not delete that file.
2. Run the commands below from the project root as the account that owns the data. Use a private, encrypted filesystem for the local backup root. Local snapshots contain the database, token verifiers, account information and private repositories in plaintext.
3. Verify the path printed by the command. Restart the application and check its health. Monitor the exit status of the job and the age of the latest verified snapshot.

```sh
export PENGGIT_DATA_DIR="$PWD/data"
export BACKUP_DIR="$PWD/backups"
export BACKUP_KEEP=7
make backup
# Replace this example with the directory printed above.
export BACKUP="$BACKUP_DIR/penggit-20260101T010203000000Z-ab12cd34ef56"
make verify-backup
```

The backup script reads these variables from the shell environment. It does not load `.env`. The default data and backup roots are `data` and `backups`. Neither may contain the other. Use a dedicated backup root per instance. Retention keeps the newest `BACKUP_KEEP` local snapshot directories for the same data path, default seven. Zero is invalid. It does not delete remote objects. Synchronize the server clock and set a separate bucket lifecycle policy if needed. Run the job as often as your tolerated data loss allows.

Each snapshot contains `manifest.json` and `payload/`. SQLite's backup API copies committed transactions including WAL changes. The full bare Git stores are copied without following symlinks. The manifest records SHA-256 file hashes, directory entries, executable flags, creation time and snapshot ID. Verification compares the inventory, checks database integrity and foreign keys, matches repository directories to database IDs, checks the receive hooks and runs `git fsck --full`. A successful snapshot updates the data directory's `last-backup` timestamp. A failed remote transfer leaves the verified local copy in place and does not run retention or update the timestamp.

The manifest detects accidental corruption. An attacker with write access could also replace the manifest. Keep snapshots immutable where possible, record the manifest digest in a separate trusted log and check it before recovery. Only use snapshots produced under your control. A repository's server-managed hooks and configuration are executable trust boundaries. Never restore arbitrary user archives.

## Optional encrypted R2 copy

Install a current rclone with the `crypt` backend. On the backup host, use `rclone config` to create an S3 remote named `pengr2`, provider Cloudflare. Supply credentials scoped to your existing backup bucket. Set the endpoint to `https://<account-id>.r2.cloudflarestorage.com` and use the appropriate jurisdiction endpoint instead for jurisdictional buckets. See [Cloudflare's rclone instructions](https://developers.cloudflare.com/r2/examples/rclone/).

Create a second remote named `pengcrypt`, type `crypt`, wrapping `pengr2:<bucket>/snapshots`. Use standard filename encryption, directory name encryption, a generated strong password and a separate salt. Keep both outside this repository in independent protected recovery storage. Lock down the rclone configuration file. Its default password obfuscation is reversible. See [rclone crypt](https://rclone.org/crypt/).

```sh
export BACKUP_R2_REMOTE=pengcrypt
make backup
```

The value is a bare remote name, without a colon. The script rejects non-crypt remotes. It packs the completed snapshot into a temporary tar on the same private disk, uploads with `rclone copy --immutable`, then downloads to check the remote bytes using `rclone check --download`. Budget for a second full copy of disk space and the transfer time during maintenance. Leave the variable unset for local-only use. R2 is optional. No bucket provisioning or credential creation is performed.

To recover from R2, configure the same crypt remote on a trusted recovery host. Retrieve the desired archive into a new private directory. Verify the archive's provenance before extraction.

```sh
umask 077
rclone lsf pengcrypt:penggit/
snapshot=penggit-20260101T010203000000Z-ab12cd34ef56
drill=$(mktemp -d)
rclone copyto "pengcrypt:penggit/$snapshot.tar" "$drill/recovery.tar"
python3 -m tarfile -e "$drill/recovery.tar" "$drill" --filter data
export BACKUP="$drill/$snapshot"
make verify-backup
```

## Restore and cut over

Keep the current service data intact. Set `BACKUP` as above. Choose an absent path outside the live data and snapshot directories.

```sh
export RESTORE_DIR="$PWD/../penggit-recovery"
make restore
```

The script verifies the snapshot, copies to staging and re-verifies, then reserves a fresh destination. It refuses every existing target. Run as the eventual service account so the file owner and restrictive permissions are correct. After an interrupted restore, inspect the incomplete destination and retry with a fresh path.

Test the restored tree offline, with external routing and email disabled. Use a matching application version. Review any accounts, permissions, sessions, authorization codes and tokens that may have been revoked since the snapshot. Invalidate affected credentials before exposing the service again. Cross-check several ref tips against independently recorded commit IDs, exercise clone and sign-in, and check the administration and user views. Stop the old instance before switching its data path or persistent mount to the recovered directory. Retain the previous tree for rollback and avoid accepting writes until cutover is confirmed. Never run two instances on the same tree.

Run `python3 tests/backup.py -v` to repeat the isolated recovery drill. It includes real Git history, an open SQLite WAL, corruption, lock contention, overwrite refusal, symlinks, retention and a local encrypted rclone round trip when rclone is installed. This drill does not contact an R2 account.
