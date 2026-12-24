package main

import (
	"context"
	"database/sql"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func community(w http.ResponseWriter, r *http.Request, u User, p string, in Input) {
	n := u.Name
	post := r.Method == "POST"
	switch {
	case p == "usage" && !post:
		gitLock.RLock()
		defer gitLock.RUnlock()
		used, e := usage(n, "")
		check(e == nil, 503, "Storage accounting unavailable")
		respond(w, M{"used": used, "limit": gitLimit("USER_BYTES", 1<<30)})
	case p == "recent" && !post:
		respond(w, list(n, "recent"))
	case p == "activity" && !post:
		a := []string{}
		each("SELECT text FROM logs WHERE kind='audit' AND substr(text,22,length(?)+1)=?||' ' ORDER BY rowid DESC LIMIT 20", []any{n, n}, func(row *sql.Rows) { var line string; must(row.Scan(&line)); a = append(a, line) })
		respond(w, a)
	case p == "admin":
		check(u.Admin, 403, "Administrator required")
		if post {
			switch in.Action {
			case "disable", "enable":
				id, _ := in.ID.(string)
				repo := byID(id, n)
				check(repo.ID != "" && in.Confirm == repo.Name, 400, "Confirm repository name")
				gitLock.Lock()
				defer gitLock.Unlock()
				if in.Action == "disable" {
					execSQL("INSERT OR IGNORE INTO disabled VALUES(?)", id)
				} else {
					execSQL("DELETE FROM disabled WHERE repo=?", id)
				}
				in.Name = repo.Owner + "/" + repo.Name
			case "suspend", "restore":
				check(in.Name != n && execSQL("UPDATE users SET suspended=? WHERE name=? AND admin=0", in.Action == "suspend", in.Name) == 1, 400, "Invalid account")
				if in.Action == "suspend" {
					revokeAll(in.Name)
				}
			case "registration", "limit":
				check(in.Action == "registration" && (in.Value == 0 || in.Value == 1) || in.Action == "limit" && in.Value >= 5 && in.Value <= 10000, 400, "Invalid setting")
				execSQL("UPDATE settings SET value=? WHERE key=?", in.Value, in.Action)
			default:
				fail(w, 400, "Invalid action")
				return
			}
			audit(n + " " + in.Action + " " + in.Name + " " + strconv.Itoa(in.Value))
			respond(w, M{})
			return
		}
		users := []M{}
		each("SELECT name,suspended,admin FROM users", nil, func(row *sql.Rows) {
			var name string
			var suspended, admin bool
			must(row.Scan(&name, &suspended, &admin))
			users = append(users, M{"name": name, "suspended": suspended, "admin": admin})
		})
		logs := func(kind string) []string {
			a := []string{}
			each("SELECT text FROM logs WHERE kind=? ORDER BY rowid DESC LIMIT 100", []any{kind}, func(row *sql.Rows) { var s string; must(row.Scan(&s)); a = append(a, s) })
			return a
		}
		backup, _ := os.ReadFile(filepath.Join(dataDir, "last-backup"))
		git, _ := exec.Command("git", "--version").Output()
		limit, _ := strconv.Atoi(setting("limit"))
		respond(w, M{"users": users, "repos": list(n, "all"), "git": string(git), "registration": setting("registration") == "1", "limit": limit, "audit": logs("audit"), "reports": logs("abuse"), "backup": string(backup)})
	case p == "report" && post:
		check(len(in.Body) > 0 && len(in.Body) <= 4096, 400, "Invalid report")
		execSQL("INSERT INTO logs VALUES('abuse',?)", n+": "+in.Body)
		respond(w, M{})
	case p == "orgs":
		if post {
			check(available(in.Name), 400, "Invalid or unavailable name")
			execSQL("INSERT INTO orgs VALUES(?,?)", in.Name, n)
			audit(n + " created organization " + in.Name)
		}
		a := []M{}
		each("SELECT o.name,CASE WHEN owner=?1 THEN 'owner' ELSE m.role END FROM orgs o LEFT JOIN members m ON m.target='@'||o.name AND m.name=?1 AND pending=0 WHERE owner=?1 OR m.role IS NOT NULL", []any{n}, func(row *sql.Rows) {
			var name, role string
			must(row.Scan(&name, &role))
			a = append(a, M{"name": name, "role": role})
		})
		respond(w, a)
	case strings.HasPrefix(p, "orgs/") && strings.HasSuffix(p, "/delete") && post:
		name := strings.TrimSuffix(p[5:], "/delete")
		check(in.Confirm == name && scalar("SELECT owner FROM orgs WHERE name=?", name) == n, 403, "Owner and confirmation required")
		check(scalar("SELECT id FROM repos WHERE owner=?", name) == "", 409, "Delete owned repositories first")
		execSQL("DELETE FROM orgs WHERE name=?", name)
		audit(n + " deleted organization " + name)
		respond(w, M{})
	case strings.HasPrefix(p, "orgs/") && strings.HasSuffix(p, "/members"):
		name := strings.TrimSuffix(p[5:], "/members")
		members(w, r, "@"+name, n, scalar("SELECT owner FROM orgs WHERE name=?", name) == n || scalar("SELECT role FROM members WHERE target=? AND name=? AND pending=0", "@"+name, n) == "admin", in)
	case p == "inbox" && !post:
		a := []M{}
		each("SELECT text,path FROM inbox WHERE user=? ORDER BY rowid DESC LIMIT 100", []any{n}, func(row *sql.Rows) {
			var text, path string
			must(row.Scan(&text, &path))
			a = append(a, M{"text": text, "path": path})
		})
		respond(w, a)
	default:
		fail(w, 404, "Unknown API endpoint")
	}
}

// Bind reviews to a concrete commit. Only exact, existing branch names are
// accepted, and no Git reference is written by the discussion service.
func reviewHead(r *http.Request, repo Repo, head, base string) string {
	select {
	case gitSlots <- struct{}{}:
		defer func() { <-gitSlots }()
	default:
		check(false, 503, "Git busy")
	}
	gitLock.RLock()
	defer gitLock.RUnlock()
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	v := revision{ctx, gitPath(repo), &snapshot{}}
	check(v.refs() == nil, 503, "Repository unavailable")
	resolve := func(name string) string {
		for _, branch := range v.Branches {
			if branch == name {
				out, e := v.run("rev-parse", "--verify", "--end-of-options", "refs/heads/"+branch+"^{commit}")
				if e == nil && hashPattern.MatchString(strings.TrimSpace(out)) {
					return strings.TrimSpace(out)
				}
			}
		}
		check(false, 400, "Choose an existing branch")
		return ""
	}
	check(base != head, 400, "Choose distinct branches")
	resolve(base)
	return resolve(head)
}
func threads(w http.ResponseWriter, r *http.Request, repo Repo, n, kind string, in Input) {
	if r.Method == "POST" {
		check(len(in.Title) <= 256 && len(in.Body) <= 50000 && len(in.Label) <= 64 && len(in.Assignee) <= 40 && len(in.Base)+len(in.Head) <= 400, 400, "Discussion too long")
		manager := repo.Role == "owner" || repo.Role == "admin" || repo.Role == "write"
		if in.Assignee != "" {
			check(scalar("SELECT name FROM users WHERE name=? AND suspended=0", in.Assignee) != "" && byID(repo.ID, in.Assignee).Role != "", 400, "Assign to a repository member")
		}
		if in.ID == nil || in.ID == float64(0) {
			if kind == "pulls" {
				reviewHead(r, repo, in.Head, in.Base)
			}
			check(strings.TrimSpace(in.Title) != "" && (kind == "issues" || in.Head != "" && in.Base != ""), 400, "Missing title or comparison")
			check(manager || in.Assignee == "" && in.Label == "", 403, "Write role required for assignment and labels")
			execSQL("INSERT INTO discussions(repo,kind,author,title,body,label,assignee,base,head) VALUES(?,?,?,?,?,?,?,?,?)", repo.ID, kind, n, in.Title, in.Body, in.Label, in.Assignee, in.Base, in.Head)
		} else {
			author := scalar("SELECT author FROM discussions WHERE id=? AND repo=? AND kind=?", in.ID, repo.ID, kind)
			check(author != "", 404, "Discussion unavailable")
			switch in.Action {
			case "close", "open":
				check(manager || n == author, 403, "Author or writer required")
				execSQL("UPDATE discussions SET closed=? WHERE id=?", in.Action == "close", in.ID)
			case "comment", "approve":
				if in.Action == "approve" {
					check(kind == "pulls" && manager && n != author, 403, "Independent writer required")
					var head, base string
					check(db.QueryRow("SELECT head,base FROM discussions WHERE id=? AND closed=0", in.ID).Scan(&head, &base) == nil, 409, "Pull request is closed")
					sha := reviewHead(r, repo, head, base)
					execSQL("INSERT OR REPLACE INTO approvals(thread,author,sha) VALUES(?,?,?)", in.ID, n, sha)
					audit(n + " approved " + repo.Owner + "/" + repo.Name + " " + sha)
					break
				}
				check(strings.TrimSpace(in.Body) != "", 400, "Enter a comment")
				execSQL("INSERT INTO comments(thread,author,body) VALUES(?,?,?)", in.ID, n, in.Body)
			case "assign":
				check(manager, 403, "Writer required")
				execSQL("UPDATE discussions SET assignee=?,label=? WHERE id=?", in.Assignee, in.Label, in.ID)
			default:
				fail(w, 400, "Invalid action")
				return
			}
		}
		execSQL(`INSERT INTO inbox(user,text,repo) SELECT name,?,? FROM users WHERE name<>? AND coalesce(json_extract(prefs,'$.notifications'),1) AND
 (name=? OR name=(SELECT owner FROM orgs WHERE name=?) OR name IN (SELECT name FROM members WHERE target IN (?,?) AND pending=0))`, n+" updated "+repo.Owner+"/"+repo.Name+" "+kind, repo.ID, n, repo.Owner, repo.Owner, repo.ID, "@"+repo.Owner)
	}
	a := []M{}
	each("SELECT id,title,author,body,label,assignee,base,head,closed FROM discussions WHERE repo=? AND kind=? ORDER BY id DESC LIMIT 100", []any{repo.ID, kind}, func(row *sql.Rows) {
		var id int
		var title, author, body, label, assignee, base, head string
		var closed bool
		must(row.Scan(&id, &title, &author, &body, &label, &assignee, &base, &head, &closed))
		a = append(a, M{"id": id, "title": title, "author": author, "body": body, "label": label, "assignee": assignee, "base": base, "head": head, "closed": closed})
	})
	for _, item := range a {
		comments := []M{}
		each("SELECT author,body FROM comments WHERE thread=? ORDER BY id LIMIT 100", []any{item["id"]}, func(row *sql.Rows) {
			var author, body string
			must(row.Scan(&author, &body))
			comments = append(comments, M{"author": author, "body": body})
		})
		item["comments"] = comments
		approvals := []M{}
		if kind == "pulls" {
			each("SELECT author,sha FROM approvals WHERE thread=?", []any{item["id"]}, func(row *sql.Rows) {
				var author, sha string
				must(row.Scan(&author, &sha))
				approvals = append(approvals, M{"author": author, "sha": sha})
			})
		}
		item["approvals"] = approvals
	}
	respond(w, a)
}
