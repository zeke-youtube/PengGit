# Production checklist

Keep registration closed during staging. Obtain owner authorization before DNS changes, a public tunnel, resource purchases or accepting public traffic.

- [ ] Assign accountable security, privacy and abuse contacts. Approve the draft terms and privacy policy with jurisdiction-specific advice. Define data and log retention, takedown procedures, support hours and account deletion policy.
- [ ] Review authentication, private data boundaries, object quarantine, OAuth threat model, resource limits, moderation and restore trust. Patch the OS, Git, toolchains and dependencies. Scan built container layers and pin approved image digests.
- [ ] Rebuild from a clean source checkout. Run make setup, build, lint, test, test-helper and scan. Check visual regressions on supported desktop browsers and physical mobile devices. Complete accessibility review in both languages.
- [ ] Verify a clean Docker Compose build and restart with persistent storage. Run Git integration through an isolated staging tunnel including real client browsers, authentication headers, upload sizes, push interruption and timeouts.
- [ ] Restrict the origin network, require TLS, verify edge security and cache rules. Keep tokens, SMTP and backups outside version control. Set explicit storage, CPU, memory, process, file descriptor and inode bounds.
- [ ] Validate SMTP STARTTLS, SPF, DKIM and DMARC, link origin and failed-delivery handling. Promote only a verified operator and enroll TOTP. Confirm recovery procedures.
- [ ] Run load and soak testing including parallel clones, large histories and adversarial repository contents in isolation. Inspect audit records, redaction and process isolation. Budget disk space for SQLite, logs, unpacking and backup copies.
- [ ] Schedule monitored backups. Test a cold restore from independent encrypted storage onto a new machine. Keep application source, release, configuration, keys and recovery instructions separately available.
- [ ] Exercise monitoring, incident handling, rollback and emergency tunnel shutdown. Record the approved release commit and emergency contacts. Enable registration only after sign-off.
