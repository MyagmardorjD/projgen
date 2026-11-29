package entity

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MyagmardorjD/projgen/internal/generator"
	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/versions"
)

// Fields added later, split from what the entity started with. The later
// ones bring Product's first ref (to itself) and a second ref on order_item,
// which changes how main.go constructs its service.
var (
	productFirst = []string{"name:string:required", "price:float"}
	productLater = []string{"sku:string:required", "notes:text", "unit_price:decimal", "stock:int", "weight:int64",
		"active:bool", "released_at:time", "parent:ref:Product:optional"}
	itemFirst = []string{"quantity:int", "product:ref"}
	itemLater = []string{"bundle:ref:Product:optional", "note:string"}
)

// buildWithLaterFields adds the entities, then their later fields with AddField.
func buildWithLaterFields(t *testing.T, o options.Options) string {
	t.Helper()
	dir := newProject(t, o)
	mustAdd(t, dir, "Product", productFirst)
	mustAdd(t, dir, "order_item", itemFirst)
	now := time.Date(2026, 10, 9, 13, 0, 0, 0, time.UTC)
	for _, s := range []struct {
		name   string
		fields []string
	}{{"Product", productLater}, {"order_item", itemLater}} {
		if res, err := AddField(dir, s.name, s.fields, false, now); err != nil {
			t.Fatalf("add field to %s: %v (conflicts %v, manual %v)", s.name, err, res.Conflicts, res.Manual)
		}
	}
	return dir
}

// projectFiles reads every file except migrations, which differ by design.
func projectFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "migrations/") && strings.HasSuffix(rel, ".sql") || strings.Contains(rel, "/db/migration/") {
			return nil
		}
		b, err := os.ReadFile(p)
		// Parent rows other entities' tests insert keep the columns they had;
		// the new columns' defaults fill the rest.
		var keep [][]byte
		for _, l := range bytes.SplitAfter(b, []byte("\n")) {
			if !bytes.Contains(l, []byte(`"INSERT INTO `)) {
				keep = append(keep, l)
			}
		}
		out[rel] = bytes.Join(keep, nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Adding fields later gives the same files as creating the entity with them.
func TestAddField_MatchesCreatingWithTheFields(t *testing.T) {
	all := append(combos(), javaCombos()...)
	for _, o := range all {
		name := o.Framework + "-" + o.Architecture + "-" + o.Database
		if o.Language == "java" {
			name = "java-" + javaName(o)
		}
		t.Run(name, func(t *testing.T) {
			got := projectFiles(t, buildWithLaterFields(t, o))
			fresh := newProject(t, o)
			mustAdd(t, fresh, "Product", append(slices.Clone(productFirst), productLater...))
			mustAdd(t, fresh, "order_item", append(slices.Clone(itemFirst), itemLater...))
			want := projectFiles(t, fresh)
			for p, w := range want {
				if g, ok := got[p]; !ok {
					t.Errorf("missing %s", p)
				} else if !bytes.Equal(g, w) {
					t.Errorf("%s differs:\n%s", p, firstDiff(w, g))
				}
			}
			for p := range got {
				if _, ok := want[p]; !ok {
					t.Errorf("extra file %s", p)
				}
			}
		})
	}
}

// The fields read back from the migrations are the ones the entity has.
func TestAddField_ReadsFieldsBack(t *testing.T) {
	for _, o := range []options.Options{combos()[0], combos()[1], combos()[2], javaCombos()[0], javaCombos()[2]} { // postgresql, mysql, none; java postgresql, none
		dir := buildWithLaterFields(t, o)
		p := generator.NewData(o, versions.Defaults()).P
		for _, s := range []struct {
			name string
			want []string
		}{
			{"Product", append(slices.Clone(productFirst), productLater...)},
			{"order_item", append(slices.Clone(itemFirst), itemLater...)},
		} {
			spec, err := currentSpec(dir, o.Language == "java", p, names(s.name))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range spec.Fields {
				got = append(got, f.String())
			}
			// Parse writes "product:ref" as ref to "product"; String names it.
			want := strings.Join(s.want, " ")
			want = strings.ReplaceAll(want, "product:ref", "product:ref:Product")
			if strings.Join(got, " ") != want {
				t.Errorf("%s %s:\n got  %v\n want %v", o.Database, s.name, got, want)
			}
		}
	}
}

func TestAddField_Migration(t *testing.T) {
	for _, db := range []string{"postgresql", "mysql"} {
		o := options.Options{Name: "shop", Module: "example.com/shop", Language: "go", Framework: "gin", Architecture: "clean", Database: db}
		dir := newProject(t, o)
		mustAdd(t, dir, "Product", productFirst)
		res, err := AddField(dir, "Product", []string{"sku:string:required", "notes:text", "parent:ref:Product:optional"}, false, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		var up, down string
		for _, f := range res.Created {
			b, _ := os.ReadFile(filepath.Join(dir, f))
			switch {
			case strings.HasSuffix(f, "_add_sku_notes_parent_id_to_products.up.sql"):
				up = string(b)
			case strings.HasSuffix(f, "_add_sku_notes_parent_id_to_products.down.sql"):
				down = string(b)
			}
		}
		wantUp := []string{
			"ALTER TABLE products\n    ADD COLUMN sku VARCHAR(255) NOT NULL DEFAULT '',\n",
			"    ADD COLUMN parent_id BIGINT,\n    ADD CONSTRAINT fk_products_parent_id FOREIGN KEY (parent_id) REFERENCES products (id) ON DELETE SET NULL;\n",
		}
		wantDown := "ALTER TABLE products DROP COLUMN sku, DROP COLUMN notes, DROP COLUMN parent_id;\n"
		if db == "postgresql" {
			wantUp = append(wantUp, "    ADD COLUMN notes TEXT NOT NULL DEFAULT '',\n", "CREATE INDEX idx_products_parent_id ON products (parent_id);\n")
		} else {
			wantUp = append(wantUp, "    ADD COLUMN notes TEXT NOT NULL DEFAULT (''),\n")
			wantDown = "ALTER TABLE products DROP FOREIGN KEY fk_products_parent_id, DROP COLUMN sku, DROP COLUMN notes, DROP COLUMN parent_id;\n"
		}
		for _, w := range wantUp {
			if !strings.Contains(up, w) {
				t.Errorf("%s up migration lacks %q:\n%s", db, w, up)
			}
		}
		if down != wantDown {
			t.Errorf("%s down = %q, want %q", db, down, wantDown)
		}
	}
}

// Edits elsewhere are kept; edits where the fields go are a conflict.
func TestAddField_KeepsEditsAndReportsConflicts(t *testing.T) {
	o := combos()[0] // gin, layered, postgresql
	dir := newProject(t, o)
	mustAdd(t, dir, "Product", productFirst)
	p := generator.NewData(o, versions.Defaults()).P
	service := filepath.Join(dir, p["service"].Dir, "product_service.go")
	domain := filepath.Join(dir, p["domain"].Dir, "product.go")

	b, _ := os.ReadFile(service)
	edited := bytes.Replace(b, []byte("default"+"ProductPageSize = 20"), []byte("default"+"ProductPageSize = 50"), 1)
	if bytes.Equal(edited, b) {
		t.Fatal("service has no page size to edit")
	}
	os.WriteFile(service, edited, 0o644)
	if _, err := AddField(dir, "Product", []string{"sku:string"}, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(service); !bytes.Contains(b, []byte("ProductPageSize = 50")) {
		t.Error("edit to the service was lost")
	}
	if b, _ := os.ReadFile(domain); !regexp.MustCompile(`SKU\s+string\s+` + "`" + `json:"sku"`).Match(b) {
		t.Errorf("domain lacks the new field:\n%s", b)
	}

	// Rename the struct field the next field is added after.
	b, _ = os.ReadFile(domain)
	os.WriteFile(domain, regexp.MustCompile(`SKU(\s+)string`).ReplaceAll(b, []byte("StockKeepingUnit${1}string")), 0o644)
	before, _ := os.ReadFile(domain)
	res, err := AddField(dir, "Product", []string{"barcode:string"}, false, time.Now())
	if !errors.Is(err, ErrConflict) || !slices.ContainsFunc(res.Conflicts, func(c string) bool { return strings.HasSuffix(c, "product.go") }) {
		t.Fatalf("err = %v, conflicts = %v; want a conflict in product.go", err, res.Conflicts)
	}
	if after, _ := os.ReadFile(domain); !bytes.Equal(after, before) {
		t.Error("product.go was written despite the conflict")
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "migrations", "*_add_barcode_to_products.up.sql")); len(m) != 0 {
		t.Error("migration written despite the conflict")
	}
}

func TestAddField_Rejects(t *testing.T) {
	dir := newProject(t, combos()[1])
	mustAdd(t, dir, "Product", productFirst)
	mustAdd(t, dir, "order_item", itemFirst)
	tests := []struct {
		name, entity string
		fields       []string
		want         string
	}{
		{"unknown entity", "Customer", []string{"x:int"}, "no Customer entity"},
		{"existing field", "Product", []string{"name:text"}, "twice"},
		{"required ref", "order_item", []string{"buyer:ref:Product"}, ":optional"},
		{"bad type", "Product", []string{"x:money"}, "not supported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := AddField(dir, tt.entity, tt.fields, false, time.Now()); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

// TestAddField_RealDatabase migrates real databases with the ALTER TABLE
// migrations and runs the generated repository tests (PROJGEN_TEST_POSTGRES_URL,
// PROJGEN_TEST_MYSQL_URL; each is skipped when unset).
func TestAddField_RealDatabase(t *testing.T) {
	urls := map[string]string{
		"postgresql": os.Getenv("PROJGEN_TEST_POSTGRES_URL"),
		"mysql":      os.Getenv("PROJGEN_TEST_MYSQL_URL"),
	}
	for _, db := range []string{"postgresql", "mysql"} {
		t.Run(db, func(t *testing.T) {
			if urls[db] == "" {
				t.Skipf("no URL for %s", db)
			}
			o := options.Options{Name: "shop", Module: "example.com/shop", Language: "go",
				Framework: "gin", Architecture: "clean", Database: db, Extras: []string{"migrations"}}
			dir := buildWithLaterFields(t, o)
			goRun(t, dir, nil, "mod", "tidy")
			goRun(t, dir, []string{"TEST_DATABASE_URL=" + urls[db]}, "test", "-count=1", "-run", "Repository|Migrate", "./...")
		})
	}
}
