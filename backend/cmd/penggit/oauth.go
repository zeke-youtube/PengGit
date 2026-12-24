package main

import (
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const client = "penggit-cli"

var challengeRE = regexp.MustCompile("^[0-9A-Za-z_-]{43}$")
var verifierRE = regexp.MustCompile("^[0-9a-zA-Z._~-]{43,128}$")
var consent = template.Must(template.New("consent").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Authorize Git · PengGit</title>
<style>body{background:linear-gradient(#0b1b3b,#102a5e);min-height:100vh;display:grid;place-items:center;margin:0;font:16px/1.55 system-ui;color:#0b1b3b}main{max-width:26rem;background:white;padding:2rem;border-radius:18px;margin:1rem}button,input{border:1px solid #abc;border-radius:8px;padding:12px;font:inherit;margin:4px}button{cursor:pointer}button[value=allow]{background:#135bdb;color:white}</style>
<main><img alt="PengGit" width="72" src="/assets/branding/logo.png">
{{if .done}}<h1>{{.done}}</h1><a href="/dashboard">Back to PengGit</a>
{{else if .ticket}}<h1>Authorize Git?</h1><p>Signed in as <strong>{{.name}}</strong></p>
<p>The Git credential helper is requesting <strong>{{.scope}}</strong> access across all repositories you can access, renewable for up to 30 days.</p>
{{if .code}}<p>Verify that your terminal shows <strong>{{.code}}</strong>.</p>{{end}}
<p>Approve only if you started this operation on your own device. You can revoke access in settings.</p>
<form method="post"><input type="hidden" name="ticket" value="{{.ticket}}"><button name="decision" value="deny">Deny</button><button name="decision" value="allow">Approve</button></form>
{{else}}<h1>Connect your device</h1><form><label>Code from your terminal <input name="user_code" required></label><button>Continue</button></form>{{end}}</main></html>`))

func validRedirect(s string) bool {
	u, e := url.Parse(s)
	if e != nil {
		return false
	}
	port, e := strconv.Atoi(u.Port())
	return e == nil && port >= 1024 && port <= 65535 && s == "http://127.0.0.1:"+strconv.Itoa(port)
}
func validScope(s string) bool {
	return s == "read_repository" || s == "read_repository write_repository"
}
func oauth(w http.ResponseWriter, r *http.Request) {
	check(!limited(r), 429, "Too many authorization requests")
	check(r.Method == "GET" || r.Method == "POST", 405, "Method unavailable")
	check(r.ParseForm() == nil, 400, "Invalid form")
	mutation.Lock()
	defer mutation.Unlock()
	path := r.URL.Path
	f := r.PostForm.Get
	for _, table := range []string{"consents", "grants", "devices"} {
		execSQL("DELETE FROM "+table+" WHERE expires<=?", now())
	}
	if path == "/oauth/token" || path == "/oauth/device/code" {
		id, _, _ := r.BasicAuth()
		if id == "" {
			id = f("client_id")
		}
		check(r.Method == "POST" && id == client, 400, "Invalid client")
		if path == "/oauth/token" {
			exchange(w, r)
			return
		}
		scope := f("scope")
		check(validScope(scope), 400, "Invalid scope")
		code := strings.ToUpper(random()[:10])
		device := random()
		execSQL("INSERT INTO devices(verifier,code,scope,expires) VALUES(?,?,?,?)", digest(device), code, scope, now()+600)
		respond(w, M{"device_code": device, "user_code": code, "verification_uri": origin + "/oauth/device", "verification_uri_complete": origin + "/oauth/device?user_code=" + code, "interval": 5, "expires_in": 600})
		return
	}
	check(path == "/oauth/authorize" || path == "/oauth/device", 404, "Unknown OAuth endpoint")
	u := session(r)
	if u.Name == "" {
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), 303)
		return
	}
	check(!secure || u.Verified, 403, "Verify email first")
	// Chromium sends Origin: null on form posts under no-referrer. Keep
	// consent posts same-origin and omit the referrer on the loopback hop.
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self' http://127.0.0.1:*")
	var scope, challenge, state, redirect string
	if r.Method == "GET" {
		q := r.URL.Query().Get
		code := ""
		if path == "/oauth/device" {
			code = strings.ToUpper(q("user_code"))
			if code == "" {
				must(consent.Execute(w, M{}))
				return
			}
			scope = scalar("SELECT scope FROM devices WHERE code=? AND status='authorization_pending'", code)
			check(scope != "", 400, "Invalid device code")
			state = code
		} else {
			scope = q("scope")
			challenge = q("code_challenge")
			state = q("state")
			redirect = q("redirect_uri")
			check(q("response_type") == "code" && q("client_id") == client && validScope(scope) && validRedirect(redirect) && state != "" && len(state) <= 512 && q("code_challenge_method") == "S256" && challengeRE.MatchString(challenge), 400, "Invalid authorization request")
		}
		ticket := random()
		execSQL("INSERT INTO consents VALUES(?,?,?,?,?,?,?)", digest(ticket), u.Session, challenge, redirect, scope, state, now()+300)
		must(consent.Execute(w, M{"name": u.Name, "scope": scope, "ticket": ticket, "code": code}))
		return
	}
	check(r.Header.Get("Origin") == origin, 403, "Invalid origin")
	e := db.QueryRow("DELETE FROM consents WHERE verifier=? AND session=? RETURNING challenge,redirect,scope,state", digest(f("ticket")), u.Session).Scan(&challenge, &redirect, &scope, &state)
	check(e == nil, 400, "Invalid or expired consent")
	allow := f("decision") == "allow"
	if redirect == "" {
		status, msg := "access_denied", "Request denied"
		if allow {
			status, msg = "approved", "Device approved"
		}
		check(execSQL("UPDATE devices SET user=?,status=? WHERE code=? AND status='authorization_pending'", u.Name, status, state) == 1, 400, "Expired device code")
		must(consent.Execute(w, M{"done": msg}))
		return
	}
	values := url.Values{"state": {state}}
	if allow {
		code := random()
		execSQL("INSERT INTO grants VALUES(?,?,?,?,?,?)", digest(code), u.Name, challenge, redirect, scope, now()+90)
		values.Set("code", code)
	} else {
		values.Set("error", "access_denied")
	}
	http.Redirect(w, r, redirect+"?"+values.Encode(), 303)
}
func exchange(w http.ResponseWriter, r *http.Request) {
	f := r.PostForm.Get
	var user, scope string
	until := now() + 30*86400
	switch f("grant_type") {
	case "authorization_code":
		v := f("code_verifier")
		check(verifierRE.MatchString(v), 400, "invalid_grant")
		h := sha256.Sum256([]byte(v))
		e := db.QueryRow("DELETE FROM grants WHERE verifier=? AND redirect=? AND challenge=? RETURNING user,scope", digest(f("code")), f("redirect_uri"), base64.RawURLEncoding.EncodeToString(h[:])).Scan(&user, &scope)
		check(e == nil, 400, "invalid_grant")
	case "refresh_token":
		e := db.QueryRow("DELETE FROM tokens WHERE refresh=? AND until>? RETURNING user,scope,until", digest(f("refresh_token")), now()).Scan(&user, &scope, &until)
		check(e == nil, 400, "invalid_grant")
	case "urn:ietf:params:oauth:grant-type:device_code":
		key := digest(f("device_code"))
		var last int64
		var status string
		check(db.QueryRow("SELECT status,polled FROM devices WHERE verifier=?", key).Scan(&status, &last) == nil, 400, "expired_token")
		if status == "authorization_pending" {
			execSQL("UPDATE devices SET polled=? WHERE verifier=?", now(), key)
			check(last+5 <= now(), 400, "slow_down")
			fail(w, 400, status)
			return
		}
		check(db.QueryRow("DELETE FROM devices WHERE verifier=? RETURNING user,scope", key).Scan(&user, &scope) == nil && status == "approved", 400, "access_denied")
	default:
		fail(w, 400, "unsupported_grant_type")
		return
	}
	check(scalar("SELECT name FROM users WHERE name=? AND suspended=0", user) != "", 400, "invalid_grant")
	token, refresh := "pg_"+random(), random()
	role := "read"
	if strings.Contains(scope, "write") {
		role = "write"
	}
	execSQL("INSERT INTO tokens(id,verifier,user,name,scope,repo,expires,refresh,until) VALUES(?,?,?,'Git credential helper',?,'',?,?,?)", random(), digest(token), user, role, now()+3600, digest(refresh), until)
	respond(w, M{"access_token": token, "token_type": "Bearer", "refresh_token": refresh, "expires_in": 3600, "scope": scope})
}
