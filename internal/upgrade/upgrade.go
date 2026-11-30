// Package upgrade moves a project projgen generated to newer technology
// versions: Go and its modules, Docker images, GitHub Actions, the Java LTS,
// Spring Boot and the other Java libraries and build tools.
//
// It finds the versions without knowing which ones the project started with.
// The project is rendered once with a unique placeholder for every version;
// each rendered line that holds a placeholder becomes a pattern, the line
// with the version cut out, e.g. "FROM golang:(…)-alpine AS build". Lines of
// the project's files that match a pattern get the newer version. Versions
// only go up, and lines the developer changed are left alone.
package upgrade

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/MyagmardorjD/projgen/internal/extra"
	"github.com/MyagmardorjD/projgen/internal/generator"
	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/versions"
)

// Change is one version raised in one file.
type Change struct {
	File string `json:"file"`
	Name string `json:"name"` // what the version is of, e.g. "go", "postgres image", "spring-boot"
	From string `json:"from"`
	To   string `json:"to"`
}

// Result lists what Upgrade changed, or would change with write off.
type Result struct {
	Options options.Options
	Changes []Change
	Current []string // versions already at the newest, as "name version"
	Skipped []string // version lines projgen writes that the project changed or removed, as "file: line"
	Java    bool
	Build   generator.Build
}

// Files lists the files Upgrade changed, in order.
func (r Result) Files() []string {
	var out []string
	for _, c := range r.Changes {
		if !slices.Contains(out, c.File) {
			out = append(out, c.File)
		}
	}
	return out
}

// slot is one version in the placeholder render.
type slot struct {
	name string // shown to the developer
	to   string // the newest version
}

// pattern matches one rendered line with its versions cut out.
type pattern struct {
	re    *regexp.Regexp
	slots []slot         // in the order of the regexp's groups
	prev  *regexp.Regexp // the line before, when the line alone is ambiguous (<version>…</version>)
	line  string         // the line as projgen writes it, for Skipped
}

// Upgrade raises the versions in the project at dir to v. With write off it
// only reports what would change.
func Upgrade(dir string, v versions.Versions, write bool) (Result, error) {
	var res Result
	o, err := extra.ReadProject(dir)
	if err != nil {
		return res, err
	}
	res.Options, res.Java, res.Build = o, o.Language == "java", generator.JavaBuild(o)

	ph, slots := placeholders(v)
	rendered, err := generator.Render(o, ph)
	if err != nil {
		return res, err
	}
	token := regexp.MustCompile(`@@\d+@@`)
	current := map[string]bool{}
	writes := map[string][]byte{}
	for _, p := range slices.Sorted(maps.Keys(rendered)) {
		pats := filePatterns(string(rendered[p]), token, slots)
		if len(pats) == 0 {
			continue
		}
		cur, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil {
			continue // not in the project (removed, or an extra it does not have)
		}
		out, changes, found := apply(cur, pats, p, current)
		for i, pt := range pats {
			if !found[i] {
				res.Skipped = append(res.Skipped, p+": "+strings.TrimSpace(pt.line))
			}
		}
		if len(changes) > 0 {
			res.Changes = append(res.Changes, changes...)
			writes[p] = out
		}
	}
	res.Current = slices.Sorted(maps.Keys(current))
	if !write {
		return res, nil
	}
	for p, b := range writes {
		full := filepath.Join(dir, filepath.FromSlash(p))
		info, err := os.Stat(full)
		if err != nil {
			return res, err
		}
		if err := os.WriteFile(full, b, info.Mode().Perm()); err != nil {
			return res, err
		}
	}
	return res, nil
}

// placeholders returns versions with a unique "@@n@@" in place of each one,
// and what each placeholder stands for.
func placeholders(v versions.Versions) (versions.Versions, map[string]slot) {
	slots := map[string]slot{}
	n := 0
	next := func(name, to string) string {
		n++
		t := "@@" + strconv.Itoa(n) + "@@"
		slots[t] = slot{name: name, to: to}
		return t
	}
	ph := versions.Versions{
		Go:      next("go", v.Go),
		Modules: map[string]string{}, Images: map[string]string{}, Actions: map[string]string{}, Java: map[string]string{},
	}
	for _, k := range slices.Sorted(maps.Keys(v.Modules)) {
		ph.Modules[k] = next(k, v.Modules[k])
	}
	for _, k := range slices.Sorted(maps.Keys(v.Images)) {
		ph.Images[k] = next(k+" image", v.Images[k])
	}
	for _, k := range slices.Sorted(maps.Keys(v.Actions)) {
		ph.Actions[k] = next(k, v.Actions[k])
	}
	for _, k := range slices.Sorted(maps.Keys(v.Java)) {
		name := k
		if k == versions.JavaLTS {
			name = "java"
		}
		ph.Java[k] = next(name, v.Java[k])
	}
	return ph, slots
}

// filePatterns returns the patterns of a rendered file. A pattern that would
// also match another line of the file, with some other or no version in
// it, must match the line before too.
func filePatterns(src string, token *regexp.Regexp, slots map[string]slot) []pattern {
	lines := strings.Split(src, "\n")
	plain := strings.Split(token.ReplaceAllString(src, "1"), "\n")
	var pats []pattern
	for i, l := range lines {
		pt, ok := linePattern(l, token, slots)
		if !ok {
			continue
		}
		for j, other := range plain {
			if j == i || !pt.re.MatchString(other) || sameSlots(lines[j], l, token) {
				continue
			}
			k := i - 1
			for k >= 0 && strings.TrimSpace(lines[k]) == "" {
				k--
			}
			if k >= 0 {
				prev, _ := linePattern(lines[k], token, slots)
				if prev.re == nil {
					prev.re = regexp.MustCompile(`^\s*` + regexp.QuoteMeta(strings.TrimSpace(lines[k])) + `\s*$`)
				}
				pt.prev = prev.re
			}
			break
		}
		// A line repeated in the file (an image in each CI job) is one pattern.
		if !slices.ContainsFunc(pats, func(q pattern) bool { return q.key() == pt.key() }) {
			pats = append(pats, pt)
		}
	}
	return pats
}

func (p pattern) key() string {
	k := p.re.String()
	if p.prev != nil {
		k += "\n" + p.prev.String()
	}
	return k
}

// sameSlots reports whether two rendered lines are the same line with the
// same versions, like a step repeated in a CI file.
func sameSlots(a, b string, token *regexp.Regexp) bool {
	return strings.TrimSpace(a) == strings.TrimSpace(b) && token.MatchString(a)
}

// linePattern turns a rendered line with placeholders into a pattern that
// matches the line with any versions in their place, ignoring indentation.
func linePattern(line string, token *regexp.Regexp, slots map[string]slot) (pattern, bool) {
	line = strings.TrimSpace(line)
	locs := token.FindAllStringIndex(line, -1)
	if len(locs) == 0 {
		return pattern{}, false
	}
	var b strings.Builder
	var ss []slot
	b.WriteString(`^\s*`)
	last := 0
	for _, l := range locs {
		b.WriteString(regexp.QuoteMeta(line[last:l[0]]))
		b.WriteString(`([0-9A-Za-z][0-9A-Za-z.+_-]*?)`)
		ss = append(ss, slots[line[l[0]:l[1]]])
		last = l[1]
	}
	b.WriteString(regexp.QuoteMeta(line[last:]))
	b.WriteString(`\s*$`)
	return pattern{re: regexp.MustCompile(b.String()), slots: ss, line: token.ReplaceAllString(line, "…")}, true
}

// apply raises the versions on every line that matches a pattern. found
// reports, per pattern, whether some line matched it.
func apply(src []byte, pats []pattern, file string, current map[string]bool) ([]byte, []Change, []bool) {
	lines := strings.Split(string(src), "\n")
	found := make([]bool, len(pats))
	var changes []Change
	prev := ""
	for i, l := range lines {
		text := strings.TrimSuffix(l, "\r")
		for j, pt := range pats {
			m := pt.re.FindStringSubmatchIndex(text)
			if m == nil || pt.prev != nil && !pt.prev.MatchString(prev) {
				continue
			}
			found[j] = true
			// Replace from the last group back, so earlier offsets stay valid.
			for g := len(pt.slots) - 1; g >= 0; g-- {
				start, end := m[2*g+2], m[2*g+3]
				from, s := text[start:end], pt.slots[g]
				switch c := compare(from, s.to); {
				case c < 0:
					text = text[:start] + s.to + text[end:]
					if !slices.ContainsFunc(changes, func(ch Change) bool { return ch.Name == s.name && ch.From == from }) {
						changes = append(changes, Change{File: file, Name: s.name, From: from, To: s.to})
					}
				case c == 0:
					current[s.name+" "+from] = true
				}
			}
			break
		}
		if strings.TrimSpace(l) != "" {
			prev = text
		}
		if strings.HasSuffix(l, "\r") {
			text += "\r"
		}
		lines[i] = text
	}
	return []byte(strings.Join(lines, "\n")), changes, found
}

var numbers = regexp.MustCompile(`\d+`)

// compare orders two versions by their numbers: "v1.10.2" < "v1.11.0",
// "18-alpine" < "19-alpine". It returns 0 when either has no number or a
// pre-release mark, so such versions are never changed.
func compare(a, b string) int {
	if a == b {
		return 0
	}
	na, nb := numbers.FindAllString(a, -1), numbers.FindAllString(b, -1)
	if len(na) == 0 || len(nb) == 0 || prerelease(a) || prerelease(b) {
		return 0
	}
	for i := 0; i < len(na) && i < len(nb); i++ {
		x, _ := strconv.Atoi(na[i])
		y, _ := strconv.Atoi(nb[i])
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

var preRe = regexp.MustCompile(`(?i)(alpha|beta|rc|-m\d|snapshot)`)

func prerelease(v string) bool { return preRe.MatchString(v) }

// String describes a change for the CLI.
func (c Change) String() string { return fmt.Sprintf("%s %s → %s", c.Name, c.From, c.To) }
