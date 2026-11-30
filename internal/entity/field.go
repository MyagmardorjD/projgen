package entity

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/MyagmardorjD/projgen/internal/generator"
	"github.com/MyagmardorjD/projgen/internal/merge"
	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/versions"
)

// ErrConflict is returned by AddField when the project changed an entity
// file in the same place the new fields do. Nothing is written unless force is set.
var ErrConflict = errors.New("the new fields conflict with changes in the project")

// AddField adds fields to an entity the project already has: an ALTER
// TABLE migration, and the fields in every file of the entity.
//
// The entity's current fields are read from its migrations. Its files are
// rendered with those fields and with the new ones, and the difference is
// merged into the files on disk (package merge), so edits are kept. With
// force, conflicting files are written with conflict markers.
func AddField(dir, name string, args []string, force bool, now time.Time) (Result, error) {
	return addField(dir, name, args, force, now, true)
}

// PreviewField reports what AddField would create and change, and the
// files that would conflict, without writing anything.
func PreviewField(dir, name string, args []string, now time.Time) (Result, error) {
	return addField(dir, name, args, false, now, false)
}

func addField(dir, name string, args []string, force bool, now time.Time, write bool) (Result, error) {
	var res Result
	o, err := readProject(dir)
	if err != nil {
		return res, err
	}
	res.Java, res.AutoMigrate, res.Build = o.Language == "java", o.HasExtra("migrations"), generator.JavaBuild(o)
	e := names(name)
	old, err := currentSpec(dir, o.Language == "java", generator.NewData(o, versions.Defaults()).P, e)
	if err != nil {
		return res, err
	}
	added, err := Parse(e.Name, args)
	if err != nil {
		return res, err
	}
	for _, f := range added.Fields {
		if f.Type == "ref" && !f.Optional {
			return res, fmt.Errorf("field %q: existing %s rows would have nothing to refer to; add it as %s:ref:%s:optional",
				f.Name, e.Table, f.Name, f.Ref)
		}
	}
	// Parse again as a whole, to catch a name the entity already has.
	var all []string
	for _, f := range append(slices.Clone(old.Fields), added.Fields...) {
		all = append(all, f.String())
	}
	spec, err := Parse(e.Name, all)
	if err != nil {
		return res, err
	}

	base, _, err := renderEntity(dir, o, old)
	if err != nil {
		return res, fmt.Errorf("render %s as it is: %w", e.Name, err)
	}
	next, d, err := renderEntity(dir, o, spec)
	if err != nil {
		return res, err
	}

	writes := map[string][]byte{}
	for _, p := range slices.Sorted(maps.Keys(next)) {
		b, inBase := base[p]
		n := next[p]
		cur, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		onDisk := err == nil
		switch {
		case !inBase && !onDisk:
			writes[p] = n
			res.Created = append(res.Created, p)
		case !inBase:
			if !merge.SameText(cur, n) {
				res.Conflicts = append(res.Conflicts, p+": the project already has this file")
			}
		case bytes.Equal(b, n), !onDisk, merge.SameText(cur, n):
			// Unchanged by the fields, deleted from the project, or already done.
		default:
			merged, clean, err := merge.Files(p, cur, b, n)
			if err != nil {
				return res, fmt.Errorf("%s: %w", p, err)
			}
			if !clean {
				res.Conflicts = append(res.Conflicts, p)
				if !force {
					continue
				}
			}
			writes[p] = merged
			res.Modified = append(res.Modified, p)
		}
	}

	// A new ref to another entity adds a lookup to the service's constructor.
	if !d.Java {
		oldLine, newLine := wireLine(newData(o, old)), wireLine(d)
		if oldLine != newLine {
			mainPath := "cmd/server/main.go"
			src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(mainPath)))
			if err == nil && bytes.Count(src, []byte(oldLine)) == 1 {
				writes[mainPath] = bytes.Replace(src, []byte(oldLine), []byte(newLine), 1)
				res.Modified = append(res.Modified, mainPath)
			} else {
				res.Manual = append(res.Manual, fmt.Sprintf("%s: construct the service as\n    %s", mainPath, newLine))
			}
		}
	}

	if d.HasDB && !d.Java {
		// Repository tests from before projgen add field reset the database
		// with every .down.sql, including the ALTER TABLE ones.
		tests, _ := filepath.Glob(filepath.Join(dir, filepath.FromSlash(d.P["db"].Dir), "*_repository_test.go"))
		for _, f := range tests {
			if b, err := os.ReadFile(f); err == nil && bytes.Contains(b, []byte("slices.Reverse(downs)")) && !bytes.Contains(b, []byte("addColumns")) {
				rel, _ := filepath.Rel(dir, f)
				res.Manual = append(res.Manual, filepath.ToSlash(rel)+": with TEST_DATABASE_URL, skip the *_add_*.down.sql files when resetting the database (dropping the table drops their columns)")
			}
		}
	}
	if d.HasDB {
		stamp := migrationStamp(dir, d.Java, now)
		var cols []string
		for _, f := range added.Fields {
			cols = append(cols, f.Column())
		}
		slug := "add_" + strings.Join(cols, "_") + "_to_" + e.Table
		if len(slug) > 120 {
			slug = "add_fields_to_" + e.Table
		}
		up, down := alterSQL(d, len(old.Fields))
		if d.Java {
			p := "src/main/resources/db/migration/V" + stamp + "__" + slug + ".sql"
			writes[p] = up
			res.Created = append(res.Created, p)
		} else {
			p := "migrations/" + stamp + "_" + slug
			writes[p+".up.sql"], writes[p+".down.sql"] = up, down
			res.Created = append(res.Created, p+".up.sql", p+".down.sql")
		}
	}

	if !write {
		return res, nil
	}
	if len(res.Conflicts) > 0 && !force {
		return res, fmt.Errorf("%w: %s; commit your work and rerun with --force to write them with conflict markers",
			ErrConflict, strings.Join(res.Conflicts, ", "))
	}
	for p, b := range writes {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return res, err
		}
		if err := os.WriteFile(full, b, 0o644); err != nil {
			return res, err
		}
	}
	if len(res.Conflicts) > 0 {
		return res, fmt.Errorf("%w: wrote %s with conflict markers; resolve them before building",
			ErrConflict, strings.Join(res.Conflicts, ", "))
	}
	return res, nil
}

// String writes the field back as Parse reads it.
func (f Field) String() string {
	switch {
	case f.Type == "ref" && f.Optional:
		return f.Name + ":ref:" + f.Ref + ":optional"
	case f.Type == "ref":
		return f.Name + ":ref:" + f.Ref
	case f.Required:
		return f.Name + ":" + f.Type + ":required"
	}
	return f.Name + ":" + f.Type
}

// renderEntity renders every file of the entity except its migrations.
func renderEntity(dir string, o options.Options, spec Spec) (map[string][]byte, Data, error) {
	if o.Language == "java" {
		if err := checkJava(spec); err != nil {
			return nil, Data{}, err
		}
	}
	d := newData(o, spec)
	if _, _, err := resolveRefs(dir, &d); err != nil {
		return nil, d, err
	}
	out := map[string][]byte{}
	for _, f := range plan(d, "STAMP") {
		if f.shared || strings.Contains(f.path, "STAMP") {
			continue // shared files do not depend on fields; migrations are written separately
		}
		b, err := renderFile(dir, f, d)
		if err != nil {
			return nil, d, err
		}
		out[f.path] = b
	}
	return out, d, nil
}

// alterSQL adds the fields after the first n to the entity's table.
func alterSQL(d Data, n int) (up, down []byte) {
	pg := d.Opt.Database == "postgresql"
	t := d.E.Table
	var adds, drops, extra []string
	for _, f := range d.Fields[n:] {
		def := ""
		if !f.Optional {
			def = " NOT NULL DEFAULT " + columnDefault(f.Type, pg)
		}
		adds = append(adds, "    ADD COLUMN "+f.Column+" "+f.SQLType+def)
		drops = append(drops, "DROP COLUMN "+f.Column)
		if f.Ref == "" {
			continue
		}
		adds = append(adds, "    ADD CONSTRAINT "+f.FK+" FOREIGN KEY ("+f.Column+") REFERENCES "+f.Target.Table+" (id) ON DELETE SET NULL")
		if pg {
			extra = append(extra, "CREATE INDEX "+f.Index+" ON "+t+" ("+f.Column+");")
		} else {
			drops = append([]string{"DROP FOREIGN KEY " + f.FK}, drops...)
		}
	}
	var u strings.Builder
	fmt.Fprintf(&u, "-- Adds columns to the %s table. Generated by projgen add field.\n", t)
	u.WriteString("-- Existing rows get the default: '' for text, 0, false, or the current time.\n")
	u.WriteString("ALTER TABLE " + t + "\n" + strings.Join(adds, ",\n") + ";\n")
	for _, x := range extra {
		u.WriteString(x + "\n")
	}
	return []byte(u.String()), []byte("ALTER TABLE " + t + " " + strings.Join(drops, ", ") + ";\n")
}

// columnDefault is the value existing rows get in a new NOT NULL column.
func columnDefault(fieldType string, pg bool) string {
	switch fieldType {
	case "string":
		return "''"
	case "text":
		if pg {
			return "''"
		}
		return "('')" // MySQL allows only an expression default on TEXT
	case "bool":
		return "FALSE"
	case "time":
		if pg {
			return "now()"
		}
		return "CURRENT_TIMESTAMP(6)"
	}
	return "0"
}

// currentSpec reads the entity's fields from its migrations, and whether a
// text field is required from its validation message.
func currentSpec(dir string, java bool, pkgs map[string]generator.Pkg, e Names) (Spec, error) {
	domainFile := filepath.Join(dir, filepath.FromSlash(pkgs["domain"].Dir), e.Snake+".go")
	if java {
		domainFile = filepath.Join(dir, filepath.FromSlash(pkgs["domain"].Dir), e.Name+"Input.java")
	}
	src, err := os.ReadFile(domainFile)
	if err != nil {
		return Spec{}, fmt.Errorf("this project has no %s entity (looked for %s)", e.Name, filepath.Base(domainFile))
	}
	cols, err := readTable(dir, java, e.Table)
	if errors.Is(err, errNoMigration) {
		// Without a database there are no migrations: read the domain type.
		return specFromCode(dir, java, pkgs, e, src)
	}
	if err != nil {
		return Spec{}, fmt.Errorf("%w; projgen reads the fields of %s from its migrations", err, e.Name)
	}
	spec := Spec{Name: e.Name}
	for _, c := range cols {
		f := Field{Name: c.name}
		t := strings.ToUpper(c.sqlType)
		switch {
		case c.ref != "":
			target, err := entityForTable(dir, java, pkgs, c.ref, e)
			if err != nil {
				return Spec{}, err
			}
			f.Name, f.Type, f.Ref, f.Optional = strings.TrimSuffix(c.name, "_id"), "ref", target, c.nullable
		case t == "VARCHAR(255)":
			f.Type = "string"
		case t == "TEXT":
			f.Type = "text"
		case t == "INTEGER" || t == "INT":
			f.Type = "int"
		case t == "BIGINT":
			f.Type = "int64"
		case t == "DOUBLE PRECISION" || t == "DOUBLE":
			f.Type = "float"
		case t == "NUMERIC(19,4)":
			f.Type = "decimal"
		case t == "BOOLEAN":
			f.Type = "bool"
		case t == "TIMESTAMPTZ" || t == "DATETIME(6)":
			f.Type = "time"
		default:
			return Spec{}, fmt.Errorf("%s.%s has type %s, which projgen does not write; add the field by hand", e.Table, c.name, c.sqlType)
		}
		if (f.Type == "string" || f.Type == "text") && bytes.Contains(src, []byte(`"`+c.name+` is required"`)) {
			f.Required = true
		}
		spec.Fields = append(spec.Fields, f)
	}
	return spec, nil
}

// entityForTable finds the entity whose table is table.
func entityForTable(dir string, java bool, pkgs map[string]generator.Pkg, table string, self Names) (string, error) {
	if table == self.Table {
		return self.Name, nil
	}
	ext := ".go"
	if java {
		ext = "Input.java" // one per entity
	}
	files, _ := filepath.Glob(filepath.Join(dir, filepath.FromSlash(pkgs["domain"].Dir), "*"+ext))
	for _, f := range files {
		n := names(strings.TrimSuffix(filepath.Base(f), ext))
		if n.Table == table {
			return n.Name, nil
		}
	}
	return "", fmt.Errorf("no entity in this project has the %s table", table)
}

var (
	goFieldRe   = regexp.MustCompile(`^\s+[A-Z]\w*\s+(\*?[\w.]+)\s+` + "`" + `json:"([a-z][a-z0-9_]*)"` + "`" + `$`)
	javaFieldRe = regexp.MustCompile(`@JsonProperty\("([a-z][a-z0-9_]*)"\) (\w+) \w+`)
	refMsgRe    = regexp.MustCompile(`"([a-z][a-z0-9_]*)_id: ([a-z][a-z0-9_]*) (?:%d |" \+)`)
)

// specFromCode reads the fields of an entity of a project without a
// database from its input type (src) and the refs its service checks.
func specFromCode(dir string, java bool, pkgs map[string]generator.Pkg, e Names, src []byte) (Spec, error) {
	service := filepath.Join(dir, filepath.FromSlash(pkgs["service"].Dir), e.Snake+"_service.go")
	if java {
		service = filepath.Join(dir, filepath.FromSlash(pkgs["service"].Dir), e.Name+"Service.java")
	}
	svc, err := os.ReadFile(service)
	if err != nil {
		return Spec{}, fmt.Errorf("read the service of %s: %w", e.Name, err)
	}
	targets := map[string]string{} // ref column -> target entity, snake_case
	for _, m := range refMsgRe.FindAllStringSubmatch(string(svc), -1) {
		targets[m[1]+"_id"] = m[2]
	}
	has := func(msg string) bool { return bytes.Contains(src, []byte(`"`+msg+`"`)) }

	type typed struct{ col, typ string }
	var found []typed
	if java {
		for _, m := range javaFieldRe.FindAllStringSubmatch(string(src), -1) {
			found = append(found, typed{m[1], m[2]})
		}
	} else {
		// The fields of the input struct, between its first and last line.
		in := false
		for _, l := range strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n") {
			switch {
			case strings.HasPrefix(l, "type "+e.Name+"Input struct {"):
				in = true
			case in && l == "}":
				in = false
			case in:
				if m := goFieldRe.FindStringSubmatch(l); m != nil {
					found = append(found, typed{m[2], m[1]})
				}
			}
		}
	}
	if len(found) == 0 {
		return Spec{}, fmt.Errorf("cannot read the fields of %s from %sInput; add the field by hand", e.Name, e.Name)
	}
	spec := Spec{Name: e.Name}
	for _, c := range found {
		f := Field{Name: c.col}
		if target, ok := targets[c.col]; ok {
			f.Name, f.Type, f.Ref = strings.TrimSuffix(c.col, "_id"), "ref", pascal(target)
			f.Optional = has(c.col + " must be a positive id or null")
			spec.Fields = append(spec.Fields, f)
			continue
		}
		switch c.typ {
		case "string", "String":
			f.Type = "text"
			if has(c.col + " must be at most 255 characters") {
				f.Type = "string"
			}
			f.Required = has(c.col + " is required")
		case "int", "Integer":
			f.Type = "int"
		case "int64", "Long":
			f.Type = "int64"
		case "float64", "Double":
			f.Type = "float"
		case "json.Number", "BigDecimal":
			f.Type = "decimal"
		case "bool", "Boolean":
			f.Type = "bool"
		case "time.Time", "Instant":
			f.Type = "time"
		default:
			return Spec{}, fmt.Errorf("%sInput.%s has type %s, which projgen does not write; add the field by hand", e.Name, c.col, c.typ)
		}
		spec.Fields = append(spec.Fields, f)
	}
	return spec, nil
}

// RenderEntities renders every entity the project has with two sets of
// options, before and after a change such as adding or removing an extra,
// so the change can be merged into the entities' files too (a Java
// repository test migrates with Flyway only when the project has it).
// Entities are found by their create migrations; a project without a
// database has none to find, and its entity files do not depend on extras.
func RenderEntities(dir string, before, after options.Options) (base, next map[string][]byte, err error) {
	base, next = map[string][]byte{}, map[string][]byte{}
	java := before.Language == "java"
	pkgs := generator.NewData(before, versions.Defaults()).P
	folder, re := filepath.Join(dir, "migrations"), regexp.MustCompile(`^\d{14}_create_([a-z][a-z0-9_]*)\.up\.sql$`)
	if java {
		folder, re = filepath.Join(dir, "src", "main", "resources", "db", "migration"), regexp.MustCompile(`^V\d{14}__create_([a-z][a-z0-9_]*)\.sql$`)
	}
	entries, _ := os.ReadDir(folder)
	for _, e := range entries {
		m := re.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		name, err := entityForTable(dir, java, pkgs, m[1], Names{})
		if err != nil {
			continue // a table projgen did not generate an entity for
		}
		spec, err := currentSpec(dir, java, pkgs, names(name))
		if err != nil {
			return nil, nil, err
		}
		b, _, err := renderEntity(dir, before, spec)
		if err != nil {
			return nil, nil, err
		}
		n, _, err := renderEntity(dir, after, spec)
		if err != nil {
			return nil, nil, err
		}
		maps.Copy(base, b)
		maps.Copy(next, n)
	}
	return base, next, nil
}
