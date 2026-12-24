# Hosting repositories

PengGit creates a bare SHA-1 repository with an unborn default branch, usually `main`. The application maps the owner and project names to an immutable random ID on disk. Rename only changes the database row. Update an existing clone with `git remote set-url origin https://git.pikastudio.org/zeke/example.git`.

Create the empty project through the site, then run these commands from a new local directory containing the files you want to publish. Adapt the username, project and branch. Configure your local Git identity first.

```sh
git init
git add .
git commit -m "Initial commit"
git branch -M main
git remote add origin https://git.pikastudio.org/zeke/example.git
git push -u origin main
```

Supply your username and a write-scoped personal access token as the password when prompted. See [credential helpers](git-credential-helper.md). Never put the token in the URL. Public clones are anonymous. Private clones require a token with at least read access and corresponding account permissions.

```sh
git clone https://git.pikastudio.org/zeke/example.git
cd example
git switch -c feature/search
# Edit and test locally
git add .
git commit -m "Add search"
git push -u origin feature/search
git switch main
git pull --ff-only
git merge feature/search
git push
git tag v1
git push --tags
git push origin --delete feature/search
```

Review merges locally before pushing. Removing or renaming the default branch can cause Git to warn about a missing HEAD on clone. Push it again to restore normal checkout. No web interface writes Git objects or references. Never run untrusted code from a clone.

## Transport and browsing

Only Smart HTTP discovery and the two pack services are exposed. A Go handler passes authorized requests to official `git http-backend` with an explicit CGI environment. Neither the authentication header nor application credentials reach Git. The backend advertises receive-pack only after successful write authorization. No dumb HTTP, SSH, LFS server, custom hooks or CI. Git is required on the application PATH. Use a maintained Git release and a filesystem permitting execution of the managed hook.

The GET views under `/api/repos/{owner}/{repository}/` accept a URL-encoded `ref` (branch, tag, or full reachable commit hash) and optional literal `path`. Encode the entire value including any slashes. Branches win name collisions with tags. Fully qualified names such as `refs/tags/v1` can disambiguate. On the default view the first available branch or tag is tried if the configured branch is missing.

| Action | Result |
| --- | --- |
| refs | Branch and tag names |
| tree | Directory entries, README, latest commit and root language totals by extension in bytes |
| blob | UTF-8 preview up to 1 MiB, binary or large object flags and latest commit |
| raw | Download as an attachment under a sandbox policy |
| commits | Up to 100 entries, optional integer `skip` and file filter |
| commit | Commit metadata and first-parent unified diff with line counts |
| compare | Direct comparison between `base` and `ref` |
| zip | Source snapshot with up to 10,000 entries and 256 MiB uncompressed |

ZIP downloads convert symlinks to plain files, omit submodules, and reject unsafe or incompatible paths. Diffs and other buffered Git output have a 4 MiB ceiling per command. Clone locally for larger views, non-UTF-8 file names, gitlinks or arbitrary tags pointing to non-commit objects. Git history can include contributor names, email addresses and other private information. Review history before publication. Rewriting a branch does not erase old data.
