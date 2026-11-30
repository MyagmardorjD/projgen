// Package extra adds extras (docker, auth, redis, ...) to a project that
// projgen generated earlier.
//
// It renders the project twice with the same versions: once with the extras
// it has (the base) and once with the new ones added. The difference between
// the two is what the extra changes, and it is merged into the files on disk
// with a three-way merge (package merge), so entities and other edits are kept. go.mod only
// gains the requirements it lacks.
package extra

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

	"golang.org/x/mod/modfile"
	"gopkg.in/yaml.v3"

	"github.com/MyagmardorjD/projgen/internal/entity"
	"github.com/MyagmardorjD/projgen/internal/generator"
	"github.com/MyagmardorjD/projgen/internal/merge"
	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/versions"
)

// ErrConflict is returned when the project changed a file in the same place
// the extra does. Nothing is written unless Force is set.
var ErrConflict = errors.New("the extra conflicts with changes in the project")

// Result lists what Add did, or would do when it returns ErrConflict.
type Result struct {
	Options   options.Options // the project's choices with the new extras
	Created   []string        // new files
	Modified  []string        // existing files the extra changed
	Removed   []string        // Remove: files only the extra generated, deleted as they were unchanged
	Conflicts []string        // files that need a manual merge
	Notes     []string        // things the developer should know or do

	Java  bool
	Build generator.Build // Java: the build tool's commands
}

// Add adds the extras to the project at dir, which must hold the
// project.yaml projgen wrote. With force, conflicting files are written
// with conflict markers (<<<<<<< project ... >>>>>>> projgen) to resolve by hand.
func Add(dir string, names []string, v versions.Versions, force bool) (Result, error) {
	return change(dir, names, v, force, true, false)
}

// Preview reports what Add would create and change, and the files that
// would conflict, without writing anything.
func Preview(dir string, names []string, v versions.Versions) (Result, error) {
	return change(dir, names, v, false, false, false)
}

// Remove takes the extras out of the project at dir: the reverse of Add.
// The changes the extras made to shared files are merged out, so edits are
// kept, and the files only the extras generate are deleted when they are
// unchanged; edited ones are kept and listed in Notes.
func Remove(dir string, names []string, v versions.Versions, force bool) (Result, error) {
	return change(dir, names, v, force, true, true)
}

// PreviewRemove reports what Remove would change and delete, without
// writing anything.
func PreviewRemove(dir string, names []string, v versions.Versions) (Result, error) {
	return change(dir, names, v, false, false, true)
}

func change(dir string, names []string, v versions.Versions, force, write, remove bool) (Result, error) {
	var res Result
	old, err := ReadProject(dir)
	if err != nil {
		return res, err
	}
	if len(names) == 0 {
		return res, errors.New("name at least one extra")
	}
	now := old
	now.Extras = slices.Clone(old.Extras)
	for _, n := range names {
		switch {
		case !slices.ContainsFunc(options.Extras, func(c options.Choice) bool { return c.Value == n }):
			return res, fmt.Errorf("unknown extra %q; run projgen list to see them", n)
		case remove && !slices.Contains(now.Extras, n):
			return res, fmt.Errorf("the project does not have %s", n)
		case remove:
			now.Extras = slices.DeleteFunc(now.Extras, func(e string) bool { return e == n })
		case slices.Contains(now.Extras, n):
			return res, fmt.Errorf("the project already has %s", n)
		default:
			now.Extras = append(now.Extras, n)
		}
	}
	if err := now.Validate(); err != nil {
		return res, err
	}
	res.Options, res.Java, res.Build = now, now.Language == "java", generator.JavaBuild(now)

	base, err := generator.Render(old, v)
	if err != nil {
		return res, fmt.Errorf("render the project as it was: %w", err)
	}
	next, err := generator.Render(now, v)
	if err != nil {
		return res, err
	}
	stamp := initStamp(dir)
	base, next = restamp(base, stamp), restamp(next, stamp)
	// The entities' files can depend on the extras too.
	eb, en, err := entity.RenderEntities(dir, old, now)
	if err != nil {
		return res, fmt.Errorf("render the entities: %w", err)
	}
	for p, b := range eb {
		if _, ok := base[p]; !ok {
			base[p], next[p] = b, en[p]
		}
	}

	writes := map[string][]byte{}
	var deletes []string
	all := map[string]bool{}
	for p := range base {
		all[p] = true
	}
	for p := range next {
		all[p] = true
	}
	delete(all, "project.yaml") // rewritten from the options below
	for _, p := range slices.Sorted(maps.Keys(all)) {
		b, inBase := base[p]
		n, inNext := next[p]
		cur, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		onDisk := err == nil
		if err != nil && !os.IsNotExist(err) {
			return res, err
		}
		switch {
		case !inNext && remove && onDisk && merge.SameText(cur, b):
			deletes = append(deletes, p)
			res.Removed = append(res.Removed, p)
		case !inNext && remove && onDisk:
			res.Notes = append(res.Notes, p+" was generated for the extra but you changed it, so it was kept; delete it if nothing uses it")
		case !inNext:
			if onDisk && bytes.Equal(cur, b) {
				res.Notes = append(res.Notes, p+" is no longer generated; remove it if nothing uses it")
			}
		case !inBase && !onDisk:
			writes[p] = n
			res.Created = append(res.Created, p)
		case !inBase:
			if !merge.SameText(cur, n) {
				res.Conflicts = append(res.Conflicts, p+": the project already has this file; compare it with what the extra would write")
			}
		case bytes.Equal(b, n), onDisk && merge.SameText(cur, n):
			// The extra does not change this file, or it is already done.
		case !onDisk:
			res.Notes = append(res.Notes, p+" was removed from the project, so the extra's changes to it were skipped")
		case p == "go.mod":
			out, err := addRequires(cur, n)
			if err != nil {
				res.Conflicts = append(res.Conflicts, "go.mod: "+err.Error())
				continue
			}
			if !bytes.Equal(out, cur) {
				writes[p] = out
				res.Modified = append(res.Modified, p)
			}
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

	switch {
	case slices.Contains(names, "migrations") && remove:
		res.Notes = append(res.Notes, "migrations no longer run on start; apply new ones with your own tool")
	case slices.Contains(names, "migrations"):
		res.Notes = append(res.Notes, "migrations now run on start; if you applied them by hand before, "+
			"mark them applied first or set MIGRATE_ON_START=false")
	}
	if remove && !res.Java {
		res.Notes = append(res.Notes, "go mod tidy drops the modules the removed extras needed")
	}
	if !write {
		return res, nil
	}
	if len(res.Conflicts) > 0 && !force {
		return res, fmt.Errorf("%w: %s; commit your work and rerun with --force to write them with conflict markers",
			ErrConflict, strings.Join(res.Conflicts, ", "))
	}
	cfg, err := yaml.Marshal(now)
	if err != nil {
		return res, err
	}
	writes["project.yaml"] = cfg
	for p, b := range writes {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return res, err
		}
		if err := os.WriteFile(full, b, 0o644); err != nil {
			return res, err
		}
	}
	for _, p := range deletes {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.Remove(full); err != nil {
			return res, err
		}
		// Folders the extra created and nothing else uses go too.
		for d := filepath.Dir(full); d != dir && strings.HasPrefix(d, dir); d = filepath.Dir(d) {
			if os.Remove(d) != nil {
				break // not empty
			}
		}
	}
	if len(res.Conflicts) > 0 {
		return res, fmt.Errorf("%w: wrote %s with conflict markers; resolve them before building",
			ErrConflict, strings.Join(res.Conflicts, ", "))
	}
	return res, nil
}

// ReadProject reads and validates the project.yaml projgen wrote in dir.
func ReadProject(dir string) (options.Options, error) {
	var o options.Options
	b, err := os.ReadFile(filepath.Join(dir, "project.yaml"))
	if err != nil {
		return o, fmt.Errorf("%s is not a projgen project (no project.yaml): %w", dir, err)
	}
	if err := yaml.Unmarshal(b, &o); err != nil {
		return o, fmt.Errorf("project.yaml: %w", err)
	}
	if err := o.Validate(); err != nil {
		return o, fmt.Errorf("project.yaml: %w", err)
	}
	return o, nil
}

var initRe = regexp.MustCompile(`^migrations/(\d{14})_init\.(up|down)\.sql$`)

// initStamp is the timestamp of the project's first Go migration, or "".
func initStamp(dir string) string {
	files, _ := filepath.Glob(filepath.Join(dir, "migrations", "*_init.up.sql"))
	slices.Sort(files)
	if len(files) == 0 {
		return ""
	}
	if m := initRe.FindStringSubmatch("migrations/" + filepath.Base(files[0])); m != nil {
		return m[1]
	}
	return ""
}

// restamp names the first migration after the one the project has, since
// each render names it after the current time.
func restamp(files map[string][]byte, stamp string) map[string][]byte {
	if stamp == "" {
		return files
	}
	out := map[string][]byte{}
	for p, b := range files {
		if m := initRe.FindStringSubmatch(p); m != nil {
			p = "migrations/" + stamp + "_init." + m[2] + ".sql"
		}
		out[p] = b
	}
	return out
}

// addRequires adds the requirements of next that cur lacks, keeping cur's
// versions, other requirements and formatting.
func addRequires(cur, next []byte) ([]byte, error) {
	have, err := modfile.Parse("go.mod", cur, nil)
	if err != nil {
		return nil, err
	}
	want, err := modfile.Parse("go.mod", next, nil)
	if err != nil {
		return nil, err
	}
	changed := false
	for _, r := range want.Require {
		if !slices.ContainsFunc(have.Require, func(h *modfile.Require) bool { return h.Mod.Path == r.Mod.Path }) {
			have.AddNewRequire(r.Mod.Path, r.Mod.Version, false)
			changed = true
		}
	}
	if !changed {
		return cur, nil
	}
	have.Cleanup()
	return have.Format()
}
