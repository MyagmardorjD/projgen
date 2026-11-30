package entity

import (
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MyagmardorjD/projgen/internal/generator"
	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/versions"
)

var update = flag.Bool("update", false, "rewrite testdata/golden from the current templates")

// goldenCases generate a project, add the shared test entities and snapshot
// every file. Together they cover each framework, architecture and
// database, both languages and every extra.
var goldenCases = []struct {
	name string
	opt  options.Options
}{
	{"go-gin-clean-postgresql", options.Options{Language: "go", Framework: "gin", Architecture: "clean", Database: "postgresql",
		Extras: []string{"docker", "docker-compose", "github-actions", "gitlab-ci", "swagger", "migrations", "auth", "observability", "redis", "sonarqube"}}},
	{"go-echo-layered-postgresql", options.Options{Language: "go", Framework: "echo", Architecture: "layered", Database: "postgresql"}},
	{"go-nethttp-hexagonal-mysql", options.Options{Language: "go", Framework: "nethttp", Architecture: "hexagonal", Database: "mysql",
		Extras: []string{"migrations", "tp-logger", "qpay", "bonum", "golomt"}}},
	{"go-fiber-layered-none", options.Options{Language: "go", Framework: "fiber", Architecture: "layered", Database: "none"}},
	{"java-clean-postgresql", options.Options{Language: "java", Framework: "spring-boot", Architecture: "clean", Database: "postgresql",
		Extras: []string{"docker", "docker-compose", "github-actions", "gitlab-ci", "swagger", "migrations", "auth", "observability", "redis", "sonarqube"}}},
	{"java-hexagonal-mysql", options.Options{Language: "java", Framework: "spring-boot", Architecture: "hexagonal", Database: "mysql"}},
	{"java-gradle-layered-mysql", options.Options{Language: "java", Framework: "spring-boot", Architecture: "layered", Database: "mysql", Build: "gradle",
		Extras: []string{"docker", "github-actions", "gitlab-ci", "swagger", "migrations", "sonarqube"}}},
}

// goldenExt is added to every snapshot, so that git does not apply a
// generated .gitignore or .gitattributes, and tools do not pick up go.mod,
// pom.xml or Go files under testdata.
const goldenExt = ".golden"

// Static files copied byte for byte; snapshotting them adds nothing.
var goldenSkip = []string{"mvnw", "mvnw.cmd", "gradlew", "gradlew.bat", "gradle/wrapper/gradle-wrapper.jar"}

// pinnedVersions replaces every version with a placeholder, so snapshots
// change only when templates do, not when the defaults are bumped.
func pinnedVersions() versions.Versions {
	v := versions.Defaults()
	pin := func(m map[string]string, val string) map[string]string {
		out := map[string]string{}
		for k := range m {
			out[k] = val
		}
		return out
	}
	return versions.Versions{
		Go:      "1.99",
		Modules: pin(v.Modules, "v0.0.0-golden"),
		Images:  pin(v.Images, "golden"),
		Actions: pin(v.Actions, "v0"),
		Java:    pin(v.Java, "0-golden"),
	}
}

// TestGolden compares generated projects with testdata/golden. After an
// intended template change, review the diff of:
//
//	go test ./internal/entity -run Golden -update
func TestGolden(t *testing.T) {
	for _, c := range goldenCases {
		t.Run(c.name, func(t *testing.T) {
			o := c.opt
			o.Name = "shop"
			o.Module = options.DefaultModule(o.Language, o.Name)
			dir := t.TempDir()
			if _, err := generator.Generate(o, pinnedVersions(), dir, generator.Flags{}); err != nil {
				t.Fatal(err)
			}
			mustAdd(t, dir, "Product", testFields)
			mustAdd(t, dir, "order_item", itemFields)

			got := normalizeStamps(readTree(t, dir))
			goldenDir := filepath.Join("testdata", "golden", c.name)
			if *update {
				if err := os.RemoveAll(goldenDir); err != nil {
					t.Fatal(err)
				}
				for p, b := range got {
					full := filepath.Join(goldenDir, filepath.FromSlash(p)+goldenExt)
					if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(full, b, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				return
			}
			want := map[string][]byte{}
			for p, b := range readTree(t, goldenDir) {
				want[strings.TrimSuffix(p, goldenExt)] = b
			}
			for _, p := range slices.Sorted(maps.Keys(got)) {
				w, ok := want[p]
				switch {
				case !ok:
					t.Errorf("new file %s", p)
				case !bytes.Equal(got[p], w):
					t.Errorf("%s differs from the golden copy:\n%s", p, firstDiff(w, got[p]))
				}
			}
			for _, p := range slices.Sorted(maps.Keys(want)) {
				if _, ok := got[p]; !ok {
					t.Errorf("file %s is no longer generated", p)
				}
			}
			if t.Failed() {
				t.Log("if the change is intended: go test ./internal/entity -run Golden -update, then review the diff")
			}
		})
	}
}

// stampRe matches the time a migration is named after: Go
// 20261009120000_create_products.up.sql, Java V20261009120000__create_products.sql.
var stampRe = regexp.MustCompile(`(?:^|/)V?(\d{14})_`)

// normalizeStamps numbers migration timestamps in order (00000000000001, ...),
// in names and contents, because the first one is the time of generation.
func normalizeStamps(files map[string][]byte) map[string][]byte {
	var stamps []string
	for p := range files {
		if m := stampRe.FindStringSubmatch(p); m != nil && !slices.Contains(stamps, m[1]) {
			stamps = append(stamps, m[1])
		}
	}
	slices.Sort(stamps)
	var pairs []string
	for i, st := range stamps {
		pairs = append(pairs, st, fmt.Sprintf("%014d", i+1))
	}
	r := strings.NewReplacer(pairs...)
	out := map[string][]byte{}
	for p, b := range files {
		out[r.Replace(p)] = []byte(r.Replace(string(b)))
	}
	return out
}

// readTree returns every file under dir by slash-separated relative path.
func readTree(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if slices.Contains(goldenSkip, rel) {
			return nil
		}
		b, err := os.ReadFile(p)
		out[rel] = b
		return err
	})
	if err != nil && !os.IsNotExist(err) { // no golden copy yet: every file is new
		t.Fatal(err)
	}
	return out
}

// firstDiff shows the first differing line with its number.
func firstDiff(want, got []byte) string {
	w := strings.Split(string(want), "\n")
	g := strings.Split(string(got), "\n")
	for i := 0; i < max(len(w), len(g)); i++ {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl != gl || i >= len(w) || i >= len(g) { // a missing line counts as a difference
			return "  line " + strconv.Itoa(i+1) + ":\n    want: " + wl + "\n    got:  " + gl
		}
	}
	return "  (same lines, different bytes)"
}
