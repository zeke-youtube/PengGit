package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed schema.sql
var schema string
var db *sql.DB
var dataDir, origin, web string
var secure bool
var mutation sync.Mutex
var slots = make(chan struct{}, 64)
var validName = regexp.MustCompile("^[a-z0-9]([a-z0-9_-]{0,37}[a-z0-9])?$")
var validRepo = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._-]{0,99}$")

func allowed(s string) bool {
	return validName.MatchString(s) && !strings.Contains(" api admin orgs dashboard settings new assets explore docs login register logout oauth help features forgot reset verify users healthz tokens error privacy terms notifications profile signin signup repositories organizations ", " "+s+" ")
}
func env(k, d string) string {
	if s := os.Getenv(k); s != "" {
		return s
	}
	return d
}
func random() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func now() int64             { return time.Now().Unix() }
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func execSQL(q string, args ...any) int64 {
	res, e := db.Exec(q, args...)
	must(e)
	n, e := res.RowsAffected()
	must(e)
	return n
}
func each(q string, args []any, f func(*sql.Rows)) {
	rows, e := db.Query(q, args...)
	must(e)
	defer rows.Close()
	for rows.Next() {
		f(rows)
	}
	must(rows.Err())
}
func scalar(q string, args ...any) string {
	var s string
	e := db.QueryRow(q, args...).Scan(&s)
	if e != sql.ErrNoRows {
		must(e)
	}
	return s
}
func setting(k string) string { return scalar("SELECT value FROM settings WHERE key=?", k) }
func audit(s string) {
	execSQL("INSERT INTO logs VALUES('audit',?)", time.Now().UTC().Format(time.RFC3339)+" "+s)
}
func respond(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	respond(w, map[string]string{"error": message})
}

type problem struct {
	status  int
	message string
}

func check(ok bool, status int, message string) {
	if !ok {
		panic(problem{status, message})
	}
}

type counter struct {
	sync.Mutex
	minute int64
	hits   map[string]int
}

var rates counter

func limited(r *http.Request) bool {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if secure && os.Getenv("PENGGIT_TRUST_CLOUDFLARE") == "1" && net.ParseIP(r.Header.Get("CF-Connecting-IP")) != nil {
		ip = r.Header.Get("CF-Connecting-IP")
	}
	limit, _ := strconv.Atoi(setting("limit"))
	if strings.Contains(r.URL.Path, ".git/") {
		ip += ":git"
		limit *= 10
	}
	rates.Lock()
	defer rates.Unlock()
	if now()/60 != rates.minute {
		rates.minute = now() / 60
		rates.hits = map[string]int{}
	}
	if len(rates.hits) > 50000 {
		return true
	}
	rates.hits[ip]++
	return rates.hits[ip] > limit
}
func serve(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if v := recover(); v != nil {
			if v == http.ErrAbortHandler {
				panic(v)
			}
			if p, ok := v.(problem); ok {
				fail(w, p.status, p.message)
				return
			}
			slog.Error("request failed", "type", fmt.Sprintf("%T", v))
			fail(w, 500, "Internal server error")
		}
	}()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; style-src 'self' 'unsafe-inline'; form-action 'self'")
	if secure {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		http.Error(w, "Busy", 503)
		return
	}
	p := r.URL.Path
	if p == "/healthz" {
		check(db.Ping() == nil, 503, "Database unavailable")
		respond(w, "ok")
		return
	}
	if secure && r.Host != strings.TrimPrefix(origin, "https://") {
		fail(w, 400, "Invalid host")
		return
	}
	if parts := strings.SplitN(p, "/", 4); len(parts) >= 3 && strings.HasSuffix(parts[2], ".git") {
		if limited(r) {
			http.Error(w, "Git rate limit exceeded", 429)
			return
		}
		gitHTTP(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if strings.HasPrefix(p, "/oauth/") {
		oauth(w, r)
		return
	}
	if strings.HasPrefix(p, "/api/") {
		var in Input
		if r.Method == "POST" {
			check(r.Header.Get("X-PengGit") == "1" && (r.Header.Get("Origin") == "" || r.Header.Get("Origin") == origin) && strings.HasPrefix(r.Header.Get("Content-Type"), "application/json"), 403, "Invalid request origin or headers")
			check(!limited(r), 429, "Too many requests. Try again in one minute.")
			check(json.NewDecoder(r.Body).Decode(&in) == nil, 400, "Invalid JSON")
			mutation.Lock()
			defer mutation.Unlock()
		} else {
			check(r.Method == "GET", 405, "Method not allowed")
		}
		api(w, r, strings.TrimPrefix(p, "/api/"), in)
		return
	}
	check(r.Method == "GET" || r.Method == "HEAD", 405, "Method not allowed")
	if strings.HasPrefix(p, "/assets/") && regexp.MustCompile("^/assets/(branding|favicon|additional|icons)/[a-zA-Z0-9._-]+$").MatchString(p) && !strings.Contains(p, "..") {
		http.ServeFile(w, r, "."+p)
		return
	}
	if strings.HasPrefix(p, "/assets/") || p == "/favicon.ico" {
		http.FileServer(http.Dir(web)).ServeHTTP(w, r)
		return
	}
	http.ServeFile(w, r, filepath.Join(web, "index.html"))
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "pre-receive" {
		hook()
		return
	}
	syscall.Umask(0077)
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	var err error
	dataDir, err = filepath.Abs(env("PENGGIT_DATA_DIR", "data"))
	must(err)
	web = env("PENGGIT_WEB", "frontend/dist")
	port := env("PENGGIT_PORT", "8080")
	origin = env("PENGGIT_PUBLIC_URL", "http://localhost:"+port)
	u, e := url.Parse(origin)
	if e != nil || u.Host == "" || u.User != nil || origin != u.Scheme+"://"+u.Host {
		panic("invalid public origin")
	}
	secure = u.Scheme == "https"
	bind := env("PENGGIT_BIND", "127.0.0.1")
	if !secure && origin != "http://localhost:"+port && origin != "http://127.0.0.1:"+port {
		panic("HTTPS required")
	}
	if os.Getenv("PENGGIT_PRODUCTION") == "1" && (!secure || os.Getenv("SMTP_ADDR") == "" || os.Getenv("SMTP_FROM") == "") {
		panic("production requires HTTPS origin and SMTP")
	}
	must(os.MkdirAll(filepath.Join(dataDir, "repositories"), 0700))
	lock, e := os.OpenFile(filepath.Join(dataDir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	must(e)
	defer lock.Close()
	must(syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB))
	db, err = sql.Open("sqlite3", (&url.URL{Scheme: "file", Path: filepath.Join(dataDir, "penggit.db")}).String()+"?_busy_timeout=10000&_journal_mode=WAL&_foreign_keys=on&_synchronous=FULL")
	must(err)
	defer db.Close()
	db.SetMaxOpenConns(32)
	var version int
	must(db.QueryRow("PRAGMA user_version").Scan(&version))
	if version > 3 {
		panic("database requires newer PengGit")
	}
	tx, e := db.Begin()
	must(e)
	_, e = tx.Exec(schema)
	must(e)
	must(tx.Commit())
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "migrate":
			return
		case "admin":
			if len(os.Args) != 3 || execSQL("UPDATE users SET admin=1 WHERE name=? AND verified=1 AND suspended=0", os.Args[2]) != 1 {
				panic("expected existing verified username")
			}
			audit("CLI promoted " + os.Args[2])
			return
		default:
			panic("unknown command")
		}
	}
	server := &http.Server{Addr: net.JoinHostPort(bind, port), Handler: http.HandlerFunc(serve), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 180 * time.Second, WriteTimeout: 300 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		server.Shutdown(timeout)
		close(done)
	}()
	slog.Info("PengGit listening", "addr", server.Addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		panic(err)
	}
	<-done
}
