package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// One server per data directory. Keep quota measurement, quarantine and ref
// updates in a single critical section, shared with backup and deletion.
var gitLock sync.RWMutex
var gitSlots = make(chan struct{}, 12)
var projectPart = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$")
var hashPattern = regexp.MustCompile("^[0-9a-f]{40}$")

func gitLimit(key string, fallback int64) int64 {
	v, e := strconv.ParseInt(os.Getenv("PENGGIT_"+key), 10, 64)
	if e != nil || v < 1 {
		return fallback
	}
	return v
}

func gitPath(repo Repo) string {
	if !projectPart.MatchString(repo.ID) {
		panic("invalid internal repository ID")
	}
	return filepath.Join(dataDir, "repositories", repo.ID+".git")
}

func gitCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.quotePath=false"}, args...)...)
	// No inherited proxy, hook, credential helper, SSH, or server secrets.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_NO_REPLACE_OBJECTS=1", "GIT_LITERAL_PATHSPECS=1", "GIT_TERMINAL_PROMPT=0"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

func initRepo(repo Repo) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if repo.Branch == "" || strings.HasPrefix(repo.Branch, "-") || len(repo.Branch) > 200 || gitCommand(ctx, "check-ref-format", "refs/heads/"+repo.Branch).Run() != nil {
		return errors.New("invalid branch")
	}
	dir := gitPath(repo)
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	if err := gitCommand(ctx, "init", "--bare", "--template=", "--initial-branch="+repo.Branch, dir).Run(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "hooks"), 0700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "hooks", "pre-receive"), []byte("#!/bin/sh\nexec \"$PENGGIT_EXEC\" pre-receive\n"), 0700)
}

func diskBytes(dir string) (int64, error) {
	var bytes int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return errors.New("unexpected symlink in repository")
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		bytes += info.Size()
		return nil
	})
	return bytes, err
}

func repoSize(repo Repo) int64 { n, _ := diskBytes(gitPath(repo)); return n }

// Organizations consume their owner's account quota, including projects
// created by delegated managers. The target store is counted by the hook.
func usage(owner, exclude string) (int64, error) {
	var used int64
	rows, e := db.Query(`SELECT r.id FROM repos r LEFT JOIN orgs o ON r.owner=o.name
 WHERE coalesce(o.owner,r.owner)=coalesce((SELECT owner FROM orgs WHERE name=?1),?1)
 AND r.id<>?2`, owner, exclude)
	if e != nil {
		return 0, e
	}
	defer rows.Close()
	for rows.Next() {
		var other Repo
		if e = rows.Scan(&other.ID); e != nil {
			return 0, e
		}
		n, e := diskBytes(gitPath(other))
		if e != nil {
			return 0, e
		}
		used += n
	}
	return used, rows.Err()
}

func remaining(repo Repo) (int64, error) {
	used, e := usage(repo.Owner, repo.ID)
	return min(gitLimit("USER_BYTES", 1<<30)-used, gitLimit("REPO_BYTES", 1<<30)), e
}

func gitHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	p := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 3)
	if len(p) != 3 || !strings.HasSuffix(p[1], ".git") || !projectPart.MatchString(p[0]) || !projectPart.MatchString(strings.TrimSuffix(p[1], ".git")) || strings.Contains(r.URL.EscapedPath(), "%") {
		http.Error(w, "Invalid repository path", 400)
		return
	}
	endpoint := p[2]
	service := endpoint
	query := ""
	if endpoint == "info/refs" && r.Method == "GET" {
		service = r.URL.Query().Get("service")
		query = "service=" + service
	} else if r.Method != "POST" || r.Header.Get("Content-Type") != "application/x-"+endpoint+"-request" {
		http.Error(w, "Smart HTTP required", 400)
		return
	}
	write := service == "git-receive-pack"
	if !write && service != "git-upload-pack" {
		http.Error(w, "Unsupported Git service", 400)
		return
	}
	owner, name := p[0], strings.TrimSuffix(p[1], ".git")
	authorize := func() (Repo, bool) {
		repo, ok := gitAccess(r, owner, name, write)
		if !ok {
			w.Header().Set("WWW-Authenticate", `Basic realm="PengGit"`)
			http.Error(w, "Authentication or repository access required", 401)
		}
		return repo, ok
	}
	select {
	case gitSlots <- struct{}{}:
		defer func() { <-gitSlots }()
	default:
		http.Error(w, "Git busy, retry later", 503)
		return
	}
	repo, ok := authorize()
	if !ok {
		return
	}
	push := write && r.Method == "POST"
	limit := gitLimit("PUSH_BYTES", 90<<20)
	if !push {
		limit = 10 << 20
	}
	if r.ContentLength > limit {
		http.Error(w, "Git request exceeds server size limit", 413)
		return
	}
	// receive-pack may complete without reading EOF. Bound and spool chunked
	// pushes before admitting them so excess data can never arrive after commit.
	var body io.Reader = r.Body
	if r.Method == "POST" && r.ContentLength < 0 {
		f, e := os.CreateTemp(dataDir, ".git-request-")
		if e != nil {
			http.Error(w, "Temporary storage unavailable", 503)
			return
		}
		defer f.Close()
		if err := os.Remove(f.Name()); err != nil {
			http.Error(w, "Temporary storage unavailable", 503)
			return
		}
		n, e := io.Copy(f, http.MaxBytesReader(w, r.Body, limit))
		if e != nil {
			http.Error(w, "Git request incomplete or too large", 413)
			return
		}
		r.ContentLength = n
		body = io.NewSectionReader(f, 0, n)
	}
	if push {
		gitLock.Lock()
		defer gitLock.Unlock()
	} else {
		gitLock.RLock()
		defer gitLock.RUnlock()
	}
	current, ok := authorize()
	if !ok {
		return
	}
	if current.ID != repo.ID {
		http.Error(w, "Repository changed, retry", 409)
		return
	}
	dir, e := filepath.Abs(gitPath(repo))
	if e != nil {
		http.Error(w, "Storage unavailable", 503)
		return
	}
	if st, e := os.Lstat(dir); e != nil || !st.IsDir() {
		http.Error(w, "Storage unavailable", 503)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	cmd := gitCommand(ctx, "-c", "http.getanyfile=false", "-c", "receive.fsckObjects=true", "-c", "receive.autoGC=false", "-c", "receive.updateServerInfo=false", "-c", "receive.unpackLimit=1", "-c", fmt.Sprintf("receive.maxInputSize=%d", limit), "-c", "pack.threads=1", "-c", "pack.windowMemory=32m", "-c", "core.deltaBaseCacheLimit=32m", "http-backend")
	cmd.Env = append(cmd.Env,
		"GIT_PROJECT_ROOT="+filepath.Dir(dir), "PATH_INFO=/"+filepath.Base(dir)+"/"+endpoint,
		"GIT_HTTP_EXPORT_ALL=1", "REQUEST_METHOD="+r.Method, "QUERY_STRING="+query,
		"REMOTE_ADDR=127.0.0.1", "SERVER_PROTOCOL=HTTP/1.1")
	if write {
		cmd.Env = append(cmd.Env, "REMOTE_USER=penggit")
	}
	if protocol := r.Header.Get("Git-Protocol"); protocol == "version=2" || protocol == "version=1" {
		cmd.Env = append(cmd.Env, "HTTP_GIT_PROTOCOL="+protocol)
	}
	if r.Method == "POST" {
		cmd.Stdin = body
		cmd.Env = append(cmd.Env, "CONTENT_TYPE="+r.Header.Get("Content-Type"), fmt.Sprintf("CONTENT_LENGTH=%d", r.ContentLength))
		enc := r.Header.Get("Content-Encoding")
		if !push && enc == "gzip" {
			cmd.Env = append(cmd.Env, "HTTP_CONTENT_ENCODING=gzip")
		} else if enc != "" {
			http.Error(w, "Unsupported Git encoding", 415)
			return
		}
	}
	if push {
		left, e := remaining(repo)
		exe, ee := os.Executable()
		h, he := os.Lstat(filepath.Join(dir, "hooks", "pre-receive"))
		if e != nil || ee != nil || he != nil || !h.Mode().IsRegular() || h.Mode()&0100 == 0 {
			http.Error(w, "Quota validation unavailable", 503)
			return
		}
		cmd.Env = append(cmd.Env, "PENGGIT_EXEC="+exe, fmt.Sprintf("PENGGIT_AVAILABLE=%d", left), fmt.Sprintf("PENGGIT_BLOB_BYTES=%d", gitLimit("BLOB_BYTES", 50<<20)), fmt.Sprintf("PENGGIT_OBJECTS=%d", gitLimit("OBJECTS", 100000)))
	}
	stdout, e := cmd.StdoutPipe()
	if e != nil || cmd.Start() != nil {
		http.Error(w, "Git unavailable", 503)
		return
	}
	reader := bufio.NewReader(stdout)
	headers, e := textproto.NewReader(reader).ReadMIMEHeader()
	if e != nil {
		cancel()
		cmd.Wait()
		http.Error(w, "Git backend failure", 502)
		return
	}
	status := 200
	if s := headers.Get("Status"); s != "" {
		status, _ = strconv.Atoi(strings.SplitN(s, " ", 2)[0])
		if status < 200 || status > 599 {
			status = 502
		}
	}
	w.Header().Set("Content-Type", headers.Get("Content-Type"))
	w.WriteHeader(status)
	if _, e = io.Copy(w, reader); e != nil {
		cancel()
	}
	if err := cmd.Wait(); err != nil {
		panic(http.ErrAbortHandler)
	}
}

// The hook is invoked by receive-pack while objects are quarantined and
// before any ref writes. Do not initialize the web server or open SQLite.
func hook() {
	if e := checkPush(); e != nil {
		fmt.Fprintln(os.Stderr, "PengGit:", e)
		os.Exit(1)
	}
	os.Exit(0)
}

func checkPush() error {
	available, e := strconv.ParseInt(os.Getenv("PENGGIT_AVAILABLE"), 10, 64)
	if e != nil {
		return errors.New("missing quota")
	}
	updates := bufio.NewScanner(os.Stdin)
	count := 0
	growth := int64(0)
	for updates.Scan() {
		count++
		if count > 512 {
			return errors.New("push fewer than 513 refs at once")
		}
		parts := strings.Split(updates.Text(), " ")
		if len(parts) != 3 || len(parts[2]) > 512 || !(strings.HasPrefix(parts[2], "refs/heads/") || strings.HasPrefix(parts[2], "refs/tags/")) {
			return errors.New("only branch and tag updates supported")
		}
		if parts[1] != strings.Repeat("0", 40) {
			// A packed ref update can also create a new loose ref.
			growth += 41
		}
	}
	if updates.Err() != nil || count == 0 {
		return errors.New("invalid updates")
	}
	size, e := diskBytes(".") // includes incoming objects and temporary indexes
	if e != nil {
		return errors.New("cannot account for storage")
	}
	if size+growth > available {
		return errors.New("storage quota exceeded for repository or owner")
	}
	q := os.Getenv("GIT_QUARANTINE_PATH")
	if q == "" {
		return nil
	} // updates referencing existing objects
	if q != os.Getenv("GIT_OBJECT_DIRECTORY") {
		return errors.New("quarantine mismatch")
	}
	// Isolate the incoming object store. git index-pack has already fixed
	// thin packs. Count unreachable objects too, not just the new branch tips.
	cmd := exec.Command("git", "cat-file", "--batch-all-objects", "--batch-check=%(objecttype) %(objectsize)", "--unordered")
	cmd.Env = append(os.Environ(), "GIT_ALTERNATE_OBJECT_DIRECTORIES=")
	pipe, e := cmd.StdoutPipe()
	if e != nil || cmd.Start() != nil {
		return errors.New("object verification unavailable")
	}
	var objects int64
	maxObjects, maxBlob := gitLimit("OBJECTS", 100000), gitLimit("BLOB_BYTES", 50<<20)
	scan := bufio.NewScanner(pipe)
	for scan.Scan() {
		objects++
		typ, val, _ := strings.Cut(scan.Text(), " ")
		n, e := strconv.ParseInt(val, 10, 64)
		if e != nil || n < 0 || objects > maxObjects {
			cmd.Process.Kill()
			cmd.Wait()
			return errors.New("too many objects or invalid object size")
		}
		if typ == "blob" && n > maxBlob || typ != "blob" && n > 10<<20 {
			cmd.Process.Kill()
			cmd.Wait()
			return fmt.Errorf("object too large (blob limit %d bytes, metadata limit 10 MiB)", maxBlob)
		}
	}
	if cmd.Wait() != nil || scan.Err() != nil {
		return errors.New("cannot validate incoming objects")
	}
	return nil
}
