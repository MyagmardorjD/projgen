package merge

import (
	"slices"
	"strings"
	"testing"
)

func TestKeepInsertions(t *testing.T) {
	src := "a\n<<<<<<< project\nours\n||||||| before\n=======\ntheirs\n>>>>>>> projgen\nb\n" +
		"<<<<<<< project\nx2\n||||||| before\nx\n=======\nx3\n>>>>>>> projgen\nc\n"
	got, left := keepInsertions([]byte(src))
	want := "a\ntheirs\nours\nb\n<<<<<<< project\nx2\n||||||| before\nx\n=======\nx3\n>>>>>>> projgen\nc\n"
	if string(got) != want || left != 1 {
		t.Errorf("got %q (%d left), want %q (1 left)", got, left, want)
	}
}

// FuzzKeepInsertions checks that resolving conflicts never panics, only
// drops marker lines, and leaves no markers when it reports none left.
// Projgen removing lines next to lines the project inserted keeps the
// project's lines and drops projgen's; anything else stays a conflict.
func TestKeepInsertions_Deletions(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"<<<<<<< project\nextra\nentity\n||||||| before\nextra\n=======\n>>>>>>> projgen\n", "entity\n"},
		{"<<<<<<< project\na\nmine\nb\n||||||| before\na\nb\n=======\nb\n>>>>>>> projgen\n", "mine\nb\n"},
		// The project changed a line projgen deletes: a real conflict.
		{"<<<<<<< project\nchanged\n||||||| before\nextra\n=======\n>>>>>>> projgen\n", ""},
	} {
		out, left := keepInsertions([]byte(c.in))
		if c.want == "" {
			if left != 1 {
				t.Errorf("%q: resolved as %q, want a conflict", c.in, out)
			}
			continue
		}
		if left != 0 || string(out) != c.want {
			t.Errorf("%q: got %q (left %d), want %q", c.in, out, left, c.want)
		}
	}
}

func FuzzKeepInsertions(f *testing.F) {
	f.Add("a\n<<<<<<< project\nours\n||||||| before\n=======\ntheirs\n>>>>>>> projgen\nb\n")
	f.Add("<<<<<<< project\n=======\n")
	f.Add("<<<<<<< project\nx\n||||||| before\ny\n=======\nz\n>>>>>>> projgen")
	f.Fuzz(func(t *testing.T, src string) {
		out, left := keepInsertions([]byte(src))
		lines := func(s string) []string {
			return slices.DeleteFunc(strings.SplitAfter(s, "\n"), func(l string) bool { return l == "" })
		}
		marker := func(l string) bool {
			l = strings.TrimRight(l, "\r\n")
			return l == markOurs || l == markBase || l == markSplit || l == markTheirs
		}
		var in, kept []string
		for _, l := range lines(src) {
			if !marker(l) {
				in = append(in, strings.TrimRight(l, "\n"))
			}
		}
		for _, l := range lines(string(out)) {
			if !marker(l) {
				kept = append(kept, strings.TrimRight(l, "\n"))
			}
		}
		// Resolving keeps both sides' insertions and drops what projgen
		// deleted, so every line out was a line in: nothing is invented.
		count := map[string]int{}
		for _, l := range in {
			count[l]++
		}
		for _, l := range kept {
			if count[l] == 0 {
				t.Errorf("line %q invented:\n in  %q\n out %q", l, in, kept)
			}
			count[l]--
		}
		if left == 0 && slices.ContainsFunc(lines(string(out)), func(l string) bool { return strings.TrimRight(l, "\r\n") == markOurs }) {
			t.Errorf("no conflicts reported, but markers left: %q", out)
		}
	})
}
