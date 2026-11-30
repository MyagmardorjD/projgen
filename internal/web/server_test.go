package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/versions"
)

type env struct {
	t      *testing.T
	s      *Server
	srv    *httptest.Server
	opened []string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("PROJGEN_PRESETS", "")

	e := &env{t: t}
	e.s = New(versions.Defaults(), func(v versions.Versions) (versions.Versions, error) {
		v.Go = "1.99"
		return v, errors.New("github: down")
	})
	e.s.OpenDir = func(dir, with string) error {
		e.opened = append(e.opened, with+":"+dir)
		return nil
	}
	e.srv = httptest.NewServer(e.s.Handler())
	t.Cleanup(e.srv.Close)
	e.s.AllowHost(strings.TrimPrefix(e.srv.URL, "http://"))
	return e
}

func (e *env) post(path string, body any) *http.Response {
	e.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(tokenHeader, e.s.Token())
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func decodeBody[T any](t *testing.T, r *http.Response) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func validReq(parent string) map[string]any {
	return map[string]any{
		"options": map[string]any{
			"name": "web-api", "module": "github.com/MyagmardorjD/web-api", "language": "go",
			"framework": "echo", "architecture": "hexagonal", "database": "mysql",
			"extras": []string{"docker", "docker-compose"},
		},
		"parent": parent,
	}
}

func TestIndexHasToken(t *testing.T) {
	e := newEnv(t)
	resp, err := e.srv.Client().Get(e.srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), e.s.Token()) || strings.Contains(string(body), "__PROJGEN_TOKEN__") {
		t.Error("page does not carry the run token")
	}
}

func TestGuard(t *testing.T) {
	e := newEnv(t)

	t.Run("wrong host", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, e.srv.URL+"/api/options", nil)
		req.Host = "evil.example:80"
		resp, err := e.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("status = %d, want 403", resp.StatusCode)
		}
	})

	t.Run("post without token", func(t *testing.T) {
		resp, err := e.srv.Client().Post(e.srv.URL+"/api/create", "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("status = %d, want 403", resp.StatusCode)
		}
	})
}

func TestOptions(t *testing.T) {
	t.Setenv(options.JavaPrefixEnv, "mn.example")
	e := newEnv(t)
	resp, err := e.srv.Client().Get(e.srv.URL + "/api/options")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got := decodeBody[struct {
		Frameworks    map[string][]struct{ Value string }
		DefaultParent string `json:"default_parent"`
		FileManager   string `json:"file_manager"`
		Versions      struct {
			Rows []struct{ Name, Version string }
		}
		Prefixes map[string]string `json:"module_prefixes"`
		Keywords []string          `json:"java_keywords"`
		GoOnly   []string          `json:"go_only_extras"`
	}](t, resp)
	if !slices.Equal(got.GoOnly, options.GoOnlyExtras) {
		t.Errorf("go only extras = %v", got.GoOnly)
	}
	if got.Prefixes["java"] != "mn.example" || got.Prefixes["go"] == "" || !slices.Contains(got.Keywords, "class") {
		t.Errorf("prefixes = %v, keywords = %v", got.Prefixes, got.Keywords)
	}
	if len(got.Frameworks["go"]) != 4 {
		t.Errorf("frameworks = %v", got.Frameworks)
	}
	if !strings.HasSuffix(filepath.ToSlash(got.DefaultParent), "source/repos") {
		t.Errorf("default parent = %s", got.DefaultParent)
	}
	if got.FileManager != fileManager(runtime.GOOS) {
		t.Errorf("file manager = %q, want %q", got.FileManager, fileManager(runtime.GOOS))
	}
	if len(got.Versions.Rows) == 0 || got.Versions.Rows[0].Version == "" {
		t.Errorf("versions missing: %+v", got.Versions)
	}
}

func TestPreview(t *testing.T) {
	e := newEnv(t)
	parent := t.TempDir()
	resp := e.post("/api/preview", validReq(parent))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	got := decodeBody[struct {
		Dir   string
		Files []string
	}](t, resp)
	if got.Dir != filepath.Join(parent, "web-api") {
		t.Errorf("dir = %s", got.Dir)
	}
	if !strings.Contains(strings.Join(got.Files, ","), "internal/adapters/http/router.go") {
		t.Errorf("files = %v", got.Files)
	}
	if _, err := os.Stat(got.Dir); !os.IsNotExist(err) {
		t.Error("preview wrote to disk")
	}
}

func TestPreview_InvalidOptions(t *testing.T) {
	e := newEnv(t)
	req := validReq(t.TempDir())
	req["options"].(map[string]any)["extras"] = []string{"docker-compose"}
	resp := e.post("/api/preview", req)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	got := decodeBody[struct{ Errors []string }](t, resp)
	if len(got.Errors) == 0 || !strings.Contains(got.Errors[0], "requires docker") {
		t.Errorf("errors = %v", got.Errors)
	}
}

func TestZip(t *testing.T) {
	e := newEnv(t)
	resp := e.post("/api/zip", validReq(""))
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("status = %d, type = %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	body, _ := io.ReadAll(resp.Body)
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{"web-api/go.mod", "web-api/docker-compose.yml", "web-api/cmd/server/main.go"} {
		if !names[want] {
			t.Errorf("zip missing %s", want)
		}
	}
}

func TestZipKeepsMavenWrapperExecutable(t *testing.T) {
	e := newEnv(t)
	req := validReq("")
	req["options"] = map[string]any{
		"name": "orders", "module": "com.techpartners.orders", "language": "java",
		"framework": "spring-boot", "architecture": "layered", "database": "none",
	}
	resp := e.post("/api/zip", req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	modes := map[string]os.FileMode{}
	for _, f := range zr.File {
		modes[f.Name] = f.Mode()
	}
	if m, ok := modes["orders/mvnw"]; !ok || m&0o111 == 0 {
		t.Errorf("orders/mvnw mode = %v, want executable", m)
	}
	if m := modes["orders/pom.xml"]; m&0o111 != 0 {
		t.Errorf("orders/pom.xml mode = %v, want not executable", m)
	}
}

func TestCreateAndOpen(t *testing.T) {
	e := newEnv(t)
	parent := t.TempDir()
	resp := e.post("/api/create", validReq(parent))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	got := decodeBody[struct{ Dir string }](t, resp)
	want := filepath.Join(parent, "web-api")
	if got.Dir != want {
		t.Fatalf("dir = %s, want %s", got.Dir, want)
	}
	if _, err := os.Stat(filepath.Join(want, "go.mod")); err != nil {
		t.Fatalf("project not written: %v", err)
	}

	t.Run("second create conflicts", func(t *testing.T) {
		if r := e.post("/api/create", validReq(parent)); r.StatusCode != http.StatusConflict {
			t.Errorf("status = %d, want 409", r.StatusCode)
		}
	})

	t.Run("open created dir", func(t *testing.T) {
		if r := e.post("/api/open", map[string]string{"dir": want, "with": "folder"}); r.StatusCode != http.StatusOK {
			t.Fatalf("status = %d", r.StatusCode)
		}
		if len(e.opened) != 1 || e.opened[0] != "folder:"+want {
			t.Errorf("opened = %v", e.opened)
		}
	})

	t.Run("open other dir refused", func(t *testing.T) {
		if r := e.post("/api/open", map[string]string{"dir": `C:\Windows`, "with": "folder"}); r.StatusCode != http.StatusForbidden {
			t.Errorf("status = %d, want 403", r.StatusCode)
		}
	})
}

func TestUpdateKeepsServingWithWarning(t *testing.T) {
	e := newEnv(t)
	resp := e.post("/api/update", map[string]any{})
	got := decodeBody[struct {
		Warning  string
		Versions struct {
			Rows []struct{ Name, Version string }
		}
	}](t, resp)
	if !strings.Contains(got.Warning, "github: down") {
		t.Errorf("warning = %q", got.Warning)
	}
	if got.Versions.Rows[0].Version != "1.99" {
		t.Errorf("go = %s, want refreshed 1.99", got.Versions.Rows[0].Version)
	}
}

func TestPresets(t *testing.T) {
	e := newEnv(t)
	listNames := func() []string {
		resp, err := e.srv.Client().Get(e.srv.URL + "/api/options")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		got := decodeBody[struct {
			Presets []struct{ Name, Source string }
		}](t, resp)
		var names []string
		for _, p := range got.Presets {
			names = append(names, p.Name+":"+p.Source)
		}
		return names
	}
	if !strings.Contains(strings.Join(listNames(), ","), "techpartners-go:built-in") {
		t.Errorf("built-in presets missing: %v", listNames())
	}

	body := map[string]any{"name": "web-team", "description": "saved from the page", "options": validReq("")["options"]}
	if r := e.post("/api/presets", body); r.StatusCode != http.StatusOK {
		t.Fatalf("save status = %d", r.StatusCode)
	}
	if !strings.Contains(strings.Join(listNames(), ","), "web-team:user") {
		t.Errorf("saved preset not listed: %v", listNames())
	}
	if r := e.post("/api/presets", body); r.StatusCode != http.StatusBadRequest {
		t.Errorf("duplicate save status = %d, want 400", r.StatusCode)
	}
	body["name"] = "Bad Name"
	if r := e.post("/api/presets", body); r.StatusCode != http.StatusBadRequest {
		t.Errorf("invalid name status = %d, want 400", r.StatusCode)
	}
}

func TestEntity(t *testing.T) {
	e := newEnv(t)
	parent := t.TempDir()
	if r := e.post("/api/create", validReq(parent)); r.StatusCode != http.StatusOK {
		t.Fatalf("create status = %d", r.StatusCode)
	}
	dir := filepath.Join(parent, "web-api")
	body := map[string]any{
		"dir":  dir,
		"name": "Product",
		"fields": []map[string]any{
			{"name": "name", "type": "string", "required": true},
			{"name": "price", "type": "float"},
		},
	}
	type result struct {
		Created  []string
		Modified []string
		Errors   []string
	}

	t.Run("preview writes nothing", func(t *testing.T) {
		r := e.post("/api/entity/preview", body)
		got := decodeBody[result](t, r)
		if r.StatusCode != http.StatusOK || len(got.Created) == 0 || len(got.Modified) != 2 {
			t.Fatalf("status = %d, %+v", r.StatusCode, got)
		}
		for _, f := range got.Created {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err == nil {
				t.Errorf("preview wrote %s", f)
			}
		}
	})

	t.Run("add", func(t *testing.T) {
		r := e.post("/api/entity", body)
		got := decodeBody[result](t, r)
		if r.StatusCode != http.StatusOK || len(got.Created) == 0 {
			t.Fatalf("status = %d, %+v", r.StatusCode, got)
		}
		for _, f := range got.Created {
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
				t.Errorf("not written: %s", f)
			}
		}
	})

	t.Run("again conflicts", func(t *testing.T) {
		if r := e.post("/api/entity", body); r.StatusCode != http.StatusConflict {
			t.Errorf("status = %d, want 409", r.StatusCode)
		}
	})

	t.Run("invalid field", func(t *testing.T) {
		bad := map[string]any{"dir": dir, "name": "Order2", "fields": []map[string]any{{"name": "unitPrice", "type": "float"}}}
		r := e.post("/api/entity", bad)
		got := decodeBody[result](t, r)
		if r.StatusCode != http.StatusBadRequest || !strings.Contains(strings.Join(got.Errors, " "), "snake_case") {
			t.Errorf("status = %d, errors = %v", r.StatusCode, got.Errors)
		}
	})

	t.Run("not a project", func(t *testing.T) {
		r := e.post("/api/entity/preview", map[string]any{"dir": t.TempDir(), "name": "Product",
			"fields": []map[string]any{{"name": "name", "type": "string"}}})
		if r.StatusCode != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", r.StatusCode)
		}
	})

	t.Run("needs token", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/entity", strings.NewReader("{}"))
		resp, err := e.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("status = %d, want 403", resp.StatusCode)
		}
	})
}

type mergeResult struct {
	Created, Modified, Removed, Conflicts, Manual, Notes, Errors []string
	Next                                                         string
}

func TestProjectAndExtra(t *testing.T) {
	e := newEnv(t)
	parent := t.TempDir()
	if r := e.post("/api/create", validReq(parent)); r.StatusCode != http.StatusOK {
		t.Fatalf("create status = %d", r.StatusCode)
	}
	dir := filepath.Join(parent, "web-api")

	r := e.post("/api/project", map[string]any{"dir": dir})
	proj := decodeBody[struct {
		Options struct{ Language string }
		Addable []string `json:"addable_extras"`
	}](t, r)
	if r.StatusCode != http.StatusOK || proj.Options.Language != "go" ||
		slices.Contains(proj.Addable, "docker") || !slices.Contains(proj.Addable, "redis") || !slices.Contains(proj.Addable, "qpay") {
		t.Fatalf("status = %d, %+v; want redis and qpay addable, docker already there", r.StatusCode, proj)
	}
	if r := e.post("/api/project", map[string]any{"dir": parent}); r.StatusCode != http.StatusBadRequest {
		t.Errorf("a folder without project.yaml: status = %d, want 400", r.StatusCode)
	}

	body := map[string]any{"dir": dir, "extras": []string{"redis"}}
	r = e.post("/api/extra/preview", body)
	got := decodeBody[mergeResult](t, r)
	if r.StatusCode != http.StatusOK || !slices.ContainsFunc(got.Created, func(f string) bool { return strings.HasSuffix(f, "cache.go") }) {
		t.Fatalf("preview: status = %d, %+v", r.StatusCode, got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "project.yaml")); strings.Contains(string(b), "redis") {
		t.Error("preview changed project.yaml")
	}

	r = e.post("/api/extra", body)
	got = decodeBody[mergeResult](t, r)
	if r.StatusCode != http.StatusOK || got.Next != "go mod tidy && go test ./..." {
		t.Fatalf("add: status = %d, %+v", r.StatusCode, got)
	}
	for _, f := range got.Created {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
			t.Errorf("not written: %v", err)
		}
	}
	if r := e.post("/api/extra", body); r.StatusCode != http.StatusBadRequest {
		t.Errorf("adding redis twice: status = %d, want 400", r.StatusCode)
	}
}

func TestField(t *testing.T) {
	e := newEnv(t)
	parent := t.TempDir()
	if r := e.post("/api/create", validReq(parent)); r.StatusCode != http.StatusOK {
		t.Fatalf("create status = %d", r.StatusCode)
	}
	dir := filepath.Join(parent, "web-api")
	if r := e.post("/api/entity", map[string]any{"dir": dir, "name": "Category",
		"fields": []map[string]any{{"name": "name", "type": "string", "required": true}}}); r.StatusCode != http.StatusOK {
		t.Fatalf("entity status = %d", r.StatusCode)
	}

	fields := []map[string]any{
		{"name": "sku", "type": "string", "required": true},
		{"name": "parent", "type": "ref", "target": "Category", "optional": true},
	}
	r := e.post("/api/field/preview", map[string]any{"dir": dir, "entity": "Category", "fields": fields})
	got := decodeBody[mergeResult](t, r)
	if r.StatusCode != http.StatusOK || len(got.Modified) == 0 ||
		!slices.ContainsFunc(got.Created, func(f string) bool { return strings.HasSuffix(f, "_add_sku_parent_id_to_categories.up.sql") }) {
		t.Fatalf("preview: status = %d, %+v", r.StatusCode, got)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "migrations", "*_add_*")); len(m) != 0 {
		t.Errorf("preview wrote %v", m)
	}

	// A ref without optional is the error add field gives, as a 400.
	r = e.post("/api/field", map[string]any{"dir": dir, "entity": "Category",
		"fields": []map[string]any{{"name": "owner", "type": "ref", "target": "Category"}}})
	if got := decodeBody[mergeResult](t, r); r.StatusCode != http.StatusBadRequest || !strings.Contains(strings.Join(got.Errors, " "), ":optional") {
		t.Errorf("required ref: status = %d, %+v", r.StatusCode, got)
	}

	r = e.post("/api/field", map[string]any{"dir": dir, "entity": "Category", "fields": fields})
	got = decodeBody[mergeResult](t, r)
	if r.StatusCode != http.StatusOK || got.Next != "go test ./..." {
		t.Fatalf("add: status = %d, %+v", r.StatusCode, got)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "migrations", "*_add_sku_parent_id_to_categories.up.sql")); len(m) != 1 {
		t.Errorf("migration not written: %v", m)
	}

	// An edit to the last field, where the next one goes: 409 with the file, nothing written.
	var domain string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Name() == "category.go" {
			domain = p
		}
		return nil
	})
	b, _ := os.ReadFile(domain)
	edited := regexp.MustCompile(`ParentID(\s+)\*int64`).ReplaceAll(b, []byte("ParentCategoryID${1}*int64"))
	if bytes.Equal(edited, b) {
		t.Fatalf("no ParentID field to edit in %s:\n%s", domain, b)
	}
	os.WriteFile(domain, edited, 0o644)
	r = e.post("/api/field", map[string]any{"dir": dir, "entity": "Category",
		"fields": []map[string]any{{"name": "barcode", "type": "string"}}})
	got = decodeBody[mergeResult](t, r)
	if r.StatusCode != http.StatusConflict || !slices.ContainsFunc(got.Conflicts, func(c string) bool { return strings.HasSuffix(c, "category.go") }) {
		t.Fatalf("conflict: status = %d, %+v", r.StatusCode, got)
	}
	if after, _ := os.ReadFile(domain); !bytes.Equal(after, edited) {
		t.Error("written despite the conflict")
	}
}

func TestUpgrade(t *testing.T) {
	e := newEnv(t)
	parent := t.TempDir()
	if r := e.post("/api/create", validReq(parent)); r.StatusCode != http.StatusOK {
		t.Fatalf("create status = %d", r.StatusCode)
	}
	dir := filepath.Join(parent, "web-api")
	docker := filepath.Join(dir, "Dockerfile")
	b, _ := os.ReadFile(docker)
	old := regexp.MustCompile(`golang:[0-9.]+-alpine`).ReplaceAll(b, []byte("golang:1.20-alpine"))
	if bytes.Equal(old, b) {
		t.Fatalf("no golang image in the Dockerfile:\n%s", b)
	}
	os.WriteFile(docker, old, 0o644)

	type result struct {
		Changes []struct{ File, Name, From, To string }
		Skipped []string
		Next    string
	}
	r := e.post("/api/upgrade/preview", map[string]any{"dir": dir})
	got := decodeBody[result](t, r)
	if r.StatusCode != http.StatusOK || len(got.Changes) != 1 || got.Changes[0].File != "Dockerfile" || got.Changes[0].From != "1.20" {
		t.Fatalf("preview: status = %d, %+v", r.StatusCode, got)
	}
	if b, _ := os.ReadFile(docker); !bytes.Equal(b, old) {
		t.Error("preview changed the Dockerfile")
	}
	r = e.post("/api/upgrade", map[string]any{"dir": dir})
	if got := decodeBody[result](t, r); r.StatusCode != http.StatusOK || len(got.Changes) != 1 {
		t.Fatalf("upgrade: status = %d, %+v", r.StatusCode, got)
	}
	if b, _ := os.ReadFile(docker); bytes.Contains(b, []byte("golang:1.20-alpine")) {
		t.Error("Dockerfile not upgraded")
	}
}

func TestExtraRemove(t *testing.T) {
	e := newEnv(t)
	parent := t.TempDir()
	if r := e.post("/api/create", validReq(parent)); r.StatusCode != http.StatusOK { // docker, docker-compose
		t.Fatalf("create status = %d", r.StatusCode)
	}
	dir := filepath.Join(parent, "web-api")
	body := map[string]any{"dir": dir, "extras": []string{"docker-compose"}}
	r := e.post("/api/extra/remove/preview", body)
	got := decodeBody[mergeResult](t, r)
	if r.StatusCode != http.StatusOK || !slices.Contains(got.Removed, "docker-compose.yml") {
		t.Fatalf("preview: status = %d, %+v", r.StatusCode, got)
	}
	if _, err := os.Stat(filepath.Join(dir, "docker-compose.yml")); err != nil {
		t.Error("preview deleted docker-compose.yml")
	}
	if r := e.post("/api/extra/remove", map[string]any{"dir": dir, "extras": []string{"docker"}}); r.StatusCode != http.StatusBadRequest {
		t.Errorf("removing docker under docker-compose: status = %d, want 400", r.StatusCode)
	}
	r = e.post("/api/extra/remove", body)
	if got := decodeBody[mergeResult](t, r); r.StatusCode != http.StatusOK || !slices.Contains(got.Removed, "docker-compose.yml") {
		t.Fatalf("remove: status = %d, %+v", r.StatusCode, got)
	}
	if _, err := os.Stat(filepath.Join(dir, "docker-compose.yml")); err == nil {
		t.Error("docker-compose.yml still there")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "project.yaml")); strings.Contains(string(b), "docker-compose") {
		t.Errorf("project.yaml still lists docker-compose:\n%s", b)
	}
}
