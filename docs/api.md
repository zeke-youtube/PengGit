# HTTP API

All paths below are relative to the public origin. Browser endpoints use the penggit session cookie. POST requests require JSON, X-PengGit set to 1 and matching browser Origin. Use an empty object for operations without a payload. Browser input is capped at 1 MiB. Errors have an error string and an HTTP failure status. Anonymous GET /api/me returns null. Private repositories that cannot be read generally return 404 to the browser. Git uses an HTTP Basic challenge instead.

| Method and path | Request or result |
| --- | --- |
| POST /api/register | name, email, password. Issues cookie and verification link |
| POST /api/login, /api/logout | name, password and optional code to sign in. Empty object to sign out |
| POST /api/forgot, /api/reset | email to request, token and password to reset |
| POST /api/verify, /api/resend | token to verify, empty object to resend |
| GET /api/me, /api/users/{name} | Own account or public profile |
| POST /api/profile | bio and prefs (JSON string with theme, language, zone, private, notifications, avatar) |
| GET or POST /api/sessions | List sessions or revoke by id |
| POST /api/totp | password to enroll, password and code to confirm or disable |
| POST /api/delete | confirm equal to username, password and second factor if enabled. Ownership must be resolved first |
| GET or POST /api/tokens | List metadata or supply name, scope (read or write), repo (ID or empty), days. Creation returns token once |
| POST /api/revoke | Token id |
| GET /api/explore, /api/repos | Public or personal repository list, at most 500 |
| GET /api/usage | Account storage used and limit in bytes, including owned organizations |
| GET /api/recent, /api/activity, /api/inbox | Recent repository access, operator-recorded actions and notifications |
| POST /api/repos | name, owner, private boolean, description, branch. Returns the empty repository |
| GET or POST /api/orgs | List or create by name |
| GET or POST /api/orgs/{name}/members | Same membership operations as repository members |
| POST /api/orgs/{name}/delete | Owner only, confirm equal to organization name. Requires an empty namespace |
| POST /api/report | body containing an abuse report |
| GET or POST /api/admin | Operator overview or action suspend/restore with name, disable/enable with id and confirm, registration/limit with numeric value |

Repository endpoints use the prefix `/api/repos/{owner}/{repository}`. The base GET returns metadata including id, owner, name, description, private, branch, role, stars, starred and size in bytes. Supply exact ref and path as URL-encoded query parameters. A slash within a branch name belongs in the ref parameter.

| Suffix | Behavior |
| --- | --- |
| GET /tree, /blob | Directory, README and latest commit, or text and binary/large flags |
| GET /refs | Branches, tags and resolved revision |
| GET /commits | Up to 100 commits. Optional path and numeric skip |
| GET /commit, /compare | Unified diff and statistics. Supply base for comparison |
| GET /raw, /zip | Download attachment |
| POST /star | Toggle |
| POST /settings | name, description and private boolean. Owner or administrator |
| POST /delete | Owner only, confirm equal to repository name |
| GET or POST /members | Managers list or invite by name and role (admin, write, read). Empty role removes. Invitee sends action accept |
| GET or POST /issues, /pulls | List up to 100 or create with title and body. Issues accept label and assignee. Pulls take distinct existing base and head branches in the same repository. Approvals reference the exact reviewed head SHA |
| POST /issues, /pulls | Existing id plus action comment, approve, assign, open or close. Supply body for comment, label and assignee for assign |

```sh
curl -fsS http://localhost:8080/api/explore
curl -fsSG http://localhost:8080/api/repos/zeke/example/tree --data-urlencode ref=feature/search
```

All source updates go through Git discovery and POST to /{owner}/{name}.git/git-receive-pack. Only git-upload-pack is used for fetch and clone. The browser API has no equivalent write operation.

OAuth endpoints accept URL-encoded fields. GET /oauth/authorize requires response_type=code, client_id, scope, redirect_uri, state, code_challenge and code_challenge_method=S256. POST /oauth/device/code uses client_id and scope. /oauth/device hosts the user confirmation page. POST /oauth/token accepts authorization_code with code, redirect_uri and code_verifier, refresh_token with refresh_token, or urn:ietf:params:oauth:grant-type:device_code with device_code. Supply the registered public client ID. The supported scopes are read_repository alone or read_repository followed by write_repository separated by a space. See [authentication](authentication.md).
