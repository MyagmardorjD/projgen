// Package web serves the projgen UI: a local page where a developer picks
// technologies, previews the files, and either downloads a ZIP or has the
// project created directly on their computer.
//
// The server is meant to listen on 127.0.0.1 only. Because it can write to
// disk, every request must use an allowed Host (blocks DNS rebinding) and
// every POST must carry the per-run token embedded in the page (blocks other
// websites from posting to localhost).
package web

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MyagmardorjD/projgen/internal/create"
	"github.com/MyagmardorjD/projgen/internal/entity"
	"github.com/MyagmardorjD/projgen/internal/extra"
	"github.com/MyagmardorjD/projgen/internal/generator"
	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/preset"
	"github.com/MyagmardorjD/projgen/internal/prompt"
	"github.com/MyagmardorjD/projgen/internal/upgrade"
	"github.com/MyagmardorjD/projgen/internal/versions"
)

//go:embed index.html
var indexHTML string

const tokenHeader = "X-Projgen-Token"

// Server holds the UI state for one projgen serve run.
type Server struct {
	token   string
	hosts   map[string]bool
	refresh func(versions.Versions) (versions.Versions, error)

	mu      sync.Mutex
	v       versions.Versions
	created map[string]bool // directories created in this run; only these can be opened

	// OpenDir opens dir in VS Code ("code") or the file manager ("folder").
	// Replaced in tests.
	OpenDir func(dir, with string) error
}

// New returns a server that generates with v and uses refresh for the
// "check for updates" button.
func New(v versions.Versions, refresh func(versions.Versions) (versions.Versions, error)) *Server {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return &Server{
		token:   hex.EncodeToString(b),
		hosts:   map[string]bool{},
		refresh: refresh,
		v:       v,
		created: map[string]bool{},
		OpenDir: openDir,
	}
}

// AllowHost adds a Host header value the server answers to, e.g. "127.0.0.1:8090".
func (s *Server) AllowHost(host string) { s.hosts[host] = true }

// Token returns the per-run token. Only the page and tests need it.
func (s *Server) Token() string { return s.token }

// Handler returns the HTTP handler with every route.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("GET /api/options", s.options)
	mux.HandleFunc("POST /api/preview", s.preview)
	mux.HandleFunc("POST /api/zip", s.zip)
	mux.HandleFunc("POST /api/create", s.create)
	mux.HandleFunc("POST /api/update", s.update)
	mux.HandleFunc("POST /api/open", s.open)
	mux.HandleFunc("POST /api/presets", s.savePreset)
	mux.HandleFunc("POST /api/entity/preview", s.entityPreview)
	mux.HandleFunc("POST /api/entity", s.entityAdd)
	mux.HandleFunc("POST /api/project", s.project)
	mux.HandleFunc("POST /api/field/preview", s.fieldPreview)
	mux.HandleFunc("POST /api/field", s.fieldAdd)
	mux.HandleFunc("POST /api/extra/preview", s.extraPreview)
	mux.HandleFunc("POST /api/extra", s.extraAdd)
	mux.HandleFunc("POST /api/extra/remove/preview", s.extraRemovePreview)
	mux.HandleFunc("POST /api/extra/remove", s.extraRemove)
	mux.HandleFunc("POST /api/upgrade/preview", s.upgradePreview)
	mux.HandleFunc("POST /api/upgrade", s.upgradeApply)
	return s.guard(mux)
}

func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.hosts[r.Host] {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get(tokenHeader)), []byte(s.token)) != 1 {
				http.Error(w, "missing or wrong token", http.StatusForbidden)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) index(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'")
	io.WriteString(w, strings.Replace(indexHTML, "__PROJGEN_TOKEN__", s.token, 1))
}

type versionRow struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Source  string `json:"source"`
}

type versionsResp struct {
	FetchedAt string       `json:"fetched_at"`
	Rows      []versionRow `json:"rows"`
}

func rows(v versions.Versions) versionsResp {
	r := versionsResp{}
	if !v.FetchedAt.IsZero() {
		r.FetchedAt = v.FetchedAt.Local().Format("2006-01-02 15:04")
	}
	add := func(name, ver, src string) { r.Rows = append(r.Rows, versionRow{name, ver, src}) }
	add("Go", v.Go, "go.dev")
	for _, m := range versions.Modules {
		add(m, v.Modules[m], "proxy.golang.org")
	}
	add("postgres image", v.Images["postgres"], "Docker Hub")
	add("mysql LTS image", v.Images["mysql"], "Docker Hub")
	add("redis image", v.Images["redis"], "Docker Hub")
	add("sonar-scanner-cli image", v.Images[versions.SonarScannerImage], "Docker Hub")
	for _, a := range versions.Actions {
		add(a, v.Actions[a], "GitHub")
	}
	add("Java LTS", v.Java[versions.JavaLTS], "api.adoptium.net")
	for _, k := range versions.JavaKeys[1:] {
		add(k, v.Java[k], versions.JavaSource(k))
	}
	return r
}

func (s *Server) current() versions.Versions {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.v
}

func (s *Server) options(w http.ResponseWriter, _ *http.Request) {
	presets, err := preset.Load()
	resp := map[string]any{
		"languages":      options.Languages,
		"frameworks":     options.Frameworks,
		"architectures":  options.Architectures,
		"builds":         options.Builds,
		"databases":      options.Databases,
		"extras":         options.Extras,
		"default_parent": create.DefaultParent(),
		"separator":      string(filepath.Separator),
		"file_manager":   fileManager(runtime.GOOS),
		"versions":       rows(s.current()),
		"presets":        presets,
		"field_types":    strings.Split(entity.TypeNames, ", "),
		"module_prefixes": map[string]string{
			"go": options.DefaultPrefix("go"), "java": options.DefaultPrefix("java"),
		},
		"java_keywords":  options.JavaKeywords(),
		"go_only_extras": options.GoOnlyExtras,
	}
	if err != nil {
		resp["preset_warning"] = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

// savePreset stores the current choices as the user's preset.
func (s *Server) savePreset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Options     options.Options `json:"options"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErrors(w, http.StatusBadRequest, errors.New("invalid request body"))
		return
	}
	p := preset.FromOptions(strings.TrimSpace(req.Name), strings.TrimSpace(req.Description), req.Options)
	path, err := preset.Save(p, false)
	if err != nil {
		writeErrors(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": p.Name, "path": path})
}

type request struct {
	Options options.Options `json:"options"`
	Parent  string          `json:"parent"`
	Force   bool            `json:"force"`
	Tidy    bool            `json:"tidy"`
	Git     bool            `json:"git"`
}

// decode reads the request and validates its options, answering 400 itself.
func decode(w http.ResponseWriter, r *http.Request) (request, bool) {
	var req request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErrors(w, http.StatusBadRequest, errors.New("invalid request body"))
		return req, false
	}
	if err := req.Options.Validate(); err != nil {
		writeErrors(w, http.StatusBadRequest, err)
		return req, false
	}
	return req, true
}

func (req request) dir() (string, error) {
	parent := strings.TrimSpace(req.Parent)
	if parent == "" {
		parent = create.DefaultParent()
	}
	return filepath.Abs(filepath.Join(prompt.ExpandHome(parent), req.Options.Name))
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	req, ok := decode(w, r)
	if !ok {
		return
	}
	files, err := generator.Render(req.Options, s.current())
	if err != nil {
		writeErrors(w, http.StatusInternalServerError, err)
		return
	}
	dir, err := req.dir()
	if err != nil {
		writeErrors(w, http.StatusBadRequest, err)
		return
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	entries, _ := os.ReadDir(dir)
	writeJSON(w, http.StatusOK, map[string]any{"dir": dir, "files": names, "dir_not_empty": len(entries) > 0})
}

func (s *Server) zip(w http.ResponseWriter, r *http.Request) {
	req, ok := decode(w, r)
	if !ok {
		return
	}
	files, err := generator.Render(req.Options, s.current())
	if err != nil {
		writeErrors(w, http.StatusInternalServerError, err)
		return
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		h := &zip.FileHeader{Name: req.Options.Name + "/" + n, Method: zip.Deflate, Modified: time.Now()}
		h.SetMode(0o644)
		if generator.Executable(n) {
			h.SetMode(0o755) // keep the wrapper executable when unzipped on macOS and Linux
		}
		f, err := zw.CreateHeader(h)
		if err == nil {
			_, err = f.Write(files[n])
		}
		if err != nil {
			writeErrors(w, http.StatusInternalServerError, err)
			return
		}
	}
	if err := zw.Close(); err != nil {
		writeErrors(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.zip"`, req.Options.Name))
	w.Write(buf.Bytes())
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	req, ok := decode(w, r)
	if !ok {
		return
	}
	dir, err := req.dir()
	if err != nil {
		writeErrors(w, http.StatusBadRequest, err)
		return
	}
	var log bytes.Buffer
	res, warns, err := create.Project(req.Options, s.current(), dir,
		generator.Flags{Force: req.Force}, create.Steps{Tidy: req.Tidy, Git: req.Git}, &log)
	if errors.Is(err, generator.ErrDirNotEmpty) {
		writeErrors(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		writeErrors(w, http.StatusInternalServerError, err)
		return
	}
	s.mu.Lock()
	s.created[dir] = true
	s.mu.Unlock()

	warnings := []string{}
	for _, wn := range warns {
		warnings = append(warnings, fmt.Sprintf("%s failed: %v", wn.Step, wn.Err))
	}
	_, hasCode := codeCommand(runtime.GOOS, dir, exec.LookPath, appInstalled)
	writeJSON(w, http.StatusOK, map[string]any{
		"dir":      dir,
		"files":    res.Files,
		"warnings": warnings,
		"log":      log.String(),
		"has_code": hasCode,
	})
}

type entityRequest struct {
	Dir    string         `json:"dir"`
	Name   string         `json:"name"`
	Fields []fieldRequest `json:"fields"`
	Force  bool           `json:"force"`
}

// fieldRequest is one field row of the entity and field forms.
type fieldRequest struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"` // string, text
	Target   string `json:"target"`   // ref: the entity referred to; empty means the one named like the field
	Optional bool   `json:"optional"` // ref: may be null
}

// fieldArgs writes the rows as the CLI arguments "name:type[:Target][:required|:optional]".
func fieldArgs(fields []fieldRequest) []string {
	args := make([]string, 0, len(fields))
	for _, f := range fields {
		a := strings.TrimSpace(f.Name) + ":" + f.Type
		switch {
		case f.Type == "ref":
			if t := strings.TrimSpace(f.Target); t != "" {
				a += ":" + t
			}
			if f.Optional {
				a += ":optional"
			}
		case f.Required:
			a += ":required"
		}
		args = append(args, a)
	}
	return args
}

// projectDir turns the folder the developer typed into an absolute path.
func projectDir(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", errors.New("choose the project folder")
	}
	return filepath.Abs(prompt.ExpandHome(strings.TrimSpace(raw)))
}

// decodeEntity reads an entity request, answering 400 itself. The fields go
// through the same parser as "projgen add entity".
func decodeEntity(w http.ResponseWriter, r *http.Request) (dir string, spec entity.Spec, force, ok bool) {
	var req entityRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErrors(w, http.StatusBadRequest, errors.New("invalid request body"))
		return "", spec, false, false
	}
	dir, err := projectDir(req.Dir)
	if err != nil {
		writeErrors(w, http.StatusBadRequest, err)
		return "", spec, false, false
	}
	spec, err = entity.Parse(strings.TrimSpace(req.Name), fieldArgs(req.Fields))
	if err != nil {
		writeErrors(w, http.StatusBadRequest, err)
		return "", spec, false, false
	}
	return dir, spec, req.Force, true
}

func (s *Server) entityPreview(w http.ResponseWriter, r *http.Request) {
	dir, spec, force, ok := decodeEntity(w, r)
	if !ok {
		return
	}
	res, err := entity.Preview(dir, spec, force, time.Now())
	writeEntity(w, dir, res, err)
}

func (s *Server) entityAdd(w http.ResponseWriter, r *http.Request) {
	dir, spec, force, ok := decodeEntity(w, r)
	if !ok {
		return
	}
	res, err := entity.Add(dir, spec, force, time.Now())
	writeEntity(w, dir, res, err)
}

func writeEntity(w http.ResponseWriter, dir string, res entity.Result, err error) {
	switch {
	case errors.Is(err, entity.ErrExists):
		writeErrors(w, http.StatusConflict, err)
		return
	case err != nil:
		// Not a project, bad project.yaml or a name Java cannot use: the developer can fix it.
		writeErrors(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dir":          dir,
		"created":      nonNil(res.Created),
		"modified":     nonNil(res.Modified),
		"skipped":      nonNil(res.Skipped),
		"manual":       nonNil(res.Manual),
		"notes":        nonNil(res.Notes),
		"auto_migrate": res.AutoMigrate,
		"java":         res.Java,
		"next":         nextStep(res.Java, res.Build, false),
	})
}

// nextStep is the command that builds and tests the project after a change.
func nextStep(java bool, b generator.Build, tidy bool) string {
	switch {
	case java:
		return b.Wrapper + " " + b.Verify
	case tidy:
		return "go mod tidy && go test ./..."
	}
	return "go test ./..."
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// project describes the projgen project in a folder: its choices and the
// extras it can still add.
func (s *Server) project(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir string `json:"dir"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErrors(w, http.StatusBadRequest, errors.New("invalid request body"))
		return
	}
	dir, err := projectDir(req.Dir)
	if err != nil {
		writeErrors(w, http.StatusBadRequest, err)
		return
	}
	o, err := extra.ReadProject(dir)
	if err != nil {
		writeErrors(w, http.StatusBadRequest, err)
		return
	}
	var addable []string
	for _, c := range options.ExtrasFor(o.Language) {
		if !o.HasExtra(c.Value) && !(c.Value == "migrations" && o.Database == "none") {
			addable = append(addable, c.Value)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"dir": dir, "options": o, "addable_extras": nonNil(addable)})
}

type fieldAddRequest struct {
	Dir    string         `json:"dir"`
	Entity string         `json:"entity"`
	Fields []fieldRequest `json:"fields"`
	Force  bool           `json:"force"`
}

func (s *Server) fieldPreview(w http.ResponseWriter, r *http.Request) { s.field(w, r, false) }
func (s *Server) fieldAdd(w http.ResponseWriter, r *http.Request)     { s.field(w, r, true) }

// field adds fields to an existing entity, like projgen add field.
func (s *Server) field(w http.ResponseWriter, r *http.Request, write bool) {
	var req fieldAddRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErrors(w, http.StatusBadRequest, errors.New("invalid request body"))
		return
	}
	dir, err := projectDir(req.Dir)
	if err != nil {
		writeErrors(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.Entity) == "" || len(req.Fields) == 0 {
		writeErrors(w, http.StatusBadRequest, errors.New("name the entity and at least one field"))
		return
	}
	var res entity.Result
	if write {
		res, err = entity.AddField(dir, strings.TrimSpace(req.Entity), fieldArgs(req.Fields), req.Force, time.Now())
	} else {
		res, err = entity.PreviewField(dir, strings.TrimSpace(req.Entity), fieldArgs(req.Fields), time.Now())
	}
	writeMerge(w, dir, err, entity.ErrConflict, map[string]any{
		"created":      nonNil(res.Created),
		"modified":     nonNil(res.Modified),
		"conflicts":    nonNil(res.Conflicts),
		"manual":       nonNil(res.Manual),
		"notes":        []string{},
		"auto_migrate": res.AutoMigrate,
		"java":         res.Java,
		"next":         nextStep(res.Java, res.Build, false),
	})
}

type extraAddRequest struct {
	Dir    string   `json:"dir"`
	Extras []string `json:"extras"`
	Force  bool     `json:"force"`
}

func (s *Server) extraPreview(w http.ResponseWriter, r *http.Request) { s.extra(w, r, false, false) }
func (s *Server) extraAdd(w http.ResponseWriter, r *http.Request)     { s.extra(w, r, true, false) }
func (s *Server) extraRemovePreview(w http.ResponseWriter, r *http.Request) {
	s.extra(w, r, false, true)
}
func (s *Server) extraRemove(w http.ResponseWriter, r *http.Request) { s.extra(w, r, true, true) }

// extra adds extras to an existing project, or removes them, like projgen
// add extra and projgen remove extra.
func (s *Server) extra(w http.ResponseWriter, r *http.Request, write, remove bool) {
	var req extraAddRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErrors(w, http.StatusBadRequest, errors.New("invalid request body"))
		return
	}
	dir, err := projectDir(req.Dir)
	if err != nil {
		writeErrors(w, http.StatusBadRequest, err)
		return
	}
	var res extra.Result
	switch {
	case remove && write:
		res, err = extra.Remove(dir, req.Extras, s.current(), req.Force)
	case remove:
		res, err = extra.PreviewRemove(dir, req.Extras, s.current())
	case write:
		res, err = extra.Add(dir, req.Extras, s.current(), req.Force)
	default:
		res, err = extra.Preview(dir, req.Extras, s.current())
	}
	writeMerge(w, dir, err, extra.ErrConflict, map[string]any{
		"created":      nonNil(res.Created),
		"modified":     nonNil(res.Modified),
		"removed":      nonNil(res.Removed),
		"conflicts":    nonNil(res.Conflicts),
		"manual":       []string{},
		"notes":        nonNil(res.Notes),
		"auto_migrate": false,
		"java":         res.Java,
		"next":         nextStep(res.Java, res.Build, true),
	})
}

func (s *Server) upgradePreview(w http.ResponseWriter, r *http.Request) { s.upgrade(w, r, false) }
func (s *Server) upgradeApply(w http.ResponseWriter, r *http.Request)   { s.upgrade(w, r, true) }

// upgrade raises the project's versions, like projgen upgrade.
func (s *Server) upgrade(w http.ResponseWriter, r *http.Request, write bool) {
	var req struct {
		Dir string `json:"dir"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErrors(w, http.StatusBadRequest, errors.New("invalid request body"))
		return
	}
	dir, err := projectDir(req.Dir)
	if err != nil {
		writeErrors(w, http.StatusBadRequest, err)
		return
	}
	res, err := upgrade.Upgrade(dir, s.current(), write)
	if err != nil {
		writeErrors(w, http.StatusBadRequest, err)
		return
	}
	changes := res.Changes
	if changes == nil {
		changes = []upgrade.Change{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dir":     dir,
		"changes": changes,
		"skipped": nonNil(res.Skipped),
		"next":    nextStep(res.Java, res.Build, true),
	})
}

// writeMerge answers an add field or add extra request. A conflict is 409
// with the result, so the page can list the files and offer to force; with
// force the files are written with markers and the answer is still 409.
func writeMerge(w http.ResponseWriter, dir string, err, errConflict error, body map[string]any) {
	body["dir"] = dir
	switch {
	case errors.Is(err, errConflict):
		body["errors"] = []string{err.Error()}
		writeJSON(w, http.StatusConflict, body)
	case err != nil:
		writeErrors(w, http.StatusBadRequest, err)
	default:
		writeJSON(w, http.StatusOK, body)
	}
}

func (s *Server) update(w http.ResponseWriter, _ *http.Request) {
	v, err := s.refresh(s.current())
	s.mu.Lock()
	s.v = v
	s.mu.Unlock()
	resp := map[string]any{"versions": rows(v)}
	if err != nil {
		resp["warning"] = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) open(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir  string `json:"dir"`
		With string `json:"with"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || (req.With != "code" && req.With != "folder") {
		writeErrors(w, http.StatusBadRequest, errors.New("invalid request body"))
		return
	}
	s.mu.Lock()
	allowed := s.created[req.Dir]
	s.mu.Unlock()
	if !allowed {
		writeErrors(w, http.StatusForbidden, errors.New("only projects created in this session can be opened"))
		return
	}
	if err := s.OpenDir(req.Dir, req.With); err != nil {
		writeErrors(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErrors(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string][]string{"errors": strings.Split(err.Error(), "\n")})
}
