package main

import (
	"crypto/subtle"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/argon2"
)

type M = map[string]any
type Input struct {
	Name, Email, Password, Code, Token, Owner, Description, Branch, Confirm, Scope, Repo, Role, Action, Bio, Prefs, Title, Body, Label, Assignee, Head, Base string
	Days, Value                                                                                                                                              int
	Private                                                                                                                                                  bool
	ID                                                                                                                                                       any
}
type User struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Admin    bool   `json:"admin"`
	Verified bool   `json:"verified"`
	Bio      string `json:"bio"`
	Prefs    string `json:"prefs"`
	TOTP     bool   `json:"totp"`
	Session  string `json:"-"`
}

func session(r *http.Request) (u User) {
	c, e := r.Cookie("penggit")
	if e != nil {
		return
	}
	e = db.QueryRow("SELECT u.name,email,admin,verified,bio,prefs,totp!='',s.id FROM users u JOIN sessions s ON s.name=u.name WHERE verifier=? AND expires>? AND suspended=0", digest(c.Value), now()).Scan(&u.Name, &u.Email, &u.Admin, &u.Verified, &u.Bio, &u.Prefs, &u.TOTP, &u.Session)
	if e == sql.ErrNoRows {
		return User{}
	}
	must(e)
	execSQL("UPDATE sessions SET last=? WHERE id=? AND last<?", now(), u.Session, now()-300)
	return
}
func sign(w http.ResponseWriter, r *http.Request, name string) {
	c, _ := r.Cookie("penggit")
	if c != nil {
		execSQL("DELETE FROM sessions WHERE verifier=?", digest(c.Value))
	}
	secret := random()
	age := 604800
	if name != "" {
		execSQL("INSERT INTO sessions VALUES(?,?,?,?,?)", random(), digest(secret), name, now()+int64(age), now())
	} else {
		age = -1
		secret = ""
	}
	http.SetCookie(w, &http.Cookie{Name: "penggit", Value: secret, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: age})
	respond(w, M{})
}
func password(p, salt string) string {
	return salt + "." + hex.EncodeToString(argon2.IDKey([]byte(p), []byte(salt), 3, 64*1024, 2, 32))
}
func newPassword(p string) string {
	check(len(p) >= 12 && len(p) <= 512, 400, "Use 12 to 512 bytes for your password")
	return password(p, random())
}
func authenticate(name, p, code string) {
	var hash, secret string
	e := db.QueryRow("SELECT password,totp FROM users WHERE name=? AND suspended=0", name).Scan(&hash, &secret)
	salt, _, _ := strings.Cut(hash, ".")
	match := subtle.ConstantTimeCompare([]byte(password(p, salt)), []byte(hash))
	check(e == nil && match == 1, 401, "Invalid credentials")
	if secret != "" {
		if !consumeOTP(name, secret, code) {
			check(execSQL("DELETE FROM codes WHERE verifier=? AND name=? AND kind='recovery'", digest(code), name) == 1, 401, "Enter a valid second factor")
		}
	}
}
func consumeOTP(name, secret, code string) bool {
	step := now() / 30
	for _, n := range []int64{step, step - 1, step + 1} {
		expected, e := totp.GenerateCode(secret, time.Unix(n*30, 0))
		if e == nil && subtle.ConstantTimeCompare([]byte(code), []byte(expected)) == 1 {
			return execSQL("UPDATE users SET step=? WHERE name=? AND step<?", n, name, n) == 1
		}
	}
	return false
}

func deliver(to, body string) error {
	addr := os.Getenv("SMTP_ADDR")
	if addr == "" && !secure {
		d := filepath.Join(dataDir, "outbox")
		if e := os.MkdirAll(d, 0700); e != nil {
			return e
		}
		return os.WriteFile(filepath.Join(d, random()+".txt"), []byte("To: "+to+"\n"+body), 0600)
	}
	host, _, e := net.SplitHostPort(addr)
	if e != nil {
		return e
	}
	conn, e := net.DialTimeout("tcp", addr, 5*time.Second)
	if e != nil {
		return e
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(12 * time.Second))
	c, e := smtp.NewClient(conn, host)
	if e != nil {
		return e
	}
	if ok, _ := c.Extension("STARTTLS"); ok || secure {
		if e = c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); e != nil {
			return e
		}
	}
	if username := os.Getenv("SMTP_USER"); username != "" {
		if e = c.Auth(smtp.PlainAuth("", username, os.Getenv("SMTP_PASSWORD"), host)); e != nil {
			return e
		}
	}
	from := env("SMTP_FROM", "noreply@localhost")
	if e = c.Mail(from); e != nil {
		return e
	}
	if e = c.Rcpt(to); e != nil {
		return e
	}
	stream, e := c.Data()
	if e != nil {
		return e
	}
	if _, e = fmt.Fprintf(stream, "From: %s\r\nTo: %s\r\nSubject: PengGit account\r\n\r\n%s\r\n", from, to, body); e != nil {
		return e
	}
	if e = stream.Close(); e != nil {
		return e
	}
	return c.Quit()
}
func sendCode(name, email, kind string) error {
	token := random()
	execSQL("DELETE FROM codes WHERE name=? AND kind=?", name, kind)
	execSQL("INSERT INTO codes VALUES(?,?,?,?)", digest(token), name, kind, now()+1800)
	return deliver(email, "Complete your "+kind+" request within 30 minutes. Ignore this if unexpected.\r\n"+origin+"/"+kind+"?token="+token)
}
func available(name string) bool {
	return allowed(name) && scalar("SELECT name FROM users WHERE name=? UNION SELECT name FROM orgs WHERE name=? UNION SELECT name FROM retired WHERE name=?", name, name, name) == ""
}
func api(w http.ResponseWriter, r *http.Request, p string, in Input) {
	u := session(r)
	n := u.Name
	post := r.Method == "POST"
	if post {
		in.Email = strings.ToLower(strings.TrimSpace(in.Email))
		switch p {
		case "register":
			check(setting("registration") == "1", 403, "Registration closed")
			in.Name = strings.ToLower(in.Name)
			addr, e := mail.ParseAddress(in.Email)
			check(e == nil && addr.Address == in.Email && !strings.ContainsAny(in.Email, "\r\n") && len(in.Email) < 255, 400, "Invalid email")
			check(available(in.Name), 400, "Username unavailable or invalid")
			check(execSQL("INSERT OR IGNORE INTO users(name,email,password) VALUES(?,?,?)", in.Name, in.Email, newPassword(in.Password)) == 1, 409, "Account unavailable")
			if sendCode(in.Name, in.Email, "verify") != nil {
				execSQL("DELETE FROM users WHERE name=?", in.Name)
				fail(w, 503, "Verification email failed")
				return
			}
			sign(w, r, in.Name)
			return
		case "login":
			v := strings.ToLower(in.Name)
			name := scalar("SELECT name FROM users WHERE name=? OR email=?", v, v)
			authenticate(name, in.Password, in.Code)
			sign(w, r, name)
			return
		case "logout":
			sign(w, r, "")
			return
		case "forgot":
			name := scalar("SELECT name FROM users WHERE email=?", in.Email)
			if name != "" && sendCode(name, in.Email, "reset") != nil {
				fail(w, 503, "Email unavailable")
				return
			}
			respond(w, M{})
			return
		case "verify", "reset":
			name := scalar("SELECT name FROM codes WHERE verifier=? AND kind=? AND expires>?", digest(in.Token), p, now())
			check(name != "", 400, "Invalid or expired link")
			if p == "verify" {
				execSQL("UPDATE users SET verified=1 WHERE name=?", name)
			} else {
				hash := newPassword(in.Password)
				execSQL("UPDATE users SET password=?,pending='' WHERE name=?", hash, name)
				revokeAll(name)
			}
			execSQL("DELETE FROM codes WHERE verifier=?", digest(in.Token))
			respond(w, M{})
			return
		}
	}
	if strings.HasPrefix(p, "users/") && !post {
		name := strings.TrimPrefix(p, "users/")
		var prefs struct {
			Private bool
			Avatar  string
		}
		json.Unmarshal([]byte(scalar("SELECT prefs FROM users WHERE name=? AND suspended=0", name)), &prefs)
		check(!prefs.Private && scalar("SELECT name FROM users WHERE name=? AND suspended=0", name) != "", 404, "Profile unavailable")
		respond(w, M{"name": name, "avatar": prefs.Avatar, "bio": scalar("SELECT bio FROM users WHERE name=?", name)})
		return
	}
	if p == "explore" && !post {
		respond(w, list(n, "public"))
		return
	}
	if strings.HasPrefix(p, "repos/") && !post {
		repository(w, r, u, p, in)
		return
	}
	if p == "me" && !post && n == "" {
		respond(w, nil)
		return
	}
	check(n != "", 401, "Sign in required")
	if !post {
		switch p {
		case "me":
			respond(w, u)
		case "repos":
			respond(w, list(n, "mine"))
		case "tokens":
			a := []M{}
			each("SELECT id,name,scope,repo,expires,last FROM tokens WHERE user=? ORDER BY rowid DESC", []any{n}, func(row *sql.Rows) {
				var id, name, scope, repo string
				var expires, last int64
				must(row.Scan(&id, &name, &scope, &repo, &expires, &last))
				a = append(a, M{"id": id, "name": name, "scope": scope, "repo": repo, "expires": expires, "last": last})
			})
			respond(w, a)
		case "sessions":
			a := []M{}
			each("SELECT id,last FROM sessions WHERE name=? AND expires>?", []any{n, now()}, func(row *sql.Rows) {
				var id string
				var last int64
				must(row.Scan(&id, &last))
				a = append(a, M{"id": id, "last": last, "current": id == u.Session})
			})
			respond(w, a)
		default:
			community(w, r, u, p, in)
		}
		return
	}
	switch p {
	case "sessions":
		execSQL("DELETE FROM sessions WHERE id=? AND name=?", in.ID, n)
	case "resend":
		check(!u.Verified && sendCode(n, u.Email, "verify") == nil, 400, "Unable to send verification")
	case "profile":
		var pref struct {
			Avatar, Theme, Language, Zone string
			Private, Notifications        bool
		}
		check(json.Unmarshal([]byte(in.Prefs), &pref) == nil && strings.HasPrefix(strings.TrimSpace(in.Prefs), "{") && (pref.Avatar == "" || strings.HasPrefix(pref.Avatar, "data:image/png;base64,") || strings.HasPrefix(pref.Avatar, "data:image/jpeg;base64,")), 400, "Invalid preferences or avatar")
		_, zoneErr := time.LoadLocation(pref.Zone)
		check(zoneErr == nil, 400, "Invalid time zone")
		check(len(in.Bio) <= 500 && len(in.Prefs) <= 110000 && json.Valid([]byte(in.Prefs)), 400, "Invalid profile")
		execSQL("UPDATE users SET bio=?,prefs=? WHERE name=?", in.Bio, in.Prefs, n)
	case "totp":
		authenticate(n, in.Password, in.Code)
		if u.TOTP {
			execSQL("UPDATE users SET totp='',pending='',step=0 WHERE name=?", n)
			execSQL("DELETE FROM codes WHERE name=? AND kind='recovery'", n)
		} else if in.Code == "" {
			key, e := totp.Generate(totp.GenerateOpts{Issuer: "PengGit", AccountName: n})
			must(e)
			execSQL("UPDATE users SET pending=? WHERE name=?", key.Secret(), n)
			respond(w, M{"secret": key.Secret()})
			return
		} else {
			secret := scalar("SELECT pending FROM users WHERE name=?", n)
			check(secret != "" && consumeOTP(n, secret, in.Code), 400, "Invalid code")
			execSQL("UPDATE users SET totp=pending,pending='' WHERE name=?", n)
			var codes []string
			for i := 0; i < 8; i++ {
				s := random()[:24]
				codes = append(codes, s)
				execSQL("INSERT INTO codes VALUES(?,?,'recovery',0)", digest(s), n)
			}
			execSQL("DELETE FROM sessions WHERE name=? AND id<>?", n, u.Session)
			respond(w, M{"recovery": codes})
			return
		}
	case "delete":
		check(in.Confirm == n, 400, "Confirm username")
		authenticate(n, in.Password, in.Code)
		check(scalar("SELECT id FROM repos WHERE owner=? UNION SELECT name FROM orgs WHERE owner=?", n, n) == "", 409, "Remove owned repositories and organizations first")
		execSQL("INSERT OR IGNORE INTO retired VALUES(?)", n)
		execSQL("DELETE FROM users WHERE name=?", n)
		sign(w, r, "")
		return
	case "tokens":
		check(!secure || u.Verified, 403, "Verify your email first")
		check(in.Days >= 1 && in.Days <= 365 && in.Name != "" && len(in.Name) <= 80 && (in.Scope == "read" || in.Scope == "write"), 400, "Invalid token parameters")
		if in.Repo != "" {
			check(scalar("SELECT id FROM repos WHERE id=?", in.Repo) != "" && canSee(byID(in.Repo, n)), 404, "Repository unavailable")
		}
		token := "pg_" + random()
		execSQL("INSERT INTO tokens(id,verifier,user,name,scope,repo,expires) VALUES(?,?,?,?,?,?,?)", random(), digest(token), n, in.Name, in.Scope, in.Repo, now()+int64(in.Days)*86400)
		respond(w, M{"token": token})
		return
	case "revoke":
		execSQL("DELETE FROM tokens WHERE id=? AND user=?", in.ID, n)
	case "repos":
		createRepo(w, u, in)
		return
	default:
		if strings.HasPrefix(p, "repos/") {
			repository(w, r, u, p, in)
		} else {
			community(w, r, u, p, in)
		}
		return
	}
	respond(w, M{})
}
func revokeAll(n string) {
	execSQL("DELETE FROM sessions WHERE name=?", n)
	execSQL("DELETE FROM tokens WHERE user=?", n)
	execSQL("DELETE FROM grants WHERE user=?", n)
	execSQL("DELETE FROM devices WHERE user=?", n)
}
