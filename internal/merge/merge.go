// Package merge applies a change projgen makes to a generated file onto the
// file as it is in the project, keeping the developer's edits.
package merge

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Files applies the change from base to next onto cur. clean is false
// when the result still has conflict markers.
//
// Where the project and projgen both only inserted lines at the same
// place, which happens above the // projgen: markers whenever entities were
// added, both are kept, projgen's first: that is where a fresh project with the
// entities added afterwards has them. Go files are merged without gofmt's alignment,
// so that a longer field added by either side does not touch its
// neighbours, and formatted afterwards.
func Files(path string, cur, base, next []byte) (merged []byte, clean bool, err error) {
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
	markBase   = "||||||| before"
	markSplit  = "======="
	markTheirs = ">>>>>>> projgen"
)

// gitMerge runs git merge-file and keeps both sides of every conflict in
// which neither side changed existing lines. It returns the number of
// conflicts left.
func gitMerge(cur, base, next []byte) ([]byte, int, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, 0, errors.New("merging generated files needs git; install git and retry")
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
// keeping projgen's lines, then the project's. It returns the result and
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
		} else if kept, ok := dropDeleted(parts[0], parts[1], parts[2]); ok {
			out.WriteString(strings.Join(kept, ""))
		} else {
			out.WriteString(strings.Join(lines[i:j+1], ""))
			left++
		}
		i = j
	}
	return []byte(out.String()), left
}

// dropDeleted resolves a conflict where projgen only deleted lines (next is
// a subsequence of base) and the project only inserted lines next to them
// (base is a subsequence of cur), as when an extra is removed next to an
// entity's wiring: the result is cur without the lines projgen deleted.
func dropDeleted(cur, base, next []string) ([]string, bool) {
	nextAt, ok := subsequence(next, base) // next line -> base line
	if !ok {
		return nil, false
	}
	baseAt, ok := subsequence(base, cur) // base line -> cur line
	if !ok {
		return nil, false
	}
	kept := map[int]bool{} // base lines projgen kept
	for _, b := range nextAt {
		kept[b] = true
	}
	drop := map[int]bool{} // cur lines to drop
	for b, c := range baseAt {
		if !kept[b] {
			drop[c] = true
		}
	}
	var out []string
	for i, l := range cur {
		if !drop[i] {
			out = append(out, l)
		}
	}
	return out, true
}

// subsequence finds the lines of sub in seq, in order, comparing them
// without line endings. It returns the index in seq of each line of sub,
// and false when some line is not found.
func subsequence(sub, seq []string) ([]int, bool) {
	at := make([]int, len(sub))
	j := 0
	for i, l := range sub {
		for j < len(seq) && strings.TrimRight(seq[j], "\r\n") != strings.TrimRight(l, "\r\n") {
			j++
		}
		if j == len(seq) {
			return nil, false
		}
		at[i] = j
		j++
	}
	return at, true
}

// SameText compares ignoring Windows line endings.
func SameText(a, b []byte) bool {
	return bytes.Equal(bytes.ReplaceAll(a, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")))
}
