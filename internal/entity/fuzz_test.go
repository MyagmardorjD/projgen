package entity

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MyagmardorjD/projgen/internal/generator"
	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/versions"
)

var identRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func fieldStrings(fs []Field) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.String())
	}
	return out
}

// FuzzParse checks that Parse never panics, that the names it accepts are
// plain SQL identifiers, and that accepted fields read back the same.
//
//	go test ./internal/entity -run '^$' -fuzz FuzzParse -fuzztime 1m
func FuzzParse(f *testing.F) {
	f.Add("Product", "name:string:required price:decimal released_at:time")
	f.Add("order_item", "product:ref bundle:ref:Product:optional")
	f.Add("Category", "parent:ref:Category:optional")
	f.Add("HTTPServer", "url:text id_x:int64")
	f.Add("x", "a:b:c:d:e")
	f.Fuzz(func(t *testing.T, name, fields string) {
		spec, err := Parse(name, strings.Fields(fields))
		if err != nil {
			return
		}
		n := names(spec.Name)
		for _, id := range []string{n.Snake, n.Table} {
			if !identRe.MatchString(id) {
				t.Errorf("entity %q: %q is not an SQL identifier", name, id)
			}
		}
		for _, f := range spec.Fields {
			if !identRe.MatchString(f.Column()) {
				t.Errorf("field %q: column %q is not an SQL identifier", f.Name, f.Column())
			}
		}
		again, err := Parse(spec.Name, fieldStrings(spec.Fields))
		if err != nil {
			t.Fatalf("%v does not parse again: %v", fieldStrings(spec.Fields), err)
		}
		if !slices.Equal(fieldStrings(again.Fields), fieldStrings(spec.Fields)) {
			t.Errorf("round trip changed the fields: %v -> %v", fieldStrings(spec.Fields), fieldStrings(again.Fields))
		}
	})
}

// FuzzReadBack checks that the fields projgen add field reads from a
// generated entity are the ones it was generated with, with and without a
// database, in Go and Java.
//
//	go test ./internal/entity -run '^$' -fuzz FuzzReadBack -fuzztime 1m
func FuzzReadBack(f *testing.F) {
	f.Add("Product", "name:string:required notes:text price:float qty:int big:int64 cost:decimal ok:bool at:time", uint8(0))
	f.Add("Category", "title:string parent:ref:Category:optional", uint8(1))
	f.Add("order_item", "label:text:required", uint8(2))
	combosToTry := []options.Options{
		{Language: "go", Framework: "gin", Architecture: "clean", Database: "postgresql"},
		{Language: "go", Framework: "echo", Architecture: "layered", Database: "none"},
		{Language: "java", Framework: "spring-boot", Architecture: "hexagonal", Database: "mysql"},
		{Language: "java", Framework: "spring-boot", Architecture: "clean", Database: "none"},
	}
	f.Fuzz(func(t *testing.T, name, fields string, which uint8) {
		spec, err := Parse(name, strings.Fields(fields))
		if err != nil {
			return
		}
		for _, fd := range spec.Fields {
			if fd.Type == "ref" && !fd.Self(spec.Name) {
				return // needs another entity first
			}
		}
		o := combosToTry[int(which)%len(combosToTry)]
		o.Name = "shop"
		o.Module = options.DefaultModule(o.Language, o.Name)
		if o.Language == "java" && checkJava(spec) != nil {
			return
		}
		dir := t.TempDir()
		if _, err := generator.Generate(o, versions.Defaults(), dir, generator.Flags{}); err != nil {
			t.Fatal(err)
		}
		if _, err := Add(dir, spec, false, time.Now()); err != nil {
			return // e.g. a name that clashes with a generated file
		}
		got, err := currentSpec(dir, o.Language == "java", generator.NewData(o, versions.Defaults()).P, names(spec.Name))
		if err != nil {
			t.Fatalf("%s %v: %v", o.Database, fieldStrings(spec.Fields), err)
		}
		want := fieldStrings(spec.Fields)
		for i, fd := range spec.Fields {
			if fd.Type == "ref" {
				fd.Ref = names(fd.Ref).Name
				want[i] = fd.String()
			}
		}
		if !slices.Equal(fieldStrings(got.Fields), want) {
			t.Errorf("%s/%s: read back %v, generated with %v", o.Language, o.Database, fieldStrings(got.Fields), want)
		}
	})
}
