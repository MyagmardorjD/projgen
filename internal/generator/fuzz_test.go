package generator

import (
	"go/parser"
	"go/token"
	"path"
	"strings"
	"testing"

	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/versions"
)

// FuzzRender checks that whatever options Validate accepts render, with
// every path inside the project and every Go file valid Go.
//
//	go test ./internal/generator -run '^$' -fuzz FuzzRender -fuzztime 1m
func FuzzRender(f *testing.F) {
	f.Add("shop", "go", "gin", "clean", "postgresql", "docker,docker-compose,migrations,auth,redis")
	f.Add("order-api", "go", "nethttp", "hexagonal", "mysql", "migrations,tp-logger,qpay,bonum,golomt")
	f.Add("a1", "go", "fiber", "layered", "none", "observability,swagger,sonarqube")
	f.Add("pay", "java", "spring-boot", "clean", "postgresql", "docker,github-actions,gitlab-ci,migrations")
	f.Add("x-y", "java", "spring-boot", "hexagonal", "none", "")
	f.Fuzz(func(t *testing.T, name, lang, fw, arch, db, extras string) {
		o := options.Options{Name: name, Language: lang, Framework: fw, Architecture: arch, Database: db}
		if extras != "" {
			o.Extras = strings.Split(extras, ",")
		}
		o.Module = options.DefaultModule(lang, name)
		if o.Validate() != nil {
			return
		}
		files, err := Render(o, versions.Defaults())
		if err != nil {
			t.Fatalf("%+v: valid options do not render: %v", o, err)
		}
		for p, b := range files {
			if p != path.Clean(p) || path.IsAbs(p) || strings.HasPrefix(p, "../") {
				t.Errorf("%+v: path %q leaves the project", o, p)
			}
			if strings.HasSuffix(p, ".go") {
				if _, err := parser.ParseFile(token.NewFileSet(), p, b, 0); err != nil {
					t.Errorf("%+v: %s is not valid Go: %v", o, p, err)
				}
			}
		}
	})
}

// FuzzValidate checks that Validate never panics, and that every name it
// accepts gives a default module it accepts too, in both languages.
func FuzzValidate(f *testing.F) {
	f.Add("shop", "github.com/acme/shop")
	f.Add("9lives", "")
	f.Add("class", "com.class.x")
	f.Add("new-int", "a//b")
	f.Fuzz(func(t *testing.T, name, module string) {
		for _, lang := range []string{"go", "java", name} {
			_ = options.Options{Name: name, Module: module, Language: lang}.Validate()
		}
		if (options.Options{Name: name, Module: "example.com/x", Language: "go", Framework: "gin", Architecture: "clean", Database: "none"}).Validate() != nil {
			return // the name itself is invalid
		}
		for _, o := range []options.Options{
			{Name: name, Language: "go", Framework: "gin", Architecture: "clean", Database: "none"},
			{Name: name, Language: "java", Framework: "spring-boot", Architecture: "clean", Database: "none"},
		} {
			o.Module = options.DefaultModule(o.Language, name)
			if err := o.Validate(); err != nil {
				t.Errorf("name %q is valid, but its default %s module %q is not: %v", name, o.Language, o.Module, err)
			}
		}
	})
}
