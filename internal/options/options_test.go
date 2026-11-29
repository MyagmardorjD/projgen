package options

import (
	"strings"
	"testing"
)

func valid() Options {
	return Options{
		Name:         "order-service",
		Module:       "github.com/MyagmardorjD/order-service",
		Language:     "go",
		Framework:    "gin",
		Architecture: "clean",
		Database:     "postgresql",
		Extras:       []string{"docker", "docker-compose"},
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Options)
		wantErr string
	}{
		{"valid", func(*Options) {}, ""},
		{"no extras", func(o *Options) { o.Extras = nil }, ""},
		{"bad name", func(o *Options) { o.Name = "Order Service" }, "name"},
		{"empty module", func(o *Options) { o.Module = "" }, "module"},
		{"unknown language", func(o *Options) { o.Language = "cobol" }, "language"},
		{"framework of other language", func(o *Options) { o.Framework = "spring-boot" }, "not available for go"},
		{"unknown architecture", func(o *Options) { o.Architecture = "mvc" }, "architecture"},
		{"unknown database", func(o *Options) { o.Database = "oracle" }, "database"},
		{"unknown extra", func(o *Options) { o.Extras = []string{"jenkins"} }, "extra \"jenkins\""},
		{"duplicate extra", func(o *Options) { o.Extras = []string{"docker", "docker"} }, "listed twice"},
		{"compose without docker", func(o *Options) { o.Extras = []string{"docker-compose"} }, "requires docker"},
		{"migrations without database", func(o *Options) { o.Database, o.Extras = "none", []string{"migrations"} }, "requires a database"},
		{"migrations with database", func(o *Options) { o.Extras = []string{"migrations"} }, ""},
		{"techpartners libraries for go", func(o *Options) { o.Extras = []string{"tp-logger", "qpay", "bonum", "golomt"} }, ""},
		{"java project", func(o *Options) {
			o.Language, o.Framework, o.Module = "java", "spring-boot", "com.techpartners.orderservice"
		}, ""},
		{"java with go module path", func(o *Options) {
			o.Language, o.Framework = "java", "spring-boot"
		}, "base package"},
		{"java keyword in package", func(o *Options) {
			o.Language, o.Framework, o.Module = "java", "spring-boot", "com.example.new"
		}, "Java keyword"},
		{"go library extra for java", func(o *Options) {
			o.Language, o.Framework, o.Module, o.Extras = "java", "spring-boot", "com.techpartners.x", []string{"qpay"}
		}, "extra qpay: available for Go projects only"},
		{"go framework for java", func(o *Options) {
			o.Language, o.Module = "java", "com.techpartners.x"
		}, "not available for java"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := valid()
			tt.mutate(&o)
			err := o.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestValidate_ReportsAllProblems(t *testing.T) {
	o := Options{Name: "X", Language: "go", Framework: "gin", Architecture: "?", Database: "?"}
	err := o.Validate()
	for _, want := range []string{"name", "module", "architecture", "database"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error should mention %q, got %v", want, err)
		}
	}
}

func TestDefaultModule(t *testing.T) {
	t.Setenv(GoPrefixEnv, "")
	t.Setenv(JavaPrefixEnv, "")
	tests := []struct{ lang, name, want string }{
		{"go", "order-service", "github.com/MyagmardorjD/order-service"},
		{"java", "order-service", "com.techpartners.orderservice"},
		{"java", "2fa-api", "com.techpartners.app2faapi"},
		{"java", "class", "com.techpartners.appclass"}, // a Java keyword
		{"java", "new", "com.techpartners.appnew"},
	}
	for _, tt := range tests {
		if got := DefaultModule(tt.lang, tt.name); got != tt.want {
			t.Errorf("DefaultModule(%s, %s) = %s, want %s", tt.lang, tt.name, got, tt.want)
		}
		if tt.lang == "java" {
			if err := validModule("java", DefaultModule(tt.lang, tt.name)); err != nil {
				t.Errorf("default module invalid: %v", err)
			}
		}
	}
}

func TestDefaultModule_FromEnvironment(t *testing.T) {
	t.Setenv(GoPrefixEnv, "gitlab.example.com/backend/")
	t.Setenv(JavaPrefixEnv, "mn.example.")
	if got := DefaultModule("go", "pay-api"); got != "gitlab.example.com/backend/pay-api" {
		t.Errorf("go = %s", got)
	}
	if got := DefaultModule("java", "pay-api"); got != "mn.example.payapi" {
		t.Errorf("java = %s", got)
	}
	// A preset's prefix still wins.
	if got := ModuleFor("go", "github.com/team", "pay-api"); got != "github.com/team/pay-api" {
		t.Errorf("preset prefix = %s", got)
	}
	if err := CheckPrefixes(); err != nil {
		t.Errorf("valid prefixes rejected: %v", err)
	}
	t.Setenv(JavaPrefixEnv, "com.example.class")
	if err := CheckPrefixes(); err == nil || !strings.Contains(err.Error(), JavaPrefixEnv) {
		t.Errorf("err = %v, want it to name %s", err, JavaPrefixEnv)
	}
}

func TestExtrasFor(t *testing.T) {
	if len(ExtrasFor("go")) != len(Extras) {
		t.Errorf("Go should offer every extra")
	}
	java := ExtrasFor("java")
	if len(java) != len(Extras)-len(GoOnlyExtras) {
		t.Errorf("java extras = %v", java)
	}
	for _, c := range java {
		o := Options{Name: "svc", Module: "com.example.svc", Language: "java", Framework: "spring-boot",
			Architecture: "clean", Database: "postgresql", Extras: []string{c.Value}}
		if c.Value == "docker-compose" {
			o.Extras = append(o.Extras, "docker")
		}
		if err := o.Validate(); err != nil {
			t.Errorf("%s offered for Java but rejected: %v", c.Value, err)
		}
	}
}

func TestValidate_Build(t *testing.T) {
	java := Options{Name: "svc", Module: "com.example.svc", Language: "java", Framework: "spring-boot", Architecture: "clean", Database: "none"}
	for _, b := range []string{"", "maven", "gradle"} {
		o := java
		o.Build = b
		if err := o.Validate(); err != nil {
			t.Errorf("build %q rejected: %v", b, err)
		}
	}
	o := java
	o.Build = "ant"
	if err := o.Validate(); err == nil || !strings.Contains(err.Error(), "supported: maven, gradle") {
		t.Errorf("err = %v", err)
	}
	g := Options{Name: "svc", Module: "example.com/svc", Language: "go", Framework: "gin", Architecture: "clean", Database: "none", Build: "gradle"}
	if err := g.Validate(); err == nil || !strings.Contains(err.Error(), "only Java") {
		t.Errorf("err = %v", err)
	}
	if !(Options{Language: "java", Build: "gradle"}).Gradle() || (Options{Language: "java"}).Gradle() {
		t.Error("Gradle() wrong")
	}
}
