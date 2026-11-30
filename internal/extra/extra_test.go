package extra

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/mod/modfile"

	"github.com/MyagmardorjD/projgen/internal/entity"
	"github.com/MyagmardorjD/projgen/internal/generator"
	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/versions"
)

func combos() []options.Options {
	opt := func(lang, fw, arch, db string) options.Options {
		o := options.Options{Name: "shop", Language: lang, Framework: fw, Architecture: arch, Database: db}
		o.Module = options.DefaultModule(lang, o.Name)
		return o
	}
	return []options.Options{
		opt("go", "gin", "clean", "postgresql"),
		opt("go", "echo", "layered", "mysql"),
		opt("go", "fiber", "hexagonal", "none"),
		opt("go", "nethttp", "layered", "postgresql"),
		opt("java", "spring-boot", "clean", "postgresql"),
		opt("java", "spring-boot", "hexagonal", "none"),
		gradle(opt("java", "spring-boot", "layered", "mysql")),
	}
}

func gradle(o options.Options) options.Options {
	o.Build = "gradle"
	return o
}

// needs lists the extras another extra requires.
var needs = map[string][]string{"docker-compose": {"docker"}}

// extrasFor lists the extras each combination can take, in the order
// options.Extras lists them (requirements come first).
func extrasFor(o options.Options) []string {
	var out []string
	for _, e := range options.Extras {
		n := o
		n.Extras = append(slices.Clone(needs[e.Value]), e.Value)
		if n.Validate() == nil {
			out = append(out, e.Value)
		}
	}
	return out
}

func generate(t *testing.T, o options.Options) string {
	t.Helper()
	dir := t.TempDir()
	if _, err := generator.Generate(o, versions.Defaults(), dir, generator.Flags{}); err != nil {
		t.Fatal(err)
	}
	return dir
}

var stampRe = regexp.MustCompile(`\d{14}_`)

// tree reads every file, with migration timestamps removed from names
// (each generation names the first migration after its own time).
func tree(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		b, err := os.ReadFile(p)
		out[stampRe.ReplaceAllString(filepath.ToSlash(rel), "")] = b
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// sameModules reports whether two go.mod files require the same modules.
func sameModules(t *testing.T, a, b []byte) bool {
	t.Helper()
	mods := func(src []byte) []string {
		f, err := modfile.Parse("go.mod", src, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range f.Require {
			out = append(out, r.Mod.String())
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(mods(a), mods(b))
}

// assertSameAsFresh checks that dir matches a project generated with o.
func assertSameAsFresh(t *testing.T, dir string, o options.Options) {
	t.Helper()
	got, want := tree(t, dir), tree(t, generate(t, o))
	for p, w := range want {
		g, ok := got[p]
		switch {
		case !ok:
			t.Errorf("missing %s", p)
		case p == "go.mod":
			if !sameModules(t, g, w) {
				t.Errorf("go.mod requires differ:\n%s\nwant\n%s", g, w)
			}
		case p == "project.yaml":
			// Extras keep the order they were added in.
		case !bytes.Equal(g, w):
			t.Errorf("%s differs from a fresh project:\n%s", p, diffLine(w, g))
		}
	}
	for p := range got {
		if _, ok := want[p]; !ok {
			t.Errorf("extra file %s", p)
		}
	}
}

func diffLine(want, got []byte) string {
	w, g := strings.Split(string(want), "\n"), strings.Split(string(got), "\n")
	for i := range max(len(w), len(g)) {
		if i >= len(w) || i >= len(g) || w[i] != g[i] {
			var wl, gl string
			if i < len(w) {
				wl = w[i]
			}
			if i < len(g) {
				gl = g[i]
			}
			return "line " + strconv.Itoa(i+1) + ":\n  want: " + wl + "\n  got:  " + gl
		}
	}
	return "same lines"
}

// Adding an extra to a fresh project gives exactly what generating the
// project with that extra gives.
func TestAdd_EachExtraMatchesAFreshProject(t *testing.T) {
	for _, o := range combos() {
		for _, e := range extrasFor(o) {
			t.Run(o.Language+"-"+o.Framework+"-"+o.Architecture+"-"+o.Database+"/"+e, func(t *testing.T) {
				before := o
				before.Extras = needs[e]
				dir := generate(t, before)
				res, err := Add(dir, []string{e}, versions.Defaults(), false)
				if err != nil {
					t.Fatalf("%v (conflicts %v)", err, res.Conflicts)
				}
				want := o
				want.Extras = append(slices.Clone(needs[e]), e)
				assertSameAsFresh(t, dir, want)
			})
		}
	}
}

// Extras added one after another add up to all of them at once.
func TestAdd_OneAfterAnother(t *testing.T) {
	for _, o := range combos() {
		t.Run(o.Language+"-"+o.Framework+"-"+o.Architecture+"-"+o.Database, func(t *testing.T) {
			dir := generate(t, o)
			all := extrasFor(o)
			for _, e := range all {
				if res, err := Add(dir, []string{e}, versions.Defaults(), false); err != nil {
					t.Fatalf("add %s: %v (conflicts %v)", e, err, res.Conflicts)
				}
			}
			want := o
			want.Extras = all
			assertSameAsFresh(t, dir, want)
		})
	}
}

// Entities and edits elsewhere in a file survive the merge.
func TestAdd_KeepsEntitiesAndEdits(t *testing.T) {
	for _, o := range []options.Options{combos()[0], combos()[4]} {
		t.Run(o.Language, func(t *testing.T) {
			dir := generate(t, o)
			spec, err := entity.Parse("Product", []string{"name:string:required", "price:decimal"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entity.Add(dir, spec, false, time.Now()); err != nil {
				t.Fatal(err)
			}
			readme := filepath.Join(dir, "README.md")
			b, _ := os.ReadFile(readme)
			os.WriteFile(readme, append([]byte("# Our shop\n\nTeam notes.\n\n"), b...), 0o644)

			res, err := Add(dir, []string{"auth", "redis", "docker", "docker-compose"}, versions.Defaults(), false)
			if err != nil {
				t.Fatalf("%v (conflicts %v)", err, res.Conflicts)
			}
			if b, _ := os.ReadFile(readme); !bytes.HasPrefix(b, []byte("# Our shop\n\nTeam notes.")) {
				t.Error("README edit lost")
			}
			wiring := "cmd/server/main.go"
			mark := "NewProductService"
			if o.Language == "java" {
				wiring, mark = "pom.xml", "spring-boot-starter-security" // Spring needs no wiring; check the extra landed
			}
			if b, _ := os.ReadFile(filepath.Join(dir, wiring)); !bytes.Contains(b, []byte(mark)) {
				t.Errorf("%s lost %s", wiring, mark)
			}
			if !slices.Contains(res.Modified, "README.md") {
				t.Errorf("modified = %v, want README.md among them", res.Modified)
			}
		})
	}
}

// entities are added in the entity tests' style: a parent and a child.
var entities = [][]string{{"Customer", "name:string:required", "parent:ref:Customer:optional"}, {"Order", "total:decimal", "customer:ref"}}

func addEntities(t *testing.T, dir string) {
	t.Helper()
	for _, s := range entities {
		spec, err := entity.Parse(s[0], s[1:])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entity.Add(dir, spec, false, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
}

// Adding every extra to a project with entities gives the same files as
// generating the project with the extras and then adding the entities:
// the entities' wiring and the extras' code end up in the same places.
func TestAdd_WithEntitiesMatchesFresh(t *testing.T) {
	for _, o := range combos() {
		t.Run(o.Language+"-"+o.Framework+"-"+o.Architecture+"-"+o.Database, func(t *testing.T) {
			dir := generate(t, o)
			addEntities(t, dir)
			all := extrasFor(o)
			if res, err := Add(dir, all, versions.Defaults(), false); err != nil {
				t.Fatalf("%v (conflicts %v)", err, res.Conflicts)
			}
			want := o
			want.Extras = all
			fresh := generate(t, want)
			addEntities(t, fresh)

			got, exp := tree(t, dir), tree(t, fresh)
			for p, w := range exp {
				g, ok := got[p]
				switch {
				case !ok:
					t.Errorf("missing %s", p)
				case p == "go.mod":
					if !sameModules(t, g, w) {
						t.Errorf("go.mod requires differ:\n%s\nwant\n%s", g, w)
					}
				case p == "project.yaml":
				case !bytes.Equal(g, w):
					t.Errorf("%s differs:\n%s", p, diffLine(w, g))
				}
			}
		})
	}
}

// An edit on the lines the extra changes is a conflict: nothing is
// written, and --force writes conflict markers.
func TestAdd_Conflict(t *testing.T) {
	o := combos()[0]
	dir := generate(t, o)
	before, err := Add(generate(t, o), []string{"redis"}, versions.Defaults(), false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(before.Modified, ".env.example") {
		t.Fatalf("redis does not change .env.example any more (modified %v); pick another file for this test", before.Modified)
	}
	env := filepath.Join(dir, ".env.example")
	b, _ := os.ReadFile(env)
	edited := bytes.ReplaceAll(b, []byte("\n"), []byte(" # ours\n"))
	os.WriteFile(env, edited, 0o644)

	res, err := Add(dir, []string{"redis"}, versions.Defaults(), false)
	if !errors.Is(err, ErrConflict) || !slices.Contains(res.Conflicts, ".env.example") {
		t.Fatalf("err = %v, conflicts = %v; want a conflict in .env.example", err, res.Conflicts)
	}
	if b, _ := os.ReadFile(env); !bytes.Equal(b, edited) {
		t.Error(".env.example was written despite the conflict")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "project.yaml")); bytes.Contains(b, []byte("redis")) {
		t.Error("project.yaml was updated despite the conflict")
	}

	if _, err := Add(dir, []string{"redis"}, versions.Defaults(), true); !errors.Is(err, ErrConflict) {
		t.Fatalf("force: err = %v, want ErrConflict reported", err)
	}
	if b, _ := os.ReadFile(env); !bytes.Contains(b, []byte("<<<<<<< project")) || !bytes.Contains(b, []byte(">>>>>>> projgen")) {
		t.Errorf("force: want conflict markers in .env.example:\n%s", b)
	}
}

// Files checked out with Windows line endings merge without conflicts.
func TestAdd_CRLF(t *testing.T) {
	o := combos()[0]
	dir := generate(t, o)
	filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() && filepath.Base(p) != "go.mod" {
			b, _ := os.ReadFile(p)
			os.WriteFile(p, bytes.ReplaceAll(b, []byte("\n"), []byte("\r\n")), 0o644)
		}
		return err
	})
	res, err := Add(dir, []string{"auth"}, versions.Defaults(), false)
	if err != nil {
		t.Fatalf("%v (conflicts %v)", err, res.Conflicts)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "cmd", "server", "main.go"))
	if !bytes.Contains(b, []byte("auth.")) || bytes.Contains(bytes.ReplaceAll(b, []byte("\r\n"), nil), []byte("\n")) {
		t.Error("main.go: want the auth wiring with CRLF line endings throughout")
	}
}

func TestAdd_Rejects(t *testing.T) {
	goDir := generate(t, options.Options{Name: "shop", Module: "example.com/shop", Language: "go", Framework: "gin",
		Architecture: "clean", Database: "postgresql", Extras: []string{"docker"}})
	javaDir := generate(t, combos()[4])
	tests := []struct {
		name, dir string
		extras    []string
		want      string
	}{
		{"unknown", goDir, []string{"kafka"}, "unknown extra"},
		{"already there", goDir, []string{"docker"}, "already has docker"},
		{"go only", javaDir, []string{"qpay"}, "qpay"},
		{"none", goDir, nil, "at least one"},
		{"not a project", t.TempDir(), []string{"docker"}, "not a projgen project"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Add(tt.dir, tt.extras, versions.Defaults(), false); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

// TestAdd_BuildAndTest adds every extra to a project with entities and runs
// its tests. Needs network; runs only with PROJGEN_E2E=1.
func TestAdd_BuildAndTest(t *testing.T) {
	if os.Getenv("PROJGEN_E2E") != "1" {
		t.Skip("set PROJGEN_E2E=1 to build and test projects with extras added")
	}
	for _, o := range combos()[:4] {
		t.Run(o.Framework+"-"+o.Architecture+"-"+o.Database, func(t *testing.T) {
			dir := generate(t, o)
			for _, s := range [][]string{{"Customer", "name:string:required"}, {"Order", "total:decimal", "customer:ref"}} {
				spec, err := entity.Parse(s[0], s[1:])
				if err != nil {
					t.Fatal(err)
				}
				if _, err := entity.Add(dir, spec, false, time.Now()); err != nil {
					t.Fatal(err)
				}
				time.Sleep(time.Second) // distinct migration timestamps
			}
			if res, err := Add(dir, extrasFor(o), versions.Defaults(), false); err != nil {
				t.Fatalf("%v (conflicts %v)", err, res.Conflicts)
			}
			for _, args := range [][]string{{"mod", "tidy"}, {"vet", "./..."}, {"test", "./..."}} {
				cmd := exec.Command("go", args...)
				cmd.Dir = dir
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
				}
			}
		})
	}
}

// assertRemovedMatches checks that dir matches a fresh project generated
// with o (plus entities when withEntities), except that go.mod may still
// require modules only the removed extras used: go mod tidy drops them.
func assertRemovedMatches(t *testing.T, dir string, o options.Options, withEntities bool) {
	t.Helper()
	fresh := generate(t, o)
	if withEntities {
		addEntities(t, fresh)
	}
	got, want := tree(t, dir), tree(t, fresh)
	for p, w := range want {
		g, ok := got[p]
		switch {
		case !ok:
			t.Errorf("missing %s", p)
		case p == "go.mod":
			gm, _ := modfile.Parse("go.mod", g, nil)
			wm, _ := modfile.Parse("go.mod", w, nil)
			for _, r := range wm.Require {
				if !slices.ContainsFunc(gm.Require, func(x *modfile.Require) bool { return x.Mod == r.Mod }) {
					t.Errorf("go.mod lost %s", r.Mod)
				}
			}
		case p == "project.yaml":
		case !bytes.Equal(g, w):
			t.Errorf("%s differs from a fresh project:\n%s", p, diffLine(w, g))
		}
	}
	for p := range got {
		if _, ok := want[p]; !ok {
			t.Errorf("file %s left behind", p)
		}
	}
}

// Removing an extra from a project with every extra gives what generating
// the project without it gives.
func TestRemove_EachExtraMatchesAFreshProject(t *testing.T) {
	for _, o := range combos() {
		all := extrasFor(o)
		for _, e := range all {
			names := []string{e}
			if e == "docker" {
				names = []string{"docker-compose", "docker"} // compose builds the Dockerfile
			}
			t.Run(o.Language+"-"+o.Framework+"-"+o.Architecture+"-"+o.Database+o.Build+"/"+e, func(t *testing.T) {
				with := o
				with.Extras = all
				dir := generate(t, with)
				res, err := Remove(dir, names, versions.Defaults(), false)
				if err != nil {
					t.Fatalf("%v (conflicts %v)", err, res.Conflicts)
				}
				want := o
				want.Extras = slices.DeleteFunc(slices.Clone(all), func(x string) bool { return slices.Contains(names, x) })
				assertRemovedMatches(t, dir, want, false)
			})
		}
	}
}

// Removing every extra from a project with entities gives the project
// generated without extras, with the same entities.
func TestRemove_WithEntitiesMatchesFresh(t *testing.T) {
	for _, o := range combos() {
		t.Run(o.Language+"-"+o.Framework+"-"+o.Architecture+"-"+o.Database+o.Build, func(t *testing.T) {
			with := o
			with.Extras = extrasFor(o)
			dir := generate(t, with)
			addEntities(t, dir)
			res, err := Remove(dir, with.Extras, versions.Defaults(), false)
			if err != nil {
				t.Fatalf("%v (conflicts %v)", err, res.Conflicts)
			}
			assertRemovedMatches(t, dir, o, true)
		})
	}
}

// TestRemove_BuildAndTest removes extras from projects with every extra and
// entities, and builds and tests them: every extra from the Go projects,
// and migrations, auth and redis from the Java ones (Maven and Gradle),
// whose repository tests then set up their tables without Flyway. Go needs
// PROJGEN_E2E=1, Java PROJGEN_E2E_JAVA=1 and a JDK for the Java LTS.
func TestRemove_BuildAndTest(t *testing.T) {
	for _, o := range combos() {
		java := o.Language == "java"
		if java && os.Getenv("PROJGEN_E2E_JAVA") != "1" || !java && os.Getenv("PROJGEN_E2E") != "1" {
			continue
		}
		t.Run(o.Language+"-"+o.Framework+"-"+o.Architecture+"-"+o.Database+o.Build, func(t *testing.T) {
			with := o
			with.Extras = extrasFor(o)
			dir := generate(t, with)
			addEntities(t, dir)
			remove := with.Extras
			if java {
				remove = []string{"migrations", "auth", "redis"}
				if o.Database == "none" {
					remove = remove[1:]
				}
			}
			if res, err := Remove(dir, remove, versions.Defaults(), false); err != nil {
				t.Fatalf("%v (conflicts %v)", err, res.Conflicts)
			}
			var cmds [][]string
			switch {
			case o.Gradle():
				cmds = [][]string{{"./gradlew", "build"}}
			case java:
				cmds = [][]string{{"./mvnw", "-B", "-q", "verify"}}
			default:
				cmds = [][]string{{"go", "mod", "tidy"}, {"go", "vet", "./..."}, {"go", "test", "./..."}}
			}
			for _, c := range cmds {
				cmd := exec.Command(c[0], c[1:]...)
				cmd.Dir = dir
				if out, err := cmd.CombinedOutput(); err != nil {
					if len(out) > 6000 {
						out = out[len(out)-6000:]
					}
					t.Fatalf("%s: %v\n%s", strings.Join(c, " "), err, out)
				}
			}
		})
	}
}
