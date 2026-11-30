package upgrade

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MyagmardorjD/projgen/internal/generator"
	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/versions"
)

// older returns versions below every default, in the same shapes.
func older() versions.Versions {
	v := versions.Defaults()
	low := func(m map[string]string, val func(k, cur string) string) map[string]string {
		out := map[string]string{}
		for k, cur := range m {
			out[k] = val(k, cur)
		}
		return out
	}
	return versions.Versions{
		Go:      "1.20",
		Modules: low(v.Modules, func(string, string) string { return "v0.0.1" }),
		Images: low(v.Images, func(k, cur string) string {
			if strings.HasSuffix(cur, "-alpine") {
				return "1-alpine"
			}
			return "1"
		}),
		Actions: low(v.Actions, func(string, string) string { return "v1" }),
		Java: low(v.Java, func(k, cur string) string {
			if k == versions.JavaLTS {
				return "17"
			}
			return strings.Repeat("0.", strings.Count(cur, "."))[0:] + "1"
		}),
	}
}

func cases() []options.Options {
	all := []string{"docker", "docker-compose", "github-actions", "gitlab-ci", "swagger", "migrations", "auth", "observability", "redis", "sonarqube"}
	var out []options.Options
	for _, fw := range []string{"gin", "echo", "fiber", "nethttp"} {
		for _, arch := range []string{"layered", "clean", "hexagonal"} {
			out = append(out, options.Options{Name: "shop", Module: "example.com/shop", Language: "go", Framework: fw,
				Architecture: arch, Database: map[string]string{"layered": "postgresql", "clean": "mysql", "hexagonal": "postgresql"}[arch],
				Extras: append(slices.Clone(all), "tp-logger", "qpay", "bonum", "golomt")})
		}
	}
	for _, build := range []string{"", "gradle"} {
		out = append(out, options.Options{Name: "shop", Module: "com.example.shop", Language: "java", Framework: "spring-boot",
			Architecture: "clean", Database: "postgresql", Build: build, Extras: all})
	}
	return out
}

func generate(t *testing.T, o options.Options, v versions.Versions) string {
	t.Helper()
	dir := t.TempDir()
	if _, err := generator.Generate(o, v, dir, generator.Flags{}); err != nil {
		t.Fatal(err)
	}
	return dir
}

// files reads every file but migrations, whose names carry the time.
func files(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "migrations/") {
			return nil
		}
		out[rel], _ = os.ReadFile(p)
		return nil
	})
	return out
}

// Upgrading a project made with older versions gives the files a new
// project gets, and a second upgrade changes nothing.
func TestUpgrade_MatchesNewProject(t *testing.T) {
	old, cur := older(), versions.Defaults()
	for _, o := range cases() {
		name := o.Language + "-" + o.Framework + "-" + o.Architecture + "-" + o.Database + "-" + o.Build
		t.Run(name, func(t *testing.T) {
			dir := generate(t, o, old)
			res, err := Upgrade(dir, cur, true)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Changes) == 0 {
				t.Fatal("nothing upgraded")
			}
			if len(res.Skipped) != 0 {
				t.Errorf("skipped in an unchanged project: %v", res.Skipped)
			}
			got, want := files(t, dir), files(t, generate(t, o, cur))
			for _, p := range slices.Sorted(maps.Keys(want)) {
				if !bytes.Equal(got[p], want[p]) {
					t.Errorf("%s differs from a new project:\n%s", p, diff(want[p], got[p]))
				}
			}
			again, err := Upgrade(dir, cur, true)
			if err != nil || len(again.Changes) != 0 {
				t.Errorf("second upgrade: %v, %v", again.Changes, err)
			}
			if down, _ := Upgrade(dir, old, true); len(down.Changes) != 0 {
				t.Errorf("upgrade to older versions changed %v", down.Changes)
			}
		})
	}
}

func diff(want, got []byte) string {
	w, g := strings.Split(string(want), "\n"), strings.Split(string(got), "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		var a, b string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			b = g[i]
		}
		if a != b {
			return "  want: " + a + "\n  got:  " + b
		}
	}
	return ""
}

// Only version lines change: the project's own version stays, edits stay,
// and a version line the developer changed is reported, not touched.
func TestUpgrade_KeepsEdits(t *testing.T) {
	o := cases()[len(cases())-2] // java, maven
	dir := generate(t, o, older())
	pom := filepath.Join(dir, "pom.xml")
	b, _ := os.ReadFile(pom)
	b = bytes.Replace(b, []byte("<dependencies>"), []byte("<dependencies>\n        <!-- ours -->"), 1)
	os.WriteFile(pom, b, 0o644)
	docker := filepath.Join(dir, "Dockerfile")
	d, _ := os.ReadFile(docker)
	d = bytes.Replace(d, []byte("FROM eclipse-temurin:17-jre"), []byte("FROM gcr.io/distroless/java17"), 1)
	os.WriteFile(docker, d, 0o644)

	res, err := Upgrade(dir, versions.Defaults(), true)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(pom)
	for _, w := range []string{"<!-- ours -->", "<version>0.1.0</version>", "<version>" + versions.Defaults().Java[versions.JavaSpringBoot] + "</version>"} {
		if !bytes.Contains(b, []byte(w)) {
			t.Errorf("pom.xml lacks %q", w)
		}
	}
	if d, _ := os.ReadFile(docker); !bytes.Contains(d, []byte("FROM gcr.io/distroless/java17")) ||
		!bytes.Contains(d, []byte("FROM eclipse-temurin:"+versions.Defaults().Java[versions.JavaLTS]+"-jdk AS build")) {
		t.Errorf("Dockerfile:\n%s", d)
	}
	if !slices.ContainsFunc(res.Skipped, func(s string) bool { return strings.HasPrefix(s, "Dockerfile: FROM eclipse-temurin:…-jre") }) {
		t.Errorf("skipped = %v, want the changed FROM line", res.Skipped)
	}
}

func TestUpgrade_DryRunWritesNothing(t *testing.T) {
	dir := generate(t, cases()[0], older())
	before := files(t, dir)
	res, err := Upgrade(dir, versions.Defaults(), false)
	if err != nil || len(res.Changes) == 0 {
		t.Fatalf("changes = %v, err = %v", res.Changes, err)
	}
	after := files(t, dir)
	for p := range before {
		if !bytes.Equal(before[p], after[p]) {
			t.Errorf("dry run changed %s", p)
		}
	}
}

func TestUpgrade_CRLFKept(t *testing.T) {
	dir := generate(t, cases()[0], older())
	p := filepath.Join(dir, "Dockerfile")
	b, _ := os.ReadFile(p)
	os.WriteFile(p, bytes.ReplaceAll(b, []byte("\n"), []byte("\r\n")), 0o644)
	if _, err := Upgrade(dir, versions.Defaults(), true); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	if bytes.Count(b, []byte("\r\n")) != bytes.Count(b, []byte("\n")) || !bytes.Contains(b, []byte(versions.Defaults().Go)) {
		t.Errorf("Dockerfile lost CRLF or was not upgraded:\n%q", b)
	}
}

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"v1.10.2", "v1.11.0", -1}, {"v1.11.0", "v1.10.2", 1}, {"18-alpine", "19-alpine", -1}, {"v6", "v7", -1},
		{"1.27", "1.27", 0}, {"7.5.0.6605", "7.6.0.18749", -1}, {"4.1.0", "4.1.0-RC1", 0}, {"latest", "1.2", 0},
	} {
		if got := compare(c.a, c.b); got != c.want {
			t.Errorf("compare(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// TestUpgrade_BuildAndTest upgrades a project made with real older versions
// and builds and tests it. Needs network; runs only with PROJGEN_E2E=1.
func TestUpgrade_BuildAndTest(t *testing.T) {
	if os.Getenv("PROJGEN_E2E") != "1" {
		t.Skip("set PROJGEN_E2E=1 to build an upgraded project")
	}
	cur := versions.Defaults()
	old := versions.Merge(cur, versions.Versions{
		Go:      "1.25",
		Modules: map[string]string{versions.Gin: "v1.10.0", versions.Pgx: "v5.6.0"},
		Images:  map[string]string{"postgres": "16-alpine"},
		Actions: map[string]string{"actions/checkout": "v4"},
	})
	o := options.Options{Name: "shop", Module: "example.com/shop", Language: "go", Framework: "gin",
		Architecture: "clean", Database: "postgresql", Extras: []string{"docker", "docker-compose", "github-actions", "migrations"}}
	dir := generate(t, o, old)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %v: %v\n%s", args, err, out)
		}
	}
	run("mod", "tidy")

	res, err := Upgrade(dir, cur, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("changes: %v", res.Changes)
	for _, want := range []string{"go " + cur.Go, versions.Gin + " " + cur.Modules[versions.Gin], versions.Pgx + " " + cur.Modules[versions.Pgx]} {
		if b, _ := os.ReadFile(filepath.Join(dir, "go.mod")); !strings.Contains(string(b), want) {
			t.Errorf("go.mod lacks %q:\n%s", want, b)
		}
	}
	run("mod", "tidy")
	run("vet", "./...")
	run("test", "./...")
}

// TestUpgradeJava_BuildAndTest upgrades Maven and Gradle projects made with
// older Spring Boot and Gradle releases, then builds and tests them. Needs a
// JDK for the Java LTS and network; runs only with PROJGEN_E2E_JAVA=1.
func TestUpgradeJava_BuildAndTest(t *testing.T) {
	if os.Getenv("PROJGEN_E2E_JAVA") != "1" {
		t.Skip("set PROJGEN_E2E_JAVA=1 to build upgraded Java projects")
	}
	cur := versions.Defaults()
	old := versions.Merge(cur, versions.Versions{Java: map[string]string{versions.JavaSpringBoot: "4.1.0", versions.JavaGradle: "9.1.0"}})
	for _, build := range []string{"", "gradle"} {
		t.Run("build="+build, func(t *testing.T) {
			o := options.Options{Name: "shop", Module: "com.example.shop", Language: "java", Framework: "spring-boot",
				Architecture: "clean", Database: "none", Build: build, Extras: []string{"docker", "github-actions", "swagger"}}
			dir := generate(t, o, old)
			res, err := Upgrade(dir, cur, true)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("changes: %v", res.Changes)
			if !slices.ContainsFunc(res.Changes, func(c Change) bool { return c.Name == "spring-boot" && c.To == cur.Java[versions.JavaSpringBoot] }) {
				t.Errorf("spring-boot not upgraded: %v", res.Changes)
			}
			bin, args := "./mvnw", []string{"-B", "-q", "verify"}
			if build == "gradle" {
				bin, args = "./gradlew", []string{"build"}
			}
			cmd := exec.Command(bin, args...)
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				if len(out) > 6000 {
					out = out[len(out)-6000:]
				}
				t.Fatalf("%s: %v\n%s", bin, err, out)
			}
		})
	}
}
