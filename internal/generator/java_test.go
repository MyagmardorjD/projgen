package generator

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MyagmardorjD/projgen/internal/options"
	"github.com/MyagmardorjD/projgen/internal/versions"
)

func javaOpts(arch, db string, extras ...string) options.Options {
	return options.Options{
		Name:         "order-service",
		Module:       "com.techpartners.orderservice",
		Language:     "java",
		Framework:    "spring-boot",
		Architecture: arch,
		Database:     db,
		Extras:       extras,
	}
}

// javaCombos returns every architecture x database combination for Java.
func javaCombos() []options.Options {
	var out []options.Options
	for _, a := range options.Architectures {
		for _, d := range options.Databases {
			out = append(out, javaOpts(a.Value, d.Value, slices.DeleteFunc(slices.Clone(extrasFor(d.Value)), func(e string) bool {
				return slices.Contains(options.GoOnlyExtras, e)
			})...))
		}
	}
	// Gradle instead of Maven: one per database, across the architectures.
	for _, c := range [][2]string{{"layered", "postgresql"}, {"clean", "mysql"}, {"hexagonal", "none"}} {
		for _, o := range out[:len(options.Architectures)*len(options.Databases)] {
			if o.Architecture == c[0] && o.Database == c[1] {
				o.Build = "gradle"
				out = append(out, o)
			}
		}
	}
	return out
}

func TestRenderJava_AllCombinations(t *testing.T) {
	mvnw, _ := fs.ReadFile(templateFS, "static/java/mvnw")
	gradlew, _ := fs.ReadFile(templateFS, "static/java/gradlew")
	for _, o := range javaCombos() {
		t.Run(name(o), func(t *testing.T) {
			files, err := Render(o, testV)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			d := NewData(o, testV)
			base := "src/main/java/com/techpartners/orderservice"
			buildFiles := []string{"pom.xml", "mvnw", "mvnw.cmd", ".mvn/wrapper/maven-wrapper.properties"}
			if o.Gradle() {
				buildFiles = []string{"build.gradle.kts", "settings.gradle.kts", "gradlew", "gradlew.bat",
					"gradle/wrapper/gradle-wrapper.jar", "gradle/wrapper/gradle-wrapper.properties"}
			}
			for _, p := range []string{"pom.xml", "mvnw", "build.gradle.kts", "gradlew"} {
				if _, ok := files[p]; ok != slices.Contains(buildFiles, p) {
					t.Errorf("%s present = %v with build %q", p, ok, o.Build)
				}
			}
			want := []string{
				".gitattributes",
				".gitignore", ".env.example", "README.md", "project.yaml",
				base + "/OrderServiceApplication.java",
				d.P["http"].Dir + "/RequestIdFilter.java",
				d.P["service"].Dir + "/GreeterService.java",
				"src/main/resources/log4j2.xml",
				"src/test/java/com/techpartners/orderservice/OrderServiceApplicationTests.java",
				d.P["http"].TestDir + "/HelloControllerTest.java",
				"Dockerfile", "docker-compose.yml", ".gitlab-ci.yml", ".github/workflows/ci.yml",
			}
			want = append(want, buildFiles...)
			for _, w := range want {
				if _, ok := files[w]; !ok {
					t.Errorf("missing %s", w)
				}
			}
			for p, b := range files {
				if strings.Contains(string(b), "<no value>") {
					t.Errorf("%s contains <no value>", p)
				}
				if strings.HasPrefix(p, "go.") || strings.HasSuffix(p, ".go") {
					t.Errorf("Go file %s in a Java project", p)
				}
			}
			if o.Gradle() {
				if !bytes.Equal(files["gradlew"], gradlew) {
					t.Error("gradlew was changed; it must be copied as-is")
				}
				gradle := string(files["build.gradle.kts"])
				for _, w := range []string{
					`id("org.springframework.boot") version "` + testV.Java[versions.JavaSpringBoot] + `"`,
					"JavaLanguageVersion.of(" + testV.Java[versions.JavaLTS] + ")",
					"spring-boot-starter-log4j2", `module = "spring-boot-starter-logging"`,
					"springdoc-openapi-starter-webmvc-ui", `id("org.sonarqube") version "` + testV.Java[versions.JavaSonarGradle] + `"`,
				} {
					if !strings.Contains(gradle, w) {
						t.Errorf("build.gradle.kts missing %q", w)
					}
				}
				if (o.Database != "none") != strings.Contains(gradle, "spring-boot-starter-jdbc") {
					t.Errorf("build.gradle.kts jdbc dependency does not match database=%s", o.Database)
				}
				if (o.Database != "none") != strings.Contains(gradle, "spring-boot-starter-flyway") {
					t.Errorf("build.gradle.kts flyway does not match migrations for database=%s", o.Database)
				}
				if !strings.Contains(string(files["gradle/wrapper/gradle-wrapper.properties"]), "gradle-"+testV.Java[versions.JavaGradle]+"-bin.zip") {
					t.Error("gradle-wrapper.properties does not use the Gradle version")
				}
				for _, f := range []string{"README.md", "Dockerfile", ".gitlab-ci.yml", ".github/workflows/ci.yml"} {
					if strings.Contains(string(files[f]), "mvnw") {
						t.Errorf("%s of a Gradle project mentions mvnw", f)
					}
				}
			} else {
				if !bytes.Equal(files["mvnw"], mvnw) {
					t.Error("mvnw was changed; it must be copied as-is")
				}

				pom := string(files["pom.xml"])
				for _, w := range []string{
					"<version>" + testV.Java[versions.JavaSpringBoot] + "</version>",
					"<java.version>" + testV.Java[versions.JavaLTS] + "</java.version>",
					"spring-boot-starter-log4j2", "<artifactId>spring-boot-starter-logging</artifactId>",
					"springdoc-openapi-starter-webmvc-ui",
				} {
					if !strings.Contains(pom, w) {
						t.Errorf("pom.xml missing %q", w)
					}
				}
				if (o.Database != "none") != strings.Contains(pom, "spring-boot-starter-jdbc") {
					t.Errorf("pom.xml jdbc dependency does not match database=%s", o.Database)
				}
				if (o.Database != "none") != strings.Contains(pom, "spring-boot-starter-flyway") {
					t.Errorf("pom.xml flyway does not match migrations for database=%s", o.Database)
				}
			}
			if _, ok := files["src/main/resources/db/migration/V1__init.sql"]; ok != (o.Database != "none") {
				t.Errorf("V1__init.sql present = %v for database=%s", ok, o.Database)
			}
			if !o.Gradle() && !strings.Contains(string(files[".mvn/wrapper/maven-wrapper.properties"]), "apache-maven-"+testV.Java[versions.JavaMaven]) {
				t.Error("maven-wrapper.properties does not use the Maven version")
			}
			// Every Java file declares the package that matches its folder.
			for p, b := range files {
				if !strings.HasSuffix(p, ".java") {
					continue
				}
				dir := filepath.ToSlash(filepath.Dir(p))
				dir = strings.TrimPrefix(strings.TrimPrefix(dir, "src/main/java/"), "src/test/java/")
				want := "package " + strings.ReplaceAll(dir, "/", ".") + ";"
				if !strings.Contains(string(b), want) {
					t.Errorf("%s does not declare %q", p, want)
				}
			}
		})
	}
}

func TestGenerateJava_MvnwExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not tracked on Windows")
	}
	dir := t.TempDir()
	if _, err := Generate(javaOpts("layered", "none"), testV, dir, Flags{}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "mvnw"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o111 == 0 {
		t.Errorf("mvnw mode = %v, want executable", info.Mode())
	}

	o := javaOpts("layered", "none")
	o.Build = "gradle"
	dir = t.TempDir()
	if _, err := Generate(o, testV, dir, Flags{}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(dir, "gradlew")); err != nil || info.Mode()&0o111 == 0 {
		t.Errorf("gradlew: %v, %v; want executable", info, err)
	}
	jar, _ := fs.ReadFile(templateFS, "static/java/gradle-wrapper.jar")
	if got, _ := os.ReadFile(filepath.Join(dir, "gradle", "wrapper", "gradle-wrapper.jar")); !bytes.Equal(got, jar) {
		t.Error("gradle-wrapper.jar was not copied byte for byte")
	}
}

// javaVerify builds and tests a generated Java project with its wrapper.
func javaVerify(dir string, env []string) ([]byte, error) {
	bin, args := "mvnw", []string{"-B", "-q", "verify"}
	if _, err := os.Stat(filepath.Join(dir, "gradlew")); err == nil {
		bin, args = "gradlew", []string{"build"}
	}
	if runtime.GOOS == "windows" {
		bin = map[string]string{"mvnw": "mvnw.cmd", "gradlew": "gradlew.bat"}[bin]
	}
	cmd := exec.Command(filepath.Join(dir, bin), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		err = fmt.Errorf("%s %s: %w", bin, strings.Join(args, " "), err)
	}
	return out, err
}

// TestGeneratedJava_BuildAndTest runs ./mvnw verify (./gradlew build) on
// every Java combination. Needs a JDK matching the Java LTS version and network access;
// runs only with PROJGEN_E2E_JAVA=1 (PROJGEN_E2E_LATEST=1 uses the latest
// versions from the official sources).
func TestGeneratedJava_BuildAndTest(t *testing.T) {
	if os.Getenv("PROJGEN_E2E_JAVA") != "1" {
		t.Skip("set PROJGEN_E2E_JAVA=1 to build and test generated Java projects")
	}
	v := testV
	if os.Getenv("PROJGEN_E2E_LATEST") == "1" {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		got, err := versions.NewFetcher().Fetch(ctx)
		if err != nil {
			t.Fatalf("fetching latest versions: %v", err)
		}
		v = versions.Merge(testV, got)
	}
	t.Logf("java %v", v.Java)

	for _, o := range javaCombos() {
		t.Run(name(o), func(t *testing.T) {
			dir := t.TempDir()
			if _, err := Generate(o, v, dir, Flags{}); err != nil {
				t.Fatal(err)
			}
			if out, err := javaVerify(dir, nil); err != nil {
				t.Fatalf("%v\n%s", err, tail(out, 6000))
			}
		})
	}
}

func tail(b []byte, n int) []byte {
	if len(b) > n {
		return b[len(b)-n:]
	}
	return b
}

// TestGeneratedJava_RealDatabase runs ./mvnw verify on a Java project with
// migrations against real databases, so Flyway applies V1__init.sql
// (MigrationTests). Auth and Redis are on too: MigrationTests starts the
// whole application, so it must supply their settings itself and need
// nothing but the TEST_DATABASE_* variables. JDBC URLs come from PROJGEN_TEST_POSTGRES_JDBC and
// PROJGEN_TEST_MYSQL_JDBC, credentials from PROJGEN_TEST_DB_USER and
// PROJGEN_TEST_DB_PASSWORD. Needs PROJGEN_E2E_JAVA=1 and a matching JDK.
func TestGeneratedJava_RealDatabase(t *testing.T) {
	if os.Getenv("PROJGEN_E2E_JAVA") != "1" {
		t.Skip("set PROJGEN_E2E_JAVA=1 to build and test generated Java projects")
	}
	urls := map[string]string{
		"postgresql": os.Getenv("PROJGEN_TEST_POSTGRES_JDBC"),
		"mysql":      os.Getenv("PROJGEN_TEST_MYSQL_JDBC"),
	}
	for _, c := range []struct{ db, build string }{{"postgresql", ""}, {"mysql", ""}, {"postgresql", "gradle"}} {
		t.Run(c.db+"-"+c.build, func(t *testing.T) {
			if urls[c.db] == "" {
				t.Skipf("no JDBC URL for %s", c.db)
			}
			dir := t.TempDir()
			o := javaOpts("clean", c.db, "migrations", "auth", "redis")
			o.Build = c.build
			if _, err := Generate(o, testV, dir, Flags{}); err != nil {
				t.Fatal(err)
			}
			out, err := javaVerify(dir, []string{
				"TEST_DATABASE_URL=" + urls[c.db],
				"TEST_DATABASE_USER=" + os.Getenv("PROJGEN_TEST_DB_USER"),
				"TEST_DATABASE_PASSWORD=" + os.Getenv("PROJGEN_TEST_DB_PASSWORD")})
			if err != nil {
				t.Fatalf("%v\n%s", err, tail(out, 6000))
			}
			// Gradle keeps test output in its test results, not on the console.
			results, _ := filepath.Glob(filepath.Join(dir, "build", "test-results", "test", "*.xml"))
			for _, r := range results {
				b, _ := os.ReadFile(r)
				out = append(out, b...)
			}
			if !bytes.Contains(out, []byte("Migrating schema")) && !bytes.Contains(out, []byte("Successfully applied")) {
				t.Errorf("Flyway did not report applying migrations:\n%s", tail(out, 3000))
			}
		})
	}
}
