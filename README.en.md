# projgen

[![ci](https://github.com/MyagmardorjD/projgen/actions/workflows/ci.yml/badge.svg)](https://github.com/MyagmardorjD/projgen/actions/workflows/ci.yml)
[![e2e](https://github.com/MyagmardorjD/projgen/actions/workflows/e2e.yml/badge.svg)](https://github.com/MyagmardorjD/projgen/actions/workflows/e2e.yml)

English | [Монгол](README.md)

A tool that generates a working project skeleton from the technologies a developer picks: language, framework, architecture and database. It has a web UI and a CLI.

| Language | Framework | Build |
| --- | --- | --- |
| Go | Gin, Echo, Fiber, net/http | `go` |
| Java | Spring Boot (Log4j 2 JSON logging, Logback removed) | Maven Wrapper (`mvnw`, default) or Gradle Wrapper (`gradlew`, Kotlin DSL), JDK = latest LTS |

Both offer a Layered, Clean or Hexagonal layout and PostgreSQL, MySQL or no database.

## Install

With Go installed:

```bash
go install github.com/MyagmardorjD/projgen@latest
```

Without Go (a Java team, for example), download the archive for your platform from [Releases](https://github.com/MyagmardorjD/projgen/releases/latest): `projgen_<version>_windows_amd64.zip` for Windows, `.tar.gz` for Linux and macOS, amd64 or arm64. Extract it and put `projgen` on your PATH. `checksums.txt` lets you verify the download.

### macOS

Take the `darwin_arm64` archive on Apple Silicon (M1 and later) and `darwin_amd64` on Intel; `uname -m` prints `arm64` or `x86_64`:

```bash
tar -xzf projgen_<version>_darwin_arm64.tar.gz
xattr -d com.apple.quarantine projgen   # lifts the Gatekeeper block on files downloaded in a browser
sudo mv projgen /usr/local/bin/
```

Without the `xattr` step, macOS refuses to run it ("developer cannot be verified"). It isn't needed if you installed with `go install`.

The "Open in VS Code" button uses the `code` command. If that isn't on your PATH (VS Code → Command Palette → *Shell Command: Install 'code' command in PATH*), projgen opens Visual Studio Code from `/Applications` with `open -a`.

`projgen version` prints the version and says when a newer release is out (`--offline` skips the check). `projgen update` checks too.

### Releasing

Pushing a tag that starts with `v` runs `.github/workflows/release.yml`. It uses GoReleaser to create a GitHub release with binaries for Windows, Linux and macOS (amd64, arm64), checksums and a changelog:

```bash
git tag v0.2.0
git push origin v0.2.0
```

To try it locally without publishing: `goreleaser release --snapshot --clean` (output in `dist/`).

## Web UI

```bash
projgen serve
```

This opens `http://127.0.0.1:8090` in the browser. The page is in Mongolian; the button names are given below in English with the Mongolian label in italics. There you:

1. Pick the name, framework, architecture, database and extras. The files that will be generated show on the right as you go.
2. Click **Create on this computer** (*Компьютер дээр үүсгэх*) to generate into the chosen folder (default `~/source/repos`) and run `go mod tidy` and `git init`. You can then open it in VS Code or the file manager (Explorer on Windows, Finder on macOS).
3. Or click **Download ZIP** (*ZIP татах*) to get an archive.
4. **Update** (*Шинэчлэх*) checks the official sources for newer technology versions again.
5. In **Add entity** (*Entity нэмэх*), enter the project folder, the entity name and its fields (name, type, required; for a `ref`, the entity it refers to and optional). **Preview** (*Урьдчилан харах*) shows what would be created or changed without writing anything; **Add entity** writes it, the same as `projgen add entity` (Go and Java). After you create a project, its folder is filled in for you.
6. In **Add to an existing project** (*Байгаа төсөлд нэмэх*), enter the project folder to see its choices and the extras it can still add. **Extras** (*Нэмэлт*) works like `projgen add extra`, and **Add fields to an entity** (*Entity-д талбар нэмэх*) like `projgen add field` (a ref field takes the entity it refers to and `optional`). **Upgrade versions** (*Хувилбар шинэчлэх*) works like `projgen upgrade`. **Preview** shows what would be created or changed, and which files would conflict, without writing anything. On a conflict nothing is written unless you allow writing with conflict markers.

The server listens on `127.0.0.1` only. Every request must carry the token embedded in the page and the right Host, so other websites can't make it write files to your disk. Flags: `--port`, `--no-browser`, `--offline`.

## CLI

```bash
projgen new                          # asks questions
projgen new --config project.yaml    # reads the choices from a file (good for CI)
projgen new --dry-run                # only lists what would be generated
projgen list                         # every supported choice
projgen new --out D:\Work\my-api     # says where to create it
```

projgen asks where to create the project. Press Enter for `~/source/repos/<name>` (`C:\Users\<user>\source\repos\<name>` on Windows, `/Users/<user>/source/repos/<name>` on macOS). A `--config` run without `--out` uses the same folder.

Example `project.yaml`:

```yaml
name: order-service
module: github.com/MyagmardorjD/order-service
language: go
framework: gin            # gin | echo | fiber | nethttp
architecture: clean       # layered | clean | hexagonal
database: postgresql      # postgresql | mysql | none
extras: [docker, docker-compose, gitlab-ci, swagger, migrations]   # + github-actions, auth, observability, redis, sonarqube, tp-logger, qpay, bonum, golomt
```

`migrations` (with a database): the app runs its migrations on start. Go embeds `migrations/*.sql` in the binary and applies them with golang-migrate; Java applies `db/migration/V*.sql` with Flyway. Set `MIGRATE_ON_START=false` to turn it off. Migrations from `projgen add entity` also run on the next start.

| Extra | Go | Java (Spring Boot) |
| --- | --- | --- |
| `auth` | All of `/api/v1/*` requires `Authorization: Bearer <JWT>` (HS256, `sub` and `exp` required, `JWT_SECRET` at least 32 bytes, optional `JWT_ISSUER`/`JWT_AUDIENCE`). Uses golang-jwt; adds `GET /api/v1/me` and a development token tool: `go run ./cmd/token -sub alice` | Spring Security resource server (`SecurityConfig`), `MeController`, `ServerTests` against a real server |
| `observability` | `GET /metrics` (Prometheus: `http_request_duration_seconds{method,route,status}` plus the Go runtime), an OpenTelemetry span per request (continues `traceparent`), `trace_id`/`span_id` in the logs. Exports over OTLP/HTTP when `OTEL_EXPORTER_OTLP_ENDPOINT` is set | Actuator + Micrometer: `GET /metrics`, OpenTelemetry tracing (exported when `TRACING_EXPORT_ENABLED=true`), `trace_id`/`span_id` in the logs |
| `redis` | A `cache` package (go-redis: JSON `Get`/`Set`/`Delete`, TTL, a service-name key prefix); `/health` pings Redis; tests that use `TEST_REDIS_URL` | Spring Data Redis + `@EnableCaching` (`@Cacheable`, `CACHE_TTL`); `/health` pings Redis |
| `sonarqube` | `sonar-project.properties` (project key = project name, `sonar.sources`/`sonar.tests`, `*_test.go` excluded from sources, `sonar.go.coverage.reportPaths=coverage.out`); CI runs `go test -coverprofile=coverage.out` | JaCoCo in `pom.xml` (`./mvnw verify` → `target/site/jacoco/jacoco.xml`), plus `sonar.projectKey` and `sonar.coverage.jacoco.xmlReportPaths`. Gradle: the `jacoco` and `org.sonarqube` plugins (`./gradlew build` → `build/reports/jacoco/test/jacocoTestReport.xml`) |

`/health` and `/metrics` stay public. Secrets have no defaults (docker-compose also requires `JWT_SECRET` from `.env`). With docker-compose, a `redis` service is added.

### TechPartners libraries (Go only)

Extras for the Go libraries of [techpartners-asia](https://github.com/techpartners-asia). Their versions are checked on proxy.golang.org like any other module (`projgen update`). Choosing one for a Java project is an error. The web UI marks them "Go only" (*Зөвхөн Go*) and disables them when Java is picked; `projgen new` doesn't offer them for Java projects.

| Extra | Module | What you get |
| --- | --- | --- |
| `tp-logger` | `github.com/techpartners-asia/logger-go` | The `logger` package runs on logger-go with the same API (`*slog.Logger`, `FromContext`, `request_id`). JSON fields: `@timestamp`, `level`, `message`, `service`, `env`, `logger`. Secret fields such as `password`, `token`, `authorization` and `card_number` become `[REDACTED]`. Part of the `techpartners-go` preset |
| `qpay` | `github.com/techpartners-asia/qpay-go` (`qpay_v2`) | `payment.NewQPay(cfg.QPay)`; `Authorize(ctx)` logs in or refreshes the token. `QPAY_USERNAME`, `QPAY_PASSWORD`, `QPAY_CALLBACK_URL` and `QPAY_INVOICE_CODE` are required; `QPAY_ENDPOINT` defaults to the sandbox; `QPAY_MERCHANT_ID` is optional |
| `bonum` | `github.com/techpartners-asia/bonum-go` | `payment.NewBonum(cfg.Bonum)` → `*bonum.Client` (manages its own token). `BONUM_ENV` (`sandbox`/`production`), `BONUM_APP_SECRET` and `BONUM_TERMINAL_ID` are required; `BONUM_CHECKSUM_KEY` for webhook checks is optional |
| `golomt` | `github.com/techpartners-asia/golomt-api-go` (`ecommerce`, `socialpay`) | `payment.NewGolomt(cfg.Golomt)` → eCommerce and SocialPay clients. Give all the values of at least one: `GOLOMT_ECOMMERCE_SECRET` + `GOLOMT_ECOMMERCE_TOKEN` (`GOLOMT_ECOMMERCE_URL` has a default), or `GOLOMT_SOCIALPAY_URL` + `GOLOMT_SOCIALPAY_TERMINAL` + `GOLOMT_SOCIALPAY_SECRET`. One left unset is `nil` |

The payment clients live in a `payment` package (`internal/payment` for layered and clean, `internal/adapters/payment` for hexagonal) and `cmd/server` builds them from the configuration on start. A missing required variable stops the app from starting. Secrets are empty in `.env.example`, required from `.env` in docker-compose, and never written to code or logs. The generated tests need no network (QPay is faked with `httptest`).

With `sonarqube` plus `github-actions` or `gitlab-ci`, CI gets a SonarQube scan step (GitHub: `SonarSource/sonarqube-scan-action` / `sonar-maven-plugin` / `./gradlew sonar`; GitLab: a `sonarqube` job in the `analyze` stage). The server URL and token are read only from CI secrets; no generated file ever contains a token:

- GitHub: repository secret `SONAR_TOKEN`, and `SONAR_HOST_URL` as a repository variable (or secret).
- GitLab: CI/CD variables `SONAR_HOST_URL` and `SONAR_TOKEN` (masked).

Without `SONAR_TOKEN` the scan step is skipped and CI still passes. On SonarQube, create a project whose key is the project name and generate a token. The generated project's `README.md` explains how to scan from your own machine in its "SonarQube" section (Go: the `sonarsource/sonar-scanner-cli` docker image; Java: `./mvnw verify org.sonarsource.scanner.maven:sonar-maven-plugin:sonar` or `./gradlew build sonar`).

For a Java project:

```yaml
name: order-service
module: com.techpartners.orderservice   # Java base package
language: java
framework: spring-boot
architecture: clean
database: postgresql
build: gradle                            # maven (default) | gradle
```

With `build: gradle`, the project gets `build.gradle.kts`, `settings.gradle.kts` and `gradlew` (plus `gradle/wrapper/`) instead of `pom.xml` and `mvnw`. The dependencies are the same (versions managed by the Spring Boot BOM, Logback excluded from every configuration), and the Dockerfile, GitHub Actions, GitLab CI and the project's README use `./gradlew build` / `bootRun` / `bootJar`. `./gradlew build` writes `build/libs/<name>-0.1.0.jar` (only the executable jar). Changing `TEST_DATABASE_URL` reruns the tests instead of Gradle reporting them up to date. `projgen new` asks for the build tool when you pick Java, and the web UI shows a Build section. `projgen add entity`, `add field` and `add extra` work the same with both.

Every generated project has `/health` (with a database ping), an example `/api/v1/hello` endpoint, JSON logging with a request_id, configuration read from the environment, graceful shutdown and unit tests.

In Java projects, `RequestIdFilter` calls `ThreadContext.put("request_id", ...)` for each request and `ThreadContext.clearAll()` afterwards. Log4j 2's `JsonTemplateLayout` writes JSON with `@timestamp`, `level`, `message`, `service`, `env`, `request_id` and `logger`. Logback is excluded in `pom.xml`. Choosing Swagger adds springdoc (`/swagger-ui.html`).

## Presets (team standards)

A preset is a named YAML file holding the language, framework, layout, database, extras and module prefix. Teams use them to start every service on the same stack.

```bash
projgen preset list                                   # all presets
projgen new --preset techpartners-go                  # asks only the name, module and location
projgen new --preset techpartners-java --name pay-api # asks nothing
projgen preset save backend-go --from project.yaml --description "Backend team Go standard"
```

The first question of `projgen new` is which preset to use (Enter = choose everything yourself). The web UI has a preset list at the top and a "save as preset" section at the bottom.

Presets load from three places. When names clash, a later row wins over an earlier one:

| Source | Where | Example |
| --- | --- | --- |
| Built-in | inside projgen | `techpartners-go` (with logger-go), `techpartners-java` (both with migrations), `go-minimal` |
| Team | folders listed in `PROJGEN_PRESETS` (separated by `;`, or `:` on Linux and macOS) | a cloned team repo, a shared drive |
| User | `<config folder>/projgen/presets` (see below) | saved with `projgen preset save` |

The config folder (saved presets, the version cache) depends on the OS:

| OS | Folder |
| --- | --- |
| Windows | `%APPDATA%\projgen` |
| macOS | `~/Library/Application Support/projgen` |
| Linux | `$XDG_CONFIG_HOME/projgen` (default `~/.config/projgen`) |

macOS doesn't use `~/.config`. `projgen preset list` prints the user preset folder.

Example preset file (`backend-go.yaml`):

```yaml
name: backend-go
description: Backend team Go standard
language: go
framework: echo
architecture: hexagonal
database: postgresql
extras: [docker, docker-compose, gitlab-ci]
module_prefix: gitlab.techpartners.asia/backend   # module = <prefix>/<name>
```

To share presets with a team, put the files in one git repo; each member clones it and adds that folder to `PROJGEN_PRESETS`. An invalid preset file is skipped with a warning.

### Default module prefix

Without a preset, or with a preset that has no `module_prefix`, the module prefix comes from the environment:

| Variable | Default | Example → `pay-api` |
| --- | --- | --- |
| `PROJGEN_GO_MODULE_PREFIX` | `github.com/MyagmardorjD` | `gitlab.example.com/backend` → `gitlab.example.com/backend/pay-api` |
| `PROJGEN_JAVA_PACKAGE_PREFIX` | `com.techpartners` | `mn.example` → `mn.example.payapi` |

```bash
export PROJGEN_GO_MODULE_PREFIX=gitlab.example.com/backend   # add to ~/.bashrc or ~/.zshrc
setx PROJGEN_GO_MODULE_PREFIX gitlab.example.com/backend     # Windows
```

It is used for the default answer in `projgen new`, for `--preset NAME --name NAME`, and for the module field in the web UI. A preset's `module_prefix` wins over it. If a prefix gives an invalid module (a space, or a Java keyword, for example), `projgen new` names the variable before asking anything.

## Adding entities (CRUD)

In a generated project's folder:

```bash
projgen add entity Product name:string:required description:text price:decimal weight:float stock:int active:bool released_at:time
```

Works for Go and Java projects. A field is `name:type` or `name:type:required` (required applies to string and text). Types: `string` (255 characters), `text`, `int`, `int64`, `float`, `decimal`, `bool`, `time` and `ref` (see below). `id`, `created_at` and `updated_at` are added automatically. Migration versions don't clash even when you add several entities within one second.

Use `decimal`, not `float`, for money: `float` can't hold `0.1 + 0.2` exactly. `decimal` is a `NUMERIC(19,4)` column, a `json.Number` in Go (it keeps the number as text, so no digit is lost and no extra library is needed) and a `BigDecimal` in Java. It takes up to 15 digits before the point and 4 after. JSON input can be a number (`9.5`) or a string (`"9.5"`); output is always a number with 4 places (`9.5000`). A missing value becomes `0.0000`. Too many digits, or the `1e3` form, gets a `422`.

projgen reads the language, layout, framework and database from `project.yaml` and generates code that fits that layout. In Go projects:

| File | Contents |
| --- | --- |
| domain `product.go` | `Product`, `ProductInput` with validation, the `ProductRepository` interface |
| service `product_service.go` + test | Business rules, paging (default 20, at most 100) |
| repository `product_repository.go` | PostgreSQL/MySQL SQL, or in memory without a database |
| repository `product_repository_test.go` | With `TEST_DATABASE_URL`, migrates a real database and checks CRUD |
| http `product_handler.go` + test | `POST/GET /api/v1/products`, `GET/PUT/DELETE /api/v1/products/{id}` |
| `migrations/<date>_create_products.up.sql` / `.down.sql` | Create / drop the table |

The new entity is wired in automatically before the `// projgen:` marker lines in `router.go` and `main.go`. For older projects without the markers, projgen prints what to add by hand. Generating an entity that already exists needs `--force`.

In Java (Spring Boot) projects:

| File | Contents |
| --- | --- |
| domain `Product.java`, `ProductInput.java`, `ProductRepository.java` | Records (`snake_case` JSON), validation, the repository interface |
| domain `NotFoundException.java`, `ValidationException.java` | Created once for all entities |
| service `ProductService.java` + test | Business rules, paging (default 20, at most 100) |
| repository `JdbcProductRepository.java` | PostgreSQL/MySQL with `JdbcClient`, or `InMemoryProductRepository` without a database |
| repository `JdbcProductRepositoryTest.java` | With `TEST_DATABASE_URL` (JDBC), checks CRUD on a real database. A database that holds another project's (or an older) migration history is cleaned with Flyway and migrated again, so point it only at a test database |
| web `ProductController.java` + MockMvc test | The same endpoints as Go |
| web `EntityExceptionHandler.java` | Returns `404` / `422` / `400` ahead of `ApiExceptionHandler` |
| `db/migration/V<date>__create_products.sql` | Flyway migration (applied on start with `migrations`) |

Spring's component scan picks everything up, so there's nothing to wire by hand. Names that are Java keywords (`class`, `new`, …) or clash with classes such as `String` or `List` are rejected. Empty number and bool fields become 0/false; `time` fields must be sent.

Error responses (the same in both languages): `422` for failed validation, `404` when not found, `400` for a bad id or JSON, and `409` when a record can't be deleted because other records refer to it.

### Adding fields to an existing entity

```bash
projgen add field Product sku:string:required stock:int
projgen add field Category parent:ref:Category:optional
```

Works for Go and Java projects. projgen reads the entity's current fields from its migrations (from the `ProductInput` type in projects without a database). It renders the entity's files with the old and with the new fields, and three-way merges the difference into the files on disk with `git merge-file`, like `projgen add extra`. Your edits are kept. Tests check that the result matches adding the entity with all its fields from the start.

| What | How |
| --- | --- |
| Migration | `<date>_add_sku_stock_to_products.up.sql` / `.down.sql` (Java: `V<date>__add_..._to_products.sql`): one `ALTER TABLE ... ADD COLUMN ...` |
| Existing rows | `NOT NULL` columns get a default: `''` for text, `0` for numbers, `false`, the current time for `time` |
| `ref` | Only `:optional` (existing rows have nothing to refer to). A ref to another entity updates the `New...Service(...)` line in `main.go` |
| Conflicts | If you changed the lines where a new field goes, nothing is written; `--force` writes them with `<<<<<<< project` / `>>>>>>> projgen` markers |

Other entities' repository tests keep inserting their parent rows with the old columns (the new columns take their defaults). In Go projects from older projgen versions, the repository test runs every `.down.sql` to reset the database; fix `open<Entity>TestDB` by hand to skip `*_add_*.down.sql` (new projects already do).

### Relations between entities (`ref`)

```bash
projgen add entity Customer name:string:required
projgen add entity Order total:decimal customer:ref          # refers to Customer
projgen add entity Post title:string author:ref:Person      # when the field name differs from the entity
projgen add entity Category name:string parent:ref:Category:optional   # refers to itself (a tree)
projgen add entity Ticket title:string assignee:ref:Person:optional    # may be empty
```

`customer:ref` creates a `customer_id` column and JSON field (required; write it without `_id`). The referenced entity must already exist in the project. What you get (Go and Java):

| What | How |
| --- | --- |
| Migration | `FOREIGN KEY (customer_id) REFERENCES customers (id)`. On PostgreSQL, an index on `customer_id` (MySQL creates one itself) |
| Create, update | The service checks that the `Customer` exists. If not: `422 customer_id: customer 42 does not exist` |
| List | `GET /api/v1/orders?customer_id=5` returns that customer's records. A bad value gets `400` |
| Deleting a parent | If records refer to it, the database refuses and the API returns `409 Conflict` |
| Tests | Service and handler tests replace the parent with a stub (Go) or a Mockito mock (Java). Repository tests seed parent rows read from the migrations |

In Go, `main.go` wires it as `deps.Orders = ...NewOrderService(..., deps.Customers)`. In projects generated before refs existed, `errors.go`, `entity_helpers.go` and the parent repository are patched to return `409`; when that isn't possible, projgen prints the manual steps. In Java, `EntityExceptionHandler` gains `DataIntegrityViolationException` → `409`.

#### Optional refs (`:optional`)

Ending a ref with `:optional` (`assignee:ref:Person:optional`) lets the link be empty:

| What | How |
| --- | --- |
| Column, type | `assignee_id BIGINT` (no `NOT NULL`). `*int64` in Go, `Long` in Java. Missing or `null` in JSON means no link |
| Validation | The parent is checked only when a value is given. `0` or negative gets `422` |
| Deleting a parent | `ON DELETE SET NULL`: the delete goes through and the children's `assignee_id` becomes `null` (no `409`) |

An entity can refer to itself only with `:optional` (`parent:ref:Category:optional`); otherwise the first record could never be created. The service then checks with its own repository, so `main.go` needs no extra wiring. Updates can't create a cycle: making a record its own parent, or a parent of one of its ancestors, gets `422 parent_id: a category cannot be its own ancestor`. `GET /api/v1/categories?parent_id=5` returns the direct children of 5.

Limits: in projects without a database (in memory), deleting a parent always succeeds and the children keep the old id. There's no way yet to filter for records without a parent (`null`).

## Adding extras to an existing project

When a project needs an extra after it was generated, run this in its folder:

```bash
projgen add extra redis auth
projgen add extra docker docker-compose github-actions --dir ../order-service
```

Works for Go and Java projects. projgen renders the project twice with the same versions, once with its current extras and once with the new ones, and three-way merges the difference (what the extra changes) into the files on disk with `git merge-file`. Entities you added and your own edits are kept. `git` must be installed.

| Case | What happens |
| --- | --- |
| New file (`Dockerfile`, `internal/cache/cache.go`, …) | Created. If a different file with that name exists, it is left alone and reported as a conflict |
| Parts you didn't edit | The extra's changes go straight in |
| Both an entity and the extra added lines before a `// projgen:` marker | Both are kept (the extra's first, then the entity's), exactly as in a freshly generated project |
| A new field changed gofmt's alignment in a Go file | Not a conflict: merged without alignment, then gofmt'd |
| `go.mod` | Only the missing `require`s are added; your versions and other lines stay. Run `go mod tidy` afterwards |
| You edited lines the extra also changes | A conflict: nothing is written and the files are listed. `--force` writes the conflicting files with `<<<<<<< project` / `>>>>>>> projgen` markers |
| Windows (CRLF) line endings | Kept |

Files are never deleted. Commit first, then review with `git diff`. `docker-compose` needs `docker`, so add them together (`projgen add extra docker docker-compose`). When you add `migrations` to a Java project, the JDBC repository tests generated earlier still create their tables from the migration scripts (they keep working). If you used to apply migrations by hand, mark them as applied, or set `MIGRATE_ON_START=false`, so they don't run again on start.

To take extras out again:

```bash
projgen remove extra redis auth
```

The changes the extras made to shared files are merged out the same three-way way, so your edits and entities stay. Files only those extras generated (`internal/cache/`, `SecurityConfig.java`, …) are deleted if you didn't change them, and kept and listed if you did; folders left empty go too. `docker` can't be removed while `docker-compose` is there. Removing `migrations` from a Java project switches the entities' JDBC repository tests to set up their tables from the migration scripts, without Flyway. In Go projects, `go mod tidy` afterwards drops the modules no longer needed. The web UI's **Add to an existing project** card has remove buttons in its extras section.

Tests check that `projgen add extra` adds an extra exactly as a freshly generated project would have it, and that `projgen remove extra` gives exactly the project generated without it: Go and Java (Maven and Gradle) combinations, for every extra, with and without entities.

## Technology versions

Generated projects use the latest versions from the official sources:

| What | Source | Which version |
| --- | --- | --- |
| Go (go.mod, Dockerfile, CI) | go.dev/dl | Latest stable |
| Gin, Echo, Fiber, pgx, MySQL driver | proxy.golang.org | `@latest` |
| PostgreSQL image | Docker Hub (official) | Latest `<major>-alpine` (not beta) |
| MySQL image | Docker Hub (official) | The version the `lts` tag points to |
| actions/checkout, actions/setup-go | GitHub releases | Latest major (`v7`, …) |
| Java LTS | api.adoptium.net | Latest LTS |
| Spring Boot, Maven, Maven Wrapper, springdoc, JaCoCo | Maven Central | Latest stable |
| Gradle | services.gradle.org | Current release |
| SonarQube Gradle plugin (`org.sonarqube`) | Gradle Plugin Portal | Latest stable |

```bash
projgen update     # check and update now
projgen versions   # show the versions that will be used
projgen new --offline   # don't check; use the saved versions
```

`projgen new` checks automatically when the saved versions are older than 24 hours. They are saved in `versions.json` in the config folder (Windows: `%APPDATA%\projgen`, macOS: `~/Library/Application Support/projgen`, Linux: `~/.config/projgen`). Without internet access, projgen uses the saved versions or the ones built into the binary and prints a warning.

### Upgrading an existing project (`projgen upgrade`)

Moves a project generated earlier to these versions:

```bash
projgen upgrade --dry-run    # only lists the changes
projgen upgrade              # updates go.mod, Dockerfile, docker-compose, CI, pom.xml / build.gradle.kts and the wrappers
```

projgen renders the project with a unique placeholder for each version and turns every line holding one into a pattern (for example `FROM golang:(…)-alpine AS build`). Lines of the project's files that match a pattern get the newer version. So:

- Only version lines change; your edits, entities and other lines are left alone. A generic line such as `<version>0.1.0</version>` in `pom.xml` is told apart by the line before it (`spring-boot-starter-parent`).
- Versions never go down (`go 1.27.3` is not older than `1.27`), and never to a pre-release.
- A version line you changed (a `FROM` with another image, say) is left as is and listed.
- It doesn't need to know which versions the project started with, so it works on projects from older projgen releases too. CRLF line endings are kept.

Then run `go mod tidy && go test ./...` (Java: `./mvnw verify` or `./gradlew build`). A new major version may need code changes, so review with `git diff`. The web UI has an **Upgrade versions** (*Хувилбар шинэчлэх*) section in **Add to an existing project**.

## Adding a framework

1. Add it to `Frameworks` in `internal/options/options.go`.
2. Write `internal/generator/templates/http/<name>.go.tmpl` (`Deps`, `NewRouter`, `Serve`).
3. If needed, extend the `do` helper in `router_test.go.tmpl`.
4. Add a combination with the new framework to `goldenCases` in `internal/entity/golden_test.go` and generate its snapshot (see below).

## Tests

```bash
go test ./...                          # fast tests
PROJGEN_E2E=1 go test ./internal/generator -run BuildAndTest -timeout 30m
```

The second generates each of the 36 combinations and runs `go mod tidy`, `go vet` and `go test` on it (needs internet). Add `PROJGEN_E2E_LATEST=1` to test with the latest versions from the official sources instead of the ones built into the binary.

### Fuzz tests

The functions that read user input have fuzz tests. `go test ./...` runs their seeds, and the e2e workflow searches for new inputs every week:

| Test | What it checks |
| --- | --- |
| `FuzzValidate`, `FuzzRender` (`internal/generator`) | Every choice `Validate` accepts renders, and every Go file is valid Go; every valid name gives a valid default module |
| `FuzzParse` (`internal/entity`) | Entity and column names are plain SQL names; fields read back through `String()` |
| `FuzzReadBack` (`internal/entity`) | The fields `projgen add field` reads match the ones the entity was generated with (Go, Java, with and without a database) |
| `FuzzKeepInsertions` (`internal/merge`) | Resolving conflicts never loses or invents lines |

```bash
go test ./internal/entity -run '^$' -fuzz FuzzReadBack -fuzztime 1m
```

A failing input is saved in `testdata/fuzz/<Test>/`; fix the bug and commit that file so it stays as a seed.

### Snapshot (golden) tests

`go test ./...` generates projects for 6 combinations (4 frameworks, 3 layouts, 3 databases, Go and Java, every extra), adds the `Product` and `order_item` entities, and compares every file with the copy in `internal/entity/testdata/golden/`. When a template changes, it shows which line of which file changed. For an intended change, update the snapshots, review the diff and commit:

```bash
go test ./internal/entity -run Golden -update
git diff internal/entity/testdata
```

Snapshots don't depend on technology versions (they are replaced with placeholders such as `v0.0.0-golden`), so `projgen update` and Dependabot don't change them. Migration timestamps are replaced with sequence numbers (`00000000000001_init.up.sql`). Every file ends in `.golden`, so git and other tools ignore the `.gitignore`, `go.mod`, `pom.xml` and similar files inside.

### CI (GitHub Actions)

| Workflow | When | What it does |
| --- | --- | --- |
| `ci.yml` | Every push and PR | gofmt, go vet, go test (Ubuntu + Windows), race detector |
| `e2e.yml` | Mondays 09:00 (Ulaanbaatar), when the generator changes, by hand | Checks the 36 combinations with and without entities on the latest versions. Adds every extra with `projgen add extra` to 4 Go projects with entities, then builds and tests them. Checks the generated repositories on real PostgreSQL and MySQL. Runs `mvnw verify` on 9 Java combinations and `gradlew build` on 3 (with and without entities), and the Java JDBC repositories on real databases. Opens an issue when something breaks |
| Dependabot | Weekly | PRs that update projgen's Go dependencies and the Actions versions |
