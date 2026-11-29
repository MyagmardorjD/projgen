// Package extra adds extras (docker, auth, redis, ...) to a project that
// projgen generated earlier.
//
// It renders the project twice with the same versions: once with the extras
// it has (the base) and once with the new ones added. The difference between
// the two is what the extra changes, and it is merged into the files on disk
// with a three-way merge, so entities and other edits are kept. go.mod only
// gains the requirements it lacks.
package extra

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"gopkg.in/yaml.v3"

	"github.com/MyagmardorjD/projgen/internal/generator"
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
	Conflicts []string        // files that need a manual merge
	Notes     []string        // things the developer should know or do

	Java bool
}

// Add adds the extras to the project at dir, which must hold the
// project.yaml projgen wrote. With force, conflicting files are written
// with conflict markers (<<<<<<< project ... >>>>>>> projgen) to resolve by hand.
func Add(dir string, names []string, v versions.Versions, force bool) (Result, error) {
	var res Result
	old, err := readProject(dir)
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
		case slices.Contains(now.Extras, n):
			return res, fmt.Errorf("the project already has %s", n)
		}
		now.Extras = append(now.Extras, n)
	}
	if err := now.Validate(); err != nil {
		return res, err
	}
	res.Options, res.Java = now, now.Language == "java"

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

	writes := map[string][]byte{}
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
		case !inNext:
			if onDisk && bytes.Equal(cur, b) {
				res.Notes = append(res.Notes, p+" is no longer generated; remove it if nothing uses it")
			}
		case !inBase && !onDisk:
			writes[p] = n
			res.Created = append(res.Created, p)
		case !inBase:
			if !sameText(cur, n) {
				res.Conflicts = append(res.Conflicts, p+": the project already has this file; compare it with what the extra would write")
			}
		case bytes.Equal(b, n), onDisk && sameText(cur, n):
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
			merged, clean, err := merge3(p, cur, b, n)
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
	if slices.Contains(names, "migrations") {
		res.Notes = append(res.Notes, "migrations now run on start; if you applied them by hand before, "+
			"mark them applied first or set MIGRATE_ON_START=false")
	}
	if len(res.Conflicts) > 0 {
		return res, fmt.Errorf("%w: wrote %s with conflict markers; resolve them before building",
			ErrConflict, strings.Join(res.Conflicts, ", "))
	}
	return res, nil
}

func readProject(dir string) (options.Options, error) {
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

// sameText compares ignoring Windows line endings.
func sameText(a, b []byte) bool {
	return bytes.Equal(bytes.ReplaceAll(a, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")))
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

// merge3 applies the change from base to next onto cur. clean is false
// when the result still has conflict markers.
//
// Where the project and the extra both only inserted lines at the same
// place, which happens above the // projgen: markers whenever entities were
// added, both are kept: the extra's first, as in a fresh project with the
// entities added afterwards. Go files are merged without gofmt's alignment,
// so that a longer field added by either side does not touch its
// neighbours, and formatted afterwards.
func merge3(path string, cur, base, next []byte) (merged []byte, clean bool, err error) {
	crlf := bytes.Contains(cur, []byte("\r\n")) // checked out with Windows line endings
	if crlf {
		cur = bytes.ReplaceAll(cur, []byte("\r\n"), []byte("\n"))
	}
	defer func() {
		if crlf && merged != nil {
			merged = bytes.ReplaceAll(merged, []byte("\n"), []byte("\r\n"))
		}
	}()
	if strings.HasSuffix(path, ".go") {
		rc, errC := unaligned(cur)
		rb, errB := unaligned(base)
		rn, errN := unaligned(next)
		if errC == nil && errB == nil && errN == nil {
			out, conflicts, err := gitMerge(rc, rb, rn)
			if err != nil {
				return nil, false, err
			}
			if conflicts == 0 {
				if f, err := format.Source(out); err == nil {
					return f, true, nil
				}
			}
			// Conflicts are shown in the file as the developer wrote it.
		}
	}
	out, conflicts, err := gitMerge(cur, base, next)
	return out, conflicts == 0, err
}

// unaligned prints Go source without the padding gofmt aligns columns with.
func unaligned(src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = (&printer.Config{Mode: printer.RawFormat | printer.TabIndent, Tabwidth: 8}).Fprint(&b, fset, f)
	return b.Bytes(), err
}

const (
	markOurs   = "<<<<<<< project"
	markBase   = "||||||| before the extra"
	markSplit  = "======="
	markTheirs = ">>>>>>> projgen"
)

// gitMerge runs git merge-file and keeps both sides of every conflict in
// which neither side changed existing lines. It returns the number of
// conflicts left.
func gitMerge(cur, base, next []byte) ([]byte, int, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, 0, errors.New("adding an extra merges files with git; install git and retry")
	}
	tmp, err := os.MkdirTemp("", "projgen-merge-")
	if err != nil {
		return nil, 0, err
	}
	defer os.RemoveAll(tmp)
	files := []string{filepath.Join(tmp, "project"), filepath.Join(tmp, "base"), filepath.Join(tmp, "projgen")}
	for i, b := range [][]byte{cur, base, next} {
		if err := os.WriteFile(files[i], b, 0o644); err != nil {
			return nil, 0, err
		}
	}
	cmd := exec.Command("git", "merge-file", "-p", "--diff3",
		"-L", strings.TrimPrefix(markOurs, "<<<<<<< "),
		"-L", strings.TrimPrefix(markBase, "||||||| "),
		"-L", strings.TrimPrefix(markTheirs, ">>>>>>> "),
		files[0], files[1], files[2])
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() > 0 && exit.ExitCode() < 128) { // exit code = conflicts
		return nil, 0, fmt.Errorf("git merge-file: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	merged, left := keepInsertions(out.Bytes())
	return merged, left, nil
}

// keepInsertions resolves the diff3 conflicts whose base part is empty by
// keeping the extra's lines, then the project's. It returns the result and
// the number of conflicts left.
func keepInsertions(src []byte) ([]byte, int) {
	lines := strings.SplitAfter(string(src), "\n")
	var out strings.Builder
	left := 0
	for i := 0; i < len(lines); i++ {
		if strings.TrimRight(lines[i], "\r\n") != markOurs {
			out.WriteString(lines[i])
			continue
		}
		// Collect the three parts of this conflict.
		var parts [3][]string
		part, j := 0, i+1
		for ; j < len(lines); j++ {
			l := strings.TrimRight(lines[j], "\r\n")
			if l == markBase && part == 0 {
				part = 1
				continue
			}
			if l == markSplit && part == 1 {
				part = 2
				continue
			}
			if l == markTheirs && part == 2 {
				break
			}
			parts[part] = append(parts[part], lines[j])
		}
		if j == len(lines) { // not a well-formed conflict: leave it as it is
			out.WriteString(strings.Join(lines[i:], ""))
			left++
			break
		}
		if len(parts[1]) == 0 {
			out.WriteString(strings.Join(parts[2], "") + strings.Join(parts[0], ""))
		} else {
			out.WriteString(strings.Join(lines[i:j+1], ""))
			left++
		}
		i = j
	}
	return []byte(out.String()), left
}
