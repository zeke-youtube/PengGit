package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type gitEntry struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	id   string
}
type gitCommit struct {
	SHA     string   `json:"sha"`
	Parents []string `json:"parents"`
	Message string   `json:"message"`
	Author  string   `json:"author"`
	Date    string   `json:"date"`
}
type snapshot struct {
	Ref       string           `json:"ref"`
	SHA       string           `json:"sha"`
	Branches  []string         `json:"branches"`
	Tags      []string         `json:"tags"`
	Commits   []gitCommit      `json:"commits"`
	Entries   []gitEntry       `json:"entries"`
	Readme    string           `json:"readme"`
	Content   string           `json:"content"`
	Binary    bool             `json:"binary"`
	Size      int64            `json:"size"`
	Large     bool             `json:"large"`
	Diff      string           `json:"diff"`
	Added     int64            `json:"added"`
	Removed   int64            `json:"removed"`
	Files     []string         `json:"files"`
	Languages map[string]int64 `json:"languages"`
}
type revision struct {
	ctx context.Context
	dir string
	*snapshot
}

func (v revision) run(args ...string) (string, error) {
	cmd := gitCommand(v.ctx, args...)
	cmd.Dir = v.dir
	p, e := cmd.StdoutPipe()
	if e != nil {
		return "", e
	}
	if e = cmd.Start(); e != nil {
		return "", e
	}
	b, e := io.ReadAll(io.LimitReader(p, 4<<20+1))
	if len(b) > 4<<20 || e != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return "", errors.New("output too large")
	}
	if e = cmd.Wait(); e != nil {
		return "", e
	}
	return string(b), nil
}

func (v revision) refs() error {
	out, e := v.run("for-each-ref", "--format=%(refname)", "refs/heads", "refs/tags")
	if e != nil {
		return e
	}
	for _, ref := range strings.Split(out, "\n") {
		if b, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			v.Branches = append(v.Branches, b)
		}
		if t, ok := strings.CutPrefix(ref, "refs/tags/"); ok {
			v.Tags = append(v.Tags, t)
		}
	}
	return nil
}

// Resolve user input only via exact matches from for-each-ref. A commit
// permalink must still be reachable from a currently published ref.
func (v revision) resolve(name string) (string, error) {
	if hashPattern.MatchString(name) {
		out, e := v.run("for-each-ref", "--count=1", "--contains="+name, "--format=%(refname)", "refs/heads", "refs/tags")
		if e == nil && out != "" {
			return name, nil
		}
	}
	for _, group := range []struct {
		prefix string
		names  []string
	}{{"refs/heads/", v.Branches}, {"refs/tags/", v.Tags}} {
		for _, ref := range group.names {
			if name == ref || name == group.prefix+ref {
				out, e := v.run("rev-parse", "--verify", "--end-of-options", group.prefix+ref+"^{commit}")
				if e == nil && hashPattern.MatchString(strings.TrimSpace(out)) {
					return strings.TrimSpace(out), nil
				}
			}
		}
	}
	return "", errors.New("unknown ref")
}

func (v revision) list(tree string, recursive bool) ([]gitEntry, error) {
	args := []string{"ls-tree", "-zl"}
	if recursive {
		args = append(args, "-r")
	}
	out, e := v.run(append(args, tree)...)
	if e != nil {
		return nil, e
	}
	entries := []gitEntry{}
	for _, line := range strings.Split(out, "\x00") {
		if line == "" {
			continue
		}
		head, name, _ := strings.Cut(line, "\t")
		m := strings.Fields(head)
		if len(m) != 4 || !hashPattern.MatchString(m[2]) {
			return nil, errors.New("invalid tree")
		}
		if m[1] == "commit" {
			continue
		} // gitlink has no local object
		size, _ := strconv.ParseInt(m[3], 10, 64)
		entries = append(entries, gitEntry{name, m[1], size, m[2]})
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Type > entries[j].Type })
	return entries, nil
}

func (v revision) history(file string, n, skip int) error {
	args := []string{"log", "--format=%H%x00%P%x00%an%x00%aI%x00%B", "-z", "--max-count=" + strconv.Itoa(n), "--skip=" + strconv.Itoa(skip), v.SHA, "--"}
	if file != "" {
		args = append(args, file)
	}
	out, e := v.run(args...)
	if e != nil {
		return e
	}
	fields := strings.Split(out, "\x00")
	for len(fields) > 4 {
		parents := []string{}
		if fields[1] != "" {
			parents = strings.Split(fields[1], " ")
		}
		v.Commits = append(v.Commits, gitCommit{fields[0], parents, strings.TrimSpace(fields[4]), fields[2], fields[3]})
		fields = fields[5:]
	}
	return nil
}

func (v revision) changes(base string) error {
	args := []string{"show", "--root", "--first-parent", "--format="}
	if base != "" {
		sha, e := v.resolve(base)
		if e != nil {
			return e
		}
		args = []string{"diff", sha}
	}
	args = append(args, v.SHA, "--no-renames", "--no-ext-diff", "--no-textconv")
	out, e := v.run(append(args, "--numstat", "-z", "--")...)
	if e != nil {
		return e
	}
	for _, line := range strings.Split(out, "\x00") {
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 {
			continue
		}
		added, _ := strconv.ParseInt(f[0], 10, 64)
		removed, _ := strconv.ParseInt(f[1], 10, 64)
		v.Added += added
		v.Removed += removed
		v.Files = append(v.Files, f[2])
	}
	v.Diff, e = v.run(append(args, "--patch", "--")...)
	return e
}

func attachment(w http.ResponseWriter, name string) {
	w.Header().Set("Content-Disposition", "attachment; filename=\""+name+"\"")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Content-Type", "application/octet-stream")
}

func (v revision) file(w http.ResponseWriter, obj string, raw bool) error {
	t, e := v.run("cat-file", "-t", obj)
	if e != nil || t != "blob\n" {
		return errors.New("missing blob")
	}
	size, e := v.run("cat-file", "-s", obj)
	if e != nil {
		return e
	}
	v.Size, e = strconv.ParseInt(strings.TrimSpace(size), 10, 64)
	if e != nil {
		return e
	}
	if raw {
		attachment(w, "download")
		w.Header().Set("Content-Length", strings.TrimSpace(size))
		cmd := gitCommand(v.ctx, "cat-file", "blob", obj)
		cmd.Dir = v.dir
		cmd.Stdout = w
		if cmd.Run() != nil {
			panic(http.ErrAbortHandler)
		}
		return nil
	}
	v.Large = v.Size > 1<<20
	if !v.Large {
		b, e := v.run("cat-file", "blob", obj)
		if e != nil {
			return e
		}
		v.Binary = strings.IndexByte(b, 0) >= 0 || !utf8.ValidString(b)
		if !v.Binary {
			v.Content = b
		}
	}
	return nil
}

// Construct a regular-files-only ZIP. Symlink targets become plain text,
// gitlinks are omitted and .gitattributes never invokes substitutions.
func (v revision) archive(w http.ResponseWriter) error {
	entries, e := v.list(v.SHA, true)
	if e != nil {
		return e
	}
	var ids bytes.Buffer
	var total int64
	for _, entry := range entries {
		if !fs.ValidPath(entry.Name) || strings.ContainsAny(entry.Name, "\\:") || entry.Size < 0 || entry.Size > 256<<20-total || len(entries) > 10000 {
			return errors.New("archive limits")
		}
		total += entry.Size
		fmt.Fprintln(&ids, entry.id)
	}
	cmd := gitCommand(v.ctx, "cat-file", "--batch")
	cmd.Dir = v.dir
	cmd.Stdin = &ids
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	reader := bufio.NewReader(stdout)
	attachment(w, "source-"+v.SHA[:10]+".zip")
	archive := zip.NewWriter(w)
	for _, entry := range entries {
		line, e := reader.ReadString('\n')
		if e != nil || line != fmt.Sprintf("%s blob %d\n", entry.id, entry.Size) {
			panic(http.ErrAbortHandler)
		}
		dst, e := archive.Create(entry.Name)
		if e != nil {
			panic(http.ErrAbortHandler)
		}
		if _, e = io.CopyN(dst, reader, entry.Size); e != nil {
			panic(http.ErrAbortHandler)
		}
		if b, e := reader.ReadByte(); b != '\n' || e != nil {
			panic(http.ErrAbortHandler)
		}
	}
	if archive.Close() != nil {
		panic(http.ErrAbortHandler)
	}
	return nil
}

var languageExt = map[string]string{".go": "Go", ".js": "JavaScript", ".jsx": "JavaScript", ".ts": "TypeScript", ".tsx": "TypeScript", ".html": "HTML", ".css": "CSS", ".py": "Python", ".rb": "Ruby", ".rs": "Rust", ".cpp": "C++", ".c": "C", ".java": "Java", ".sh": "Shell", ".swift": "Swift", ".kt": "Kotlin", ".php": "PHP", ".cs": "C#", ".md": "Markdown", ".vue": "Vue"}

func (v revision) directory(obj string) error {
	entries, e := v.list(obj, false)
	if e != nil {
		return e
	}
	v.Entries = entries
	for _, entry := range entries {
		if entry.Type == "blob" && entry.Size <= 1<<20 && (strings.EqualFold(entry.Name, "readme.md") || strings.EqualFold(entry.Name, "readme")) {
			b, e := v.run("cat-file", "blob", entry.id)
			if e == nil && utf8.ValidString(b) && !strings.ContainsRune(b, 0) {
				v.Readme = b
			}
			break
		}
	}
	if obj == v.SHA {
		all, _ := v.list(obj, true)
		for _, entry := range all {
			if lang := languageExt[strings.ToLower(path.Ext(entry.Name))]; lang != "" {
				v.Languages[lang] += entry.Size
			}
		}
	}
	return nil
}

func browse(w http.ResponseWriter, r *http.Request, repo Repo, action string) {
	select {
	case gitSlots <- struct{}{}:
		defer func() { <-gitSlots }()
	default:
		fail(w, 503, "Git busy")
		return
	}
	gitLock.RLock()
	defer gitLock.RUnlock()
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	w.Header().Set("Cache-Control", "private, no-store")
	q := r.URL.Query()
	ref, file := q.Get("ref"), q.Get("path")
	if file != "" && (!fs.ValidPath(file) || file == "." || strings.ContainsRune(file, 0) || len(file) > 4096) {
		fail(w, 400, "Invalid file path")
		return
	}
	if ref == "" {
		ref = repo.Branch
	}
	v := revision{ctx, gitPath(repo), &snapshot{Ref: ref, Branches: []string{}, Tags: []string{}, Entries: []gitEntry{}, Commits: []gitCommit{}, Files: []string{}, Languages: map[string]int64{}}}
	if e := v.refs(); e != nil {
		fail(w, 503, "Repository unavailable")
		return
	}
	v.Size = repoSize(repo)
	if len(v.Branches)+len(v.Tags) == 0 && (action == "tree" || action == "refs" || action == "commits") {
		respond(w, v.snapshot)
		return
	}
	sha, e := v.resolve(ref)
	if e != nil && q.Get("ref") == "" && len(v.Branches) > 0 {
		v.Ref = v.Branches[0]
		sha, e = v.resolve(v.Ref)
	}
	if e != nil && q.Get("ref") == "" && len(v.Tags) > 0 {
		v.Ref = v.Tags[0]
		sha, e = v.resolve(v.Ref)
	}
	if e != nil && action != "refs" {
		fail(w, 404, "Unknown revision")
		return
	}
	v.SHA = sha
	obj := sha
	if file != "" {
		obj += ":" + file
	}
	switch action {
	case "refs":
		e = nil
	case "tree":
		e = v.directory(obj)
		if e == nil {
			e = v.history(file, 1, 0)
		}
	case "raw", "blob":
		e = v.file(w, obj, action == "raw")
		if e == nil && action == "raw" {
			return
		}
		if e == nil {
			e = v.history(file, 1, 0)
		}
	case "commits":
		skip, _ := strconv.Atoi(q.Get("skip"))
		e = v.history(file, 100, min(max(0, skip), 1000000))
	case "commit", "compare":
		base := ""
		if action == "compare" {
			base = q.Get("base")
			if base == "" {
				fail(w, 400, "Base ref required")
				return
			}
		}
		e = v.history("", 1, 0)
		if e == nil {
			e = v.changes(base)
		}
	case "zip":
		if e = v.archive(w); e == nil {
			return
		}
	default:
		fail(w, 404, "Unknown view")
		return
	}
	if e != nil {
		fail(w, 404, "Git object unavailable or too large to display")
		return
	}
	respond(w, v.snapshot)
}
