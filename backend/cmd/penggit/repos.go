package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"strings"
)

type Repo struct {
	Disabled    bool   `json:"disabled"`
	ID          string `json:"id"`
	Owner       string `json:"owner"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Branch      string `json:"branch"`
	Private     bool   `json:"private"`
	Starred     bool   `json:"starred"`
	Stars       int    `json:"stars"`
	Role        string `json:"role"`
	Size        int64  `json:"size"`
}

const projection = `SELECT r.id,r.owner,r.name,r.description,r.branch,r.private,
 EXISTS(SELECT 1 FROM disabled WHERE repo=r.id) AS blocked,
 EXISTS(SELECT 1 FROM stars WHERE repo=r.id AND name=?1),
 (SELECT COUNT(*) FROM stars WHERE repo=r.id),
 CASE WHEN r.owner=?1 OR o.owner=?1 THEN 'owner'
 WHEN m.role='admin' OR g.role='admin' THEN 'admin'
 WHEN m.role='write' OR g.role='write' THEN 'write'
 ELSE coalesce(m.role,g.role,'') END AS access
 FROM repos r LEFT JOIN orgs o ON r.owner=o.name
 LEFT JOIN members m ON m.target=r.id AND m.name=?1 AND m.pending=0
 LEFT JOIN members g ON g.target='@'||o.name AND g.name=?1 AND g.pending=0 `

func scan(s interface{ Scan(...any) error }) (repo Repo) {
	e := s.Scan(&repo.ID, &repo.Owner, &repo.Name, &repo.Description, &repo.Branch, &repo.Private, &repo.Disabled, &repo.Starred, &repo.Stars, &repo.Role)
	if e == sql.ErrNoRows {
		return Repo{}
	}
	must(e)
	return
}
func byID(id, n string) Repo { return scan(db.QueryRow(projection+" WHERE r.id=?2", n, id)) }
func lookup(owner, name, n string) Repo {
	return scan(db.QueryRow(projection+" WHERE r.owner=?2 AND r.name=?3", n, owner, name))
}
func canSee(repo Repo) bool {
	return !repo.Disabled && repo.ID != "" && (!repo.Private || repo.Role != "")
}
func list(n, kind string) []Repo {
	q := projection
	order := " ORDER BY r.rowid DESC LIMIT 500"
	switch kind {
	case "recent":
		q += " JOIN visits v ON v.repo=r.id AND v.user=?1 WHERE blocked=0 AND (access!='' OR r.private=0)"
		order = " ORDER BY v.seen DESC LIMIT 10"
	case "mine":
		q += " WHERE blocked=0 AND (access!='' OR (r.private=0 AND EXISTS(SELECT 1 FROM stars WHERE repo=r.id AND name=?1)))"
	case "public":
		q += " WHERE blocked=0 AND r.private=0"
	}
	a := []Repo{}
	each(q+order, []any{n}, func(row *sql.Rows) { a = append(a, scan(row)) })
	for i := range a {
		a[i].Size = repoSize(a[i])
	}
	return a
}
func gitAccess(r *http.Request, owner, name string, write bool) (Repo, bool) {
	_, token, basic := r.BasicAuth()
	if !basic && !write {
		repo := lookup(owner, name, "")
		return repo, canSee(repo)
	}
	var id, user, scope, target string
	e := db.QueryRow("SELECT id,user,scope,repo FROM tokens JOIN users ON user=users.name WHERE verifier=? AND expires>? AND suspended=0", digest(token), now()).Scan(&id, &user, &scope, &target)
	if e != nil {
		return Repo{}, false
	}
	repo := lookup(owner, name, user)
	if !canSee(repo) || (target != "" && target != repo.ID) || write && (scope != "write" || repo.Role == "" || repo.Role == "read") {
		return Repo{}, false
	}
	execSQL("UPDATE tokens SET last=? WHERE id=?", now(), id)
	return repo, true
}
func validateRepo(in Input) {
	check(validRepo.MatchString(in.Name) && !strings.HasSuffix(in.Name, ".git") && !strings.HasSuffix(in.Name, ".") && len(in.Description) <= 512, 400, "Invalid repository name or description")
}
func createRepo(w http.ResponseWriter, u User, in Input) {
	check(!secure || u.Verified, 403, "Verify your email first")
	if in.Owner == "" {
		in.Owner = u.Name
	}
	if in.Branch == "" {
		in.Branch = "main"
	}
	validateRepo(in)
	check(in.Owner == u.Name || scalar("SELECT owner FROM orgs WHERE name=?", in.Owner) == u.Name || scalar("SELECT role FROM members WHERE target=? AND name=? AND pending=0", "@"+in.Owner, u.Name) == "admin", 403, "Owner access required")
	check(lookup(in.Owner, in.Name, u.Name).ID == "", 409, "Name unavailable")
	repo := Repo{ID: random(), Owner: in.Owner, Name: in.Name, Branch: in.Branch, Description: in.Description, Private: in.Private}
	gitLock.Lock()
	defer gitLock.Unlock()
	check(initRepo(repo) == nil, 400, "Invalid branch or storage unavailable")
	if left, e := remaining(repo); e != nil || left < repoSize(repo) {
		os.RemoveAll(gitPath(repo))
		fail(w, 413, "Storage quota exceeded")
		return
	}
	execSQL("INSERT INTO repos VALUES(?,?,?,?,?,?)", repo.ID, repo.Owner, repo.Name, repo.Description, repo.Private, repo.Branch)
	audit(u.Name + " created " + repo.ID)
	respond(w, byID(repo.ID, u.Name))
}
func repository(w http.ResponseWriter, r *http.Request, u User, p string, in Input) {
	parts := strings.Split(p, "/")
	check(len(parts) == 3 || len(parts) == 4, 404, "Unknown route")
	action := ""
	if len(parts) == 4 {
		action = parts[3]
	}
	post := r.Method == "POST"
	n := u.Name
	repo := lookup(parts[1], parts[2], n)
	if post && action == "members" && in.Action == "accept" && repo.ID != "" {
		accept(w, repo.ID, n)
		return
	}
	check(canSee(repo), 404, "Repository unavailable")
	manager := repo.Role == "owner" || repo.Role == "admin"
	switch action {
	case "members":
		members(w, r, repo.ID, n, manager, in)
		return
	case "issues", "pulls":
		threads(w, r, repo, n, action, in)
		return
	}
	if !post {
		if action == "" {
			if n != "" {
				execSQL("INSERT OR REPLACE INTO visits SELECT ?,id,? FROM repos WHERE id=?", n, now(), repo.ID)
			}
			repo.Size = repoSize(repo)
			respond(w, repo)
			return
		}
		switch action {
		case "tree", "blob", "commits", "commit", "refs", "raw", "zip", "compare":
			browse(w, r, repo, action)
		default:
			fail(w, 404, "Unknown route")
		}
		return
	}
	switch action {
	case "star":
		if execSQL("DELETE FROM stars WHERE repo=? AND name=?", repo.ID, n) == 0 {
			execSQL("INSERT INTO stars VALUES(?,?)", repo.ID, n)
		}
	case "settings":
		check(manager, 403, "Administrator required")
		validateRepo(in)
		check(execSQL("UPDATE OR IGNORE repos SET name=?,private=?,description=? WHERE id=?", in.Name, in.Private, in.Description, repo.ID) == 1, 409, "Name unavailable")
		execSQL("UPDATE inbox SET path=?,text=? WHERE repo=? AND path!=''", "/api/repos/"+repo.Owner+"/"+in.Name+"/members", "Invitation to "+repo.Owner+"/"+in.Name, repo.ID)
		audit(n + " changed metadata " + repo.ID)
	case "delete":
		check(repo.Role == "owner" && in.Confirm == repo.Name, 403, "Owner and confirmation required")
		gitLock.Lock()
		defer gitLock.Unlock()
		execSQL("DELETE FROM repos WHERE id=?", repo.ID)
		must(os.RemoveAll(gitPath(repo)))
		audit(n + " deleted " + repo.ID)
	default:
		fail(w, 405, "Web changes to Git data are disabled")
		return
	}
	respond(w, M{})
}
func accept(w http.ResponseWriter, target, n string) {
	check(execSQL("UPDATE members SET pending=0 WHERE target=? AND name=? AND pending=1", target, n) == 1, 404, "No invitation")
	if strings.HasPrefix(target, "@") {
		execSQL("DELETE FROM inbox WHERE user=? AND path=?", n, "/api/orgs/"+target[1:]+"/members")
	} else {
		execSQL("DELETE FROM inbox WHERE user=? AND repo=? AND path!=''", n, target)
	}
	respond(w, M{})
}
func members(w http.ResponseWriter, r *http.Request, target, n string, manager bool, in Input) {
	if r.Method == "POST" && in.Action == "accept" {
		accept(w, target, n)
		return
	}
	check(manager, 403, "Administrator required")
	if r.Method == "POST" {
		check(in.Name != n && scalar("SELECT name FROM users WHERE name=? AND suspended=0", in.Name) != "", 400, "Select another user")
		check(in.Role == "admin" || in.Role == "write" || in.Role == "read" || in.Role == "", 400, "Invalid role")
		path := "/api/orgs/" + strings.TrimPrefix(target, "@") + "/members"
		title := target
		if !strings.HasPrefix(target, "@") {
			repo := byID(target, n)
			check(byID(target, in.Name).Role != "owner", 400, "Cannot change owner")
			title = repo.Owner + "/" + repo.Name
			path = "/api/repos/" + title + "/members"
		} else {
			check(scalar("SELECT owner FROM orgs WHERE name=?", target[1:]) != in.Name, 400, "Cannot change owner")
		}
		if in.Role == "" {
			execSQL("DELETE FROM members WHERE target=? AND name=?", target, in.Name)
			execSQL("DELETE FROM inbox WHERE user=? AND path=?", in.Name, path)
		} else if execSQL("UPDATE members SET role=? WHERE target=? AND name=?", in.Role, target, in.Name) == 0 {
			if !strings.HasPrefix(target, "@") {
				var count int64
				must(db.QueryRow("SELECT count(*) FROM members WHERE target=?", target).Scan(&count))
				check(count < gitLimit("COLLABORATORS", 5), 409, "Collaborator limit reached")
			}
			execSQL("INSERT INTO members VALUES(?,?,?,1)", target, in.Name, in.Role)
			var id any
			if !strings.HasPrefix(target, "@") {
				id = target
			}
			execSQL("INSERT INTO inbox(user,text,path,repo) VALUES(?,?,?,?)", in.Name, "Invitation to "+title, path, id)
		}
		audit(fmt.Sprintf("%s set membership %s %s %s", n, target, in.Name, in.Role))
	}
	a := []M{}
	each("SELECT name,role,pending FROM members WHERE target=?", []any{target}, func(row *sql.Rows) {
		var name, role string
		var pending bool
		must(row.Scan(&name, &role, &pending))
		a = append(a, M{"name": name, "role": role, "pending": pending})
	})
	respond(w, a)
}
