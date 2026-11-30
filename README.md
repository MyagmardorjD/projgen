# projgen

[![ci](https://github.com/MyagmardorjD/projgen/actions/workflows/ci.yml/badge.svg)](https://github.com/MyagmardorjD/projgen/actions/workflows/ci.yml)
[![e2e](https://github.com/MyagmardorjD/projgen/actions/workflows/e2e.yml/badge.svg)](https://github.com/MyagmardorjD/projgen/actions/workflows/e2e.yml)

[English](README.en.md) | Монгол

Хөгжүүлэгчийн сонгосон технологиор (хэл, framework, архитектур, өгөгдлийн сан) шууд ажилладаг төслийн суурийг үүсгэдэг хэрэгсэл. Вэб интерфейс болон CLI-тэй.

| Хэл | Framework | Build |
| --- | --- | --- |
| Go | Gin, Echo, Fiber, net/http | `go` |
| Java | Spring Boot (Log4j 2 JSON logging, Logback хасагдсан) | Maven Wrapper (`mvnw`, анхдагч) эсвэл Gradle Wrapper (`gradlew`, Kotlin DSL), JDK = хамгийн сүүлийн LTS |

Хоёулаа Layered / Clean / Hexagonal бүтэц, PostgreSQL / MySQL / DB-гүй сонголттой.

## Суулгах

Go суулгасан бол:

```bash
go install github.com/MyagmardorjD/projgen@latest
```

Go-гүй бол (жишээ нь Java баг) [Releases](https://github.com/MyagmardorjD/projgen/releases/latest) хуудаснаас өөрийн платформын архивыг (Windows: `projgen_<хувилбар>_windows_amd64.zip`, Linux/macOS: `.tar.gz`, amd64/arm64) татаж задлаад `projgen`-ийг PATH-д хийнэ. `checksums.txt`-ээр шалгаж болно.

### macOS

Apple Silicon (M1 болон шинэ) бол `darwin_arm64`, Intel бол `darwin_amd64` архивыг авна (`uname -m` нь `arm64` эсвэл `x86_64` гэж хэвлэнэ):

```bash
tar -xzf projgen_<хувилбар>_darwin_arm64.tar.gz
xattr -d com.apple.quarantine projgen   # браузераар татсан бол Gatekeeper-ийн хоригийг арилгана
sudo mv projgen /usr/local/bin/
```

`xattr` хийхгүй бол macOS "developer cannot be verified" гэж ажиллуулахгүй. `go install`-ээр суулгасан бол хэрэггүй.

VS Code-оор нээх товч `code` командыг ашиглана. Түүнийг PATH-д нэмээгүй бол (VS Code → Command Palette → *Shell Command: Install 'code' command in PATH*) `/Applications` дахь Visual Studio Code-ыг `open -a`-аар нээнэ.

`projgen version` нь хувилбараа хэвлэж, шинэ release гарсан бол мэдэгдэнэ (`--offline` бол шалгахгүй). `projgen update` ч мөн шалгана.

### Release гаргах

`v` угтвартай tag push хийхэд `.github/workflows/release.yml` GoReleaser-ээр Windows, Linux, macOS (amd64, arm64)-ийн binary, checksum, changelog-той GitHub release үүсгэнэ:

```bash
git tag v0.2.0
git push origin v0.2.0
```

Нийтлэхгүйгээр локалаар шалгах: `goreleaser release --snapshot --clean` (үр дүн `dist/`-д).

## Вэб интерфейс

```bash
projgen serve
```

Браузерт `http://127.0.0.1:8090` нээгдэнэ. Тэнд:

1. Нэр, framework, архитектур, өгөгдлийн сан, нэмэлтүүдээ сонгоно. Үүсэх файлууд баруун талд шууд харагдана.
2. **Компьютер дээр үүсгэх** дарвал сонгосон хавтсанд (анхдагч `~/source/repos`) үүсгээд `go mod tidy`, `git init` хийнэ. Дараа нь VS Code эсвэл файлын менежерээр (Windows: Explorer, macOS: Finder) нээж болно.
3. Эсвэл **ZIP татах** дарж архиваар авна.
4. **Шинэчлэх** нь технологийн хувилбаруудыг албан ёсны эх сурвалжаас дахин шалгана.
5. **Entity нэмэх** хэсэгт төслийн хавтас, entity-ийн нэр, талбаруудыг (нэр, төрөл, required; `ref` бол заах entity, optional) оруулна. **Урьдчилан харах** нь юу үүсэх, юу өөрчлөгдөхийг юу ч бичихгүйгээр харуулна; **Entity нэмэх** нь `projgen add entity`-тэй ижлээр (Go, Java аль алинд) бичнэ. Төсөл үүсгэсний дараа хавтас нь автоматаар бөглөгдөнө.
6. **Байгаа төсөлд нэмэх** хэсэгт төслийн хавтсаа оруулахад төслийн сонголт, нэмж болох нэмэлтүүд гарна. **Нэмэлт** нь `projgen add extra`, **Entity-д талбар нэмэх** нь `projgen add field`-тэй ижил (ref талбарт заах entity, `optional`-ыг сонгоно). **Хувилбар шинэчлэх** нь `projgen upgrade`-тэй ижил. **Урьдчилан харах** нь юу үүсэх, өөрчлөгдөх, аль файл зөрчилтэй болохыг юу ч бичихгүйгээр харуулна. Зөрчил гарвал юу ч бичихгүй; зөвшөөрвөл зөрчлийн тэмдэгтэй бичнэ.

Сервер зөвхөн `127.0.0.1` дээр сонсоно. Өөр вэбсайт таны дискэнд файл бичүүлэхээс хамгаалж, хүсэлт бүр хуудсанд суулгасан токен болон Host-ыг шалгадаг. `--port`, `--no-browser`, `--offline` flag-тай.

## CLI

```bash
projgen new                          # асуулт асууж сонгуулна
projgen new --config project.yaml    # файлаас уншина (CI-д тохиромжтой)
projgen new --dry-run                # юу үүсэхийг л харуулна
projgen list                         # дэмжигдэх бүх сонголт
projgen new --out D:\Work\my-api     # хаана үүсгэхийг шууд заана
```

Төслийг хаана үүсгэхийг асууна. Enter дарвал `~/source/repos/<нэр>` (Windows дээр `C:\Users\<хэрэглэгч>\source\repos\<нэр>`, macOS дээр `/Users/<хэрэглэгч>/source/repos/<нэр>`) дотор үүснэ. `--config`-оор ажиллуулахад ч `--out` өгөөгүй бол мөн энэ хавтас руу үүснэ.

`project.yaml` жишээ:

```yaml
name: order-service
module: github.com/MyagmardorjD/order-service
language: go
framework: gin            # gin | echo | fiber | nethttp
architecture: clean       # layered | clean | hexagonal
database: postgresql      # postgresql | mysql | none
extras: [docker, docker-compose, gitlab-ci, swagger, migrations]   # + github-actions, auth, observability, redis, sonarqube, tp-logger, qpay, bonum, golomt
```

`migrations` (DB сонгосон үед): асахдаа migration-ийг автоматаар ажиллуулна. Go: `migrations/*.sql`-ийг binary-д суулгаж golang-migrate-ээр, Java: `db/migration/V*.sql`-ийг Flyway-ээр. `MIGRATE_ON_START=false` гэж унтраана. `projgen add entity`-ийн migration ч дараагийн асалтад автоматаар ажиллана.

| Нэмэлт | Go | Java (Spring Boot) |
| --- | --- | --- |
| `auth` | `/api/v1/*` бүхэлдээ `Authorization: Bearer <JWT>` шаардана (HS256, `sub`+`exp` заавал, `JWT_SECRET` ≥ 32 байт, `JWT_ISSUER`/`JWT_AUDIENCE` сонголттой). golang-jwt, `GET /api/v1/me`, хөгжүүлэлтийн token: `go run ./cmd/token -sub alice` | Spring Security resource server (`SecurityConfig`), `MeController`, бодит сервер дээрх `ServerTests` |
| `observability` | `GET /metrics` (Prometheus: `http_request_duration_seconds{method,route,status}` + Go runtime), хүсэлт бүрт OpenTelemetry span (`traceparent` үргэлжилнэ), логт `trace_id`/`span_id`. `OTEL_EXPORTER_OTLP_ENDPOINT` өгвөл OTLP/HTTP-ээр илгээнэ | Actuator + Micrometer: `GET /metrics`, OpenTelemetry tracing (`TRACING_EXPORT_ENABLED=true` үед илгээнэ), логт `trace_id`/`span_id` |
| `redis` | `cache` пакет (go-redis: JSON `Get`/`Set`/`Delete`, TTL, үйлчилгээний нэрийн угтвар), `/health` Redis-ийг ping хийнэ, `TEST_REDIS_URL`-тэй тест | Spring Data Redis + `@EnableCaching` (`@Cacheable`, `CACHE_TTL`), `/health` Redis-ийг ping хийнэ |
| `sonarqube` | `sonar-project.properties` (project key = төслийн нэр, `sonar.sources`/`sonar.tests`, `*_test.go`-г эх кодоос хасна, `sonar.go.coverage.reportPaths=coverage.out`); CI `go test -coverprofile=coverage.out` ажиллуулна | `pom.xml`-д JaCoCo plugin (`./mvnw verify` → `target/site/jacoco/jacoco.xml`) болон `sonar.projectKey`, `sonar.coverage.jacoco.xmlReportPaths`. Gradle: `jacoco`, `org.sonarqube` plugin (`./gradlew build` → `build/reports/jacoco/test/jacocoTestReport.xml`) |

`/health` болон `/metrics` нийтэд нээлттэй хэвээр. Нууц утгуудад анхдагч утга байхгүй (docker-compose ч `JWT_SECRET`-ийг `.env`-ээс шаардана). docker-compose сонгосон бол `redis` service нэмэгдэнэ.

### TechPartners сангууд (зөвхөн Go)

[techpartners-asia](https://github.com/techpartners-asia)-ийн Go сангуудыг нэмэлтээр сонгоно. Хувилбарыг бусад модулийн адил proxy.golang.org-оос шалгана (`projgen update`). Java төсөлд сонговол алдаа заана. Вэб хуудсанд эдгээр нь "Зөвхөн Go" тэмдэгтэй, Java сонгоход идэвхгүй болно; `projgen new` Java төсөлд тэднийг санал болгохгүй.

| Нэмэлт | Модуль | Үүсэх зүйл |
| --- | --- | --- |
| `tp-logger` | `github.com/techpartners-asia/logger-go` | `logger` пакет logger-go дээр ажиллана: API нь хэвээр (`*slog.Logger`, `FromContext`, `request_id`), JSON талбарууд `@timestamp`, `level`, `message`, `service`, `env`, `logger`. `password`, `token`, `authorization`, `card_number` зэрэг нууц талбарыг `[REDACTED]` болгоно. `techpartners-go` preset-д орсон |
| `qpay` | `github.com/techpartners-asia/qpay-go` (`qpay_v2`) | `payment.NewQPay(cfg.QPay)`; `Authorize(ctx)` token-ийг login/refresh хийж шинэчилнэ. `QPAY_USERNAME`, `QPAY_PASSWORD`, `QPAY_CALLBACK_URL`, `QPAY_INVOICE_CODE` заавал, `QPAY_ENDPOINT` анхдагчаар sandbox, `QPAY_MERCHANT_ID` сонголттой |
| `bonum` | `github.com/techpartners-asia/bonum-go` | `payment.NewBonum(cfg.Bonum)` → `*bonum.Client` (token-оо өөрөө удирдана). `BONUM_ENV` (`sandbox`/`production`), `BONUM_APP_SECRET`, `BONUM_TERMINAL_ID` заавал, webhook шалгах `BONUM_CHECKSUM_KEY` сонголттой |
| `golomt` | `github.com/techpartners-asia/golomt-api-go` (`ecommerce`, `socialpay`) | `payment.NewGolomt(cfg.Golomt)` → eCommerce, SocialPay client. Аль нэгийнх нь бүх утгыг өгөх ёстой: `GOLOMT_ECOMMERCE_SECRET`+`GOLOMT_ECOMMERCE_TOKEN` (`GOLOMT_ECOMMERCE_URL` анхдагчтай) эсвэл `GOLOMT_SOCIALPAY_URL`+`GOLOMT_SOCIALPAY_TERMINAL`+`GOLOMT_SOCIALPAY_SECRET`; тохируулаагүй нь `nil` |

Төлбөрийн client-ууд `payment` пакетэд (layered/clean: `internal/payment`, hexagonal: `internal/adapters/payment`) үүсч, `cmd/server` асахдаа тохиргооноос үүсгэнэ. Заавал хэрэгтэй хувьсагч дутуу бол асахгүй. Нууц утгууд `.env.example`-д хоосон, docker-compose-д `.env`-ээс шаардагдана; кодонд, логт бичигдэхгүй. Үүссэн тестүүд сүлжээ шаардахгүй (QPay-г `httptest`-ээр дуурайна).

`sonarqube`-ийг `github-actions` эсвэл `gitlab-ci`-тэй хамт сонговол CI-д SonarQube scan алхам нэмэгдэнэ (GitHub: `SonarSource/sonarqube-scan-action` / `sonar-maven-plugin` / `./gradlew sonar`, GitLab: `analyze` stage дахь `sonarqube` job). Серверийн хаяг, token-ийг зөвхөн CI-ийн нууц утгаас уншина, үүссэн файлд token хэзээ ч бичигдэхгүй:

- GitHub: repository secret `SONAR_TOKEN`, `SONAR_HOST_URL`-ийг repository variable (эсвэл secret) болгоно.
- GitLab: CI/CD variables `SONAR_HOST_URL`, `SONAR_TOKEN` (masked).

`SONAR_TOKEN` тохируулаагүй үед scan алхам алгасагдана (CI унахгүй). SonarQube дээр төслийн нэртэй ижил key-тэй project үүсгээд token гаргана. Өөрийн машин дээрээс scan хийх заавар үүссэн төслийн `README.md`-ийн "SonarQube" хэсэгт бий (Go: `sonarsource/sonar-scanner-cli` docker image, Java: `./mvnw verify org.sonarsource.scanner.maven:sonar-maven-plugin:sonar` эсвэл `./gradlew build sonar`).

Java төслийн хувьд:

```yaml
name: order-service
module: com.techpartners.orderservice   # Java base package
language: java
framework: spring-boot
architecture: clean
database: postgresql
build: gradle                            # maven (анхдагч) | gradle
```

`build: gradle` бол `pom.xml`, `mvnw`-ийн оронд `build.gradle.kts`, `settings.gradle.kts`, `gradlew` (+ `gradle/wrapper/`) үүснэ. Хамаарлууд ижил (Spring Boot BOM-оор хувилбар нь удирдагдана, Logback бүх configuration-оос хасагдана), Dockerfile, GitHub Actions, GitLab CI, төслийн README нь `./gradlew build` / `bootRun` / `bootJar`-ийг ашиглана. `./gradlew build` нь `build/libs/<нэр>-0.1.0.jar` (ажиллуулах jar ганцаараа) үүсгэнэ. `TEST_DATABASE_URL` өөрчлөгдөхөд Gradle тестээ "up to date" гэж алгасахгүй, дахин ажиллуулна. `projgen new`-д Java сонгоход Build асуулт, вэб хуудсанд Build хэсэг гарна. `projgen add entity`, `add field`, `add extra` хоёуланд ижил ажиллана.

Үүссэн төсөл бүрт: `/health` (DB ping), `/api/v1/hello` жишээ endpoint, request_id-тай JSON logging, env-ээс уншдаг config, graceful shutdown, unit test.

Java төсөлд `RequestIdFilter` хүсэлт бүрт `ThreadContext.put("request_id", ...)` хийж, дараа нь `ThreadContext.clearAll()` хийнэ. Log4j 2-ийн `JsonTemplateLayout` нь `@timestamp`, `level`, `message`, `service`, `env`, `request_id`, `logger` талбартай JSON бичнэ. `pom.xml`-ээс Logback-ийг хасдаг. Swagger сонговол springdoc нэмэгдэнэ (`/swagger-ui.html`).

## Preset (багийн стандарт)

Preset нь хэл, framework, бүтэц, DB, нэмэлтүүд болон module-ийн угтварыг нэрээр нь хадгалсан YAML файл юм. Баг бүх сервисээ нэг ижил стекээр эхлүүлэхэд хэрэглэнэ.

```bash
projgen preset list                                   # бүх preset
projgen new --preset techpartners-go                  # зөвхөн нэр, module, байршлыг асууна
projgen new --preset techpartners-java --name pay-api # юу ч асуухгүй
projgen preset save backend-go --from project.yaml --description "Backend багийн Go стандарт"
```

`projgen new`-ийн эхний асуулт нь preset сонголт байна (Enter = бүгдийг өөрөө сонгох). Вэб хуудасны дээд хэсэгт preset сонгох жагсаалт, доод хэсэгт "preset болгон хадгалах" хэсэг бий.

Preset гурван газраас ачаалагдана. Ижил нэртэй бол доорхи нь дээрхийгээ дарна:

| Эх үүсвэр | Хаана | Жишээ |
| --- | --- | --- |
| Суулгасан | projgen-д | `techpartners-go` (logger-go-тэй), `techpartners-java` (хоёулаа migration-тэй), `go-minimal` |
| Баг | `PROJGEN_PRESETS` хувьсагчид заасан хавтсууд (`;`-ээр, Linux/macOS дээр `:`-ээр тусгаарлана) | clone хийсэн багийн repo, хуваалцсан диск |
| Хэрэглэгч | `<тохиргооны хавтас>/projgen/presets` (доорхыг үз) | `projgen preset save`-ээр хадгалсан |

Тохиргооны хавтас (хадгалсан preset, хувилбарын cache) нь үйлдлийн системээс хамаарна:

| OS | Хавтас |
| --- | --- |
| Windows | `%APPDATA%\projgen` |
| macOS | `~/Library/Application Support/projgen` |
| Linux | `$XDG_CONFIG_HOME/projgen` (анхдагч `~/.config/projgen`) |

macOS дээр `~/.config`-ыг ашиглахгүй. `projgen preset list` хэрэглэгчийн preset-ийн хавтсыг хэвлэнэ.

Preset файлын жишээ (`backend-go.yaml`):

```yaml
name: backend-go
description: Backend багийн Go стандарт
language: go
framework: echo
architecture: hexagonal
database: postgresql
extras: [docker, docker-compose, gitlab-ci]
module_prefix: gitlab.techpartners.asia/backend   # module = <prefix>/<нэр>
```

Багтай хуваалцахын тулд preset файлуудаа нэг git repo-д хийж, гишүүн бүр clone хийгээд `PROJGEN_PRESETS`-д тэр хавтсыг заана. Буруу preset файл байвал алгасаж, анхааруулга хэвлэнэ.

### Module-ийн анхдагч угтвар

Preset ашиглахгүй эсвэл preset-д `module_prefix` байхгүй үед module-ийн угтварыг орчны хувьсагчаас авна:

| Хувьсагч | Анхдагч | Жишээ → `pay-api` |
| --- | --- | --- |
| `PROJGEN_GO_MODULE_PREFIX` | `github.com/MyagmardorjD` | `gitlab.example.com/backend` → `gitlab.example.com/backend/pay-api` |
| `PROJGEN_JAVA_PACKAGE_PREFIX` | `com.techpartners` | `mn.example` → `mn.example.payapi` |

```bash
export PROJGEN_GO_MODULE_PREFIX=gitlab.example.com/backend   # ~/.bashrc, ~/.zshrc-д нэмнэ
setx PROJGEN_GO_MODULE_PREFIX gitlab.example.com/backend     # Windows
```

Энэ нь `projgen new`-ийн асуултын анхдагч утга, `--preset NAME --name NAME`, вэб хуудасны module талбарт хэрэглэгдэнэ. Preset-ийн `module_prefix` үүнээс давамгайлна. Буруу угтвар (жишээ нь хоосон зай, Java-ийн түлхүүр үг) өгвөл `projgen new` юу ч асуухаас өмнө аль хувьсагч буруу болохыг хэлнэ.

## Entity нэмэх (CRUD)

Үүссэн төслийн хавтсанд:

```bash
projgen add entity Product name:string:required description:text price:decimal weight:float stock:int active:bool released_at:time
```

Go болон Java төсөлд ажиллана. Талбар нь `нэр:төрөл` эсвэл `нэр:төрөл:required` (required нь string, text-д). Төрлүүд: `string` (255 тэмдэгт), `text`, `int`, `int64`, `float`, `decimal`, `bool`, `time`, `ref` (доорхыг үз). `id`, `created_at`, `updated_at` автоматаар нэмэгдэнэ. Нэг секундэд хэд хэдэн entity нэмсэн ч migration-ий хувилбар давхцахгүй.

Мөнгөн дүнд `float` биш `decimal` хэрэглэнэ: `float` нь `0.1 + 0.2`-ийг яг хадгалж чаддаггүй. `decimal` нь `NUMERIC(19,4)` багана, Go-д `json.Number` (тоог текстээр нь хадгалдаг тул нэг ч орон алдагдахгүй, нэмэлт сан хэрэггүй), Java-д `BigDecimal` болно. Цэгээс өмнө 15 хүртэл, хойно 4 хүртэл орон авна. JSON-д тоо (`9.5`) эсвэл текст (`"9.5"`) хэлбэрээр хүлээж аваад, үргэлж 4 оронтой тоогоор (`9.5000`) буцаана. Илгээгээгүй бол `0.0000` болно. Орон хэтэрсэн эсвэл `1e3` хэлбэрийн утгыг `422`-оор татгалзана.

`project.yaml`-аас хэл, бүтэц, framework, DB-г уншаад тухайн бүтэцт тохируулж үүсгэнэ. Go төсөлд:

| Файл | Агуулга |
| --- | --- |
| domain `product.go` | `Product`, `ProductInput` + шалгалт, `ProductRepository` interface |
| service `product_service.go` + тест | Бизнес дүрэм, хуудаслалт (анхдагч 20, дээд тал 100) |
| repository `product_repository.go` | PostgreSQL/MySQL SQL, DB-гүй бол санах ойд |
| repository `product_repository_test.go` | `TEST_DATABASE_URL` өгвөл жинхэнэ DB дээр migration хийж CRUD шалгана |
| http `product_handler.go` + тест | `POST/GET /api/v1/products`, `GET/PUT/DELETE /api/v1/products/{id}` |
| `migrations/<огноо>_create_products.up.sql` / `.down.sql` | Хүснэгт үүсгэх / устгах |

`router.go`, `main.go` дахь `// projgen:` тэмдэгтэй мөрийн өмнө шинэ entity-г автоматаар холбоно. Тэмдэггүй хуучин төсөлд юуг гараар нэмэхийг хэвлэнэ. Байгаа entity-г дахин үүсгэхэд `--force` хэрэгтэй.

Java (Spring Boot) төсөлд:

| Файл | Агуулга |
| --- | --- |
| domain `Product.java`, `ProductInput.java`, `ProductRepository.java` | record-ууд (JSON нь `snake_case`), шалгалт, repository interface |
| domain `NotFoundException.java`, `ValidationException.java` | Бүх entity-д нэг удаа үүснэ |
| service `ProductService.java` + тест | Бизнес дүрэм, хуудаслалт (анхдагч 20, дээд тал 100) |
| repository `JdbcProductRepository.java` | `JdbcClient`-ээр PostgreSQL/MySQL, DB-гүй бол `InMemoryProductRepository` |
| repository `JdbcProductRepositoryTest.java` | `TEST_DATABASE_URL` (JDBC) өгвөл жинхэнэ DB дээр CRUD шалгана. Тэр DB-д өөр төслийн (эсвэл хуучин) migration түүх байвал Flyway-ээр цэвэрлээд дахин migrate хийнэ, тиймээс зөвхөн тестийн DB заана |
| web `ProductController.java` + MockMvc тест | Go-тай ижил endpoint-ууд |
| web `EntityExceptionHandler.java` | `404` / `422` / `400` хариуг `ApiExceptionHandler`-ээс өмнө буцаана |
| `db/migration/V<огноо>__create_products.sql` | Flyway migration (`migrations` сонгосон бол асахдаа автоматаар) |

Spring component scan хийдэг тул юу ч гараар холбох шаардлагагүй. Java-гийн түлхүүр үг (`class`, `new` г.м.) болон `String`, `List` зэрэг класстай давхцах нэрийг хүлээж авахгүй. Хоосон ирсэн тоо, bool талбар 0/false болно, `time` талбарыг заавал илгээнэ.

Алдааны хариу (хоёр хэлэнд ижил): шалгалт буруу бол `422`, олдоогүй бол `404`, буруу id/JSON бол `400`, өөр бичлэг холбогдсон тул устгах боломжгүй бол `409`.

### Байгаа entity-д талбар нэмэх

```bash
projgen add field Product sku:string:required stock:int
projgen add field Category parent:ref:Category:optional
```

Go болон Java төсөлд ажиллана. projgen entity-ийн одоогийн талбаруудыг migration-уудаас нь (DB-гүй төсөлд `ProductInput` төрлөөс) уншаад, entity-ийн файлуудыг хуучин болон шинэ талбаруудтайгаар үүсгэж, ялгааг дискэн дээрх файлууд руу `git merge-file`-ээр гурван талт merge хийнэ (`projgen add extra`-тэй ижил). Тиймээс таны засварууд хадгалагдана. Үр дүн нь entity-г бүх талбартай нь анхнаас нь нэмсэнтэй ижил болохыг тест шалгадаг.

| Юу | Хэрхэн |
| --- | --- |
| Migration | `<огноо>_add_sku_stock_to_products.up.sql` / `.down.sql` (Java: `V<огноо>__add_..._to_products.sql`): нэг `ALTER TABLE ... ADD COLUMN ...` |
| Байгаа мөрүүд | `NOT NULL` баганад анхдагч утга авна: текст `''`, тоо `0`, `false`, `time` бол одоогийн цаг |
| `ref` | Зөвхөн `:optional` (байгаа мөрүүдэд заах бичлэг байхгүй). Өөр entity-г заавал `main.go`-гийн `New...Service(...)` мөрийг шинэчилнэ |
| Зөрчил | Шинэ талбар орох мөрийг та өөрчилсөн бол юу ч бичихгүй; `--force` нь `<<<<<<< project` / `>>>>>>> projgen` тэмдэгтэй бичнэ |

Бусад entity-ийн repository тест эцэг мөрөө хуучин баганаараа оруулсаар байна (шинэ баганууд анхдагч утгаа авна). Хуучин projgen-ээр үүссэн Go repository тест DB-г цэвэрлэхдээ бүх `.down.sql`-ийг ажиллуулдаг тул `*_add_*.down.sql`-ийг алгасахаар `open<Entity>TestDB`-г гараар засна (шинэ төсөлд аль хэдийн хийгдсэн).

### Entity хоорондын холбоо (`ref`)

```bash
projgen add entity Customer name:string:required
projgen add entity Order total:decimal customer:ref          # Customer-ийг заана
projgen add entity Post title:string author:ref:Person      # талбарын нэр entity-ийн нэрээс өөр бол
projgen add entity Category name:string parent:ref:Category:optional   # өөрийгөө заана (мод бүтэц)
projgen add entity Ticket title:string assignee:ref:Person:optional    # хоосон байж болно
```

`customer:ref` нь `customer_id` багана, JSON талбар үүсгэнэ (заавал бөглөнө, `_id`-гүйгээр бичнэ). Заасан entity төсөлд аль хэдийн байх ёстой. Үүсэх зүйлс (Go, Java аль алинд):

| Юу | Хэрхэн |
| --- | --- |
| Migration | `FOREIGN KEY (customer_id) REFERENCES customers (id)`. PostgreSQL дээр `customer_id`-д index нэмнэ (MySQL өөрөө үүсгэдэг) |
| Үүсгэх, засах | Service нь `Customer` байгаа эсэхийг шалгана. Байхгүй бол `422 customer_id: customer 42 does not exist` |
| Жагсаалт | `GET /api/v1/orders?customer_id=5` нь тухайн customer-ийн бичлэгүүдийг буцаана. Буруу утга бол `400` |
| Эцэг бичлэгийг устгах | Холбогдсон бичлэг байвал DB татгалзаж, `409 Conflict` буцаана |
| Тест | Service, handler-ийн тестэд эцэг entity-г stub (Go) эсвэл Mockito mock (Java)-оор орлуулна. Repository тест эцэг мөрүүдийг migration-оос уншиж seed хийнэ |

Go дээр `main.go`-д `deps.Orders = ...NewOrderService(..., deps.Customers)` гэж холбогдоно. Ref-ээс өмнө үүссэн төсөлд `errors.go`, `entity_helpers.go`, эцэг repository-г `409` буцаадаг болгож автоматаар засна. Засах боломжгүй бол гараар хийх алхмыг хэвлэнэ. Java дээр `EntityExceptionHandler`-т `DataIntegrityViolationException` → `409` нэмэгдэнэ.

#### Заавал биш ref (`:optional`)

Төгсгөлд нь `:optional` нэмбэл (`assignee:ref:Person:optional`) холбоо хоосон байж болно:

| Юу | Хэрхэн |
| --- | --- |
| Багана, төрөл | `assignee_id BIGINT` (`NOT NULL`-гүй). Go-д `*int64`, Java-д `Long`. JSON-д илгээгээгүй эсвэл `null` бол холбоогүй |
| Шалгалт | Утга өгсөн үед л эцэг бичлэг байгаа эсэхийг шалгана. `0` эсвэл сөрөг бол `422` |
| Эцэг бичлэгийг устгах | `ON DELETE SET NULL`: устгахад саадгүй, хүүхдүүдийн `assignee_id` нь `null` болно (`409` гарахгүй) |

Entity өөрийгөө зөвхөн `:optional`-аар заана (`parent:ref:Category:optional`), эс тэгвээс анхны бичлэгийг үүсгэх боломжгүй. Энэ үед service нь өөрийн repository-гоор шалгах тул `main.go`-д нэмэлт холбоос хэрэггүй. Засахдаа давталт үүсгэхийг хориглоно: бичлэгийг өөрийг нь эсвэл өөрийн удамшлын аль нэг хүүхдийг нь эцэг болговол `422 parent_id: a category cannot be its own ancestor`. `GET /api/v1/categories?parent_id=5` нь 5-ын шууд хүүхдүүдийг буцаана.

Хязгаарлалт: DB-гүй (санах ойн) төсөлд эцэг бичлэгийг устгахад саадгүй, хүүхдүүд нь хуучин id-гаа хадгална. Эцэггүй (`null`) бичлэгүүдийг шүүх боломж одоогоор байхгүй.

## Байгаа төсөлд нэмэлт нэмэх

Төсөл үүсгэсний дараа нэмэлт хэрэгтэй болвол төслийн хавтсанд:

```bash
projgen add extra redis auth
projgen add extra docker docker-compose github-actions --dir ../order-service
```

Go болон Java төсөлд ажиллана. projgen төслийг одоогийн нэмэлтүүдтэй, мөн шинэ нэмэлтүүдтэй хоёр удаа (ижил хувилбаруудаар) үүсгэж, хоорондын ялгааг (нэмэлтийн өөрчлөлтийг) дискэн дээрх файлууд руу `git merge-file`-ээр гурван талт merge хийнэ. Тиймээс нэмсэн entity, өөрийн засварууд хадгалагдана. `git` суусан байх ёстой.

| Тохиолдол | Юу болох |
| --- | --- |
| Шинэ файл (`Dockerfile`, `internal/cache/cache.go` г.м.) | Үүснэ. Ижил нэртэй өөр файл байвал хөндөхгүй, зөрчил гэж мэдээлнэ |
| Таны засаагүй хэсэг | Нэмэлтийн өөрчлөлт шууд орно |
| `// projgen:` тэмдгийн өмнө entity болон нэмэлт хоёулаа мөр нэмсэн | Хоёуланг нь үлдээнэ (эхлээд нэмэлтийнх, дараа нь entity-гийнх) — шинээр үүсгэсэн төсөлтэй яг ижил |
| Go файлд талбар нэмснээс gofmt-ийн зэрэгцүүлэлт өөрчлөгдсөн | Зөрчил биш: зэрэгцүүлэлтгүйгээр merge хийгээд gofmt-лоно |
| `go.mod` | Дутуу `require`-ийг л нэмнэ, таны хувилбар, бусад мөрийг хөндөхгүй. Дараа нь `go mod tidy` |
| Нэмэлтийн өөрчилдөг мөрийг та бас засан | Зөрчил: юу ч бичихгүй, файлуудыг жагсаана. `--force`-оор зөрчилтэй файлуудыг `<<<<<<< project` / `>>>>>>> projgen` тэмдэгтэй бичнэ |
| Windows (CRLF) мөрийн төгсгөл | Хадгалагдана |

Файл хэзээ ч устгахгүй. Эхлээд commit хийгээд, дараа нь `git diff`-ээр шалгахыг зөвлөе. `docker-compose` нь `docker`-ийг шаарддаг тул хамт нэмнэ (`projgen add extra docker docker-compose`). Java төсөлд `migrations` нэмэхэд өмнө үүссэн JDBC repository тестүүд хүснэгтээ migration script-ээс өөрсдөө үүсгэсээр байна (ажиллана). Өмнө нь migration-аа гараар ажиллуулж байсан бол асахад дахин ажиллуулахгүйн тулд хийгдсэн гэж тэмдэглэх эсвэл `MIGRATE_ON_START=false` тавина.

Нэмэлтийг буцааж хасна:

```bash
projgen remove extra redis auth
```

Нэмэлтийн хуваалцсан файлд оруулсан өөрчлөлтийг мөн гурван талт merge-ээр буцааж гаргана (таны засвар, entity хадгалагдана). Зөвхөн тэр нэмэлтийн үүсгэсэн файлыг (`internal/cache/`, `SecurityConfig.java` г.м.) өөрчлөөгүй бол устгана, өөрчилсөн бол үлдээгээд мэдэгдэнэ; хоосон болсон хавтас ч устана. `docker-compose` байхад `docker`-ийг хасахгүй. Java төслөөс `migrations`-ийг хасвал entity-ийн JDBC repository тест Flyway-гүйгээр хүснэгтээ migration script-ээс үүсгэдэг болж шинэчлэгдэнэ. Go төсөлд дараа нь `go mod tidy` хийхэд хэрэггүй болсон модулиуд хасагдана. Вэб хуудсанд **Байгаа төсөлд нэмэх** → **Нэмэлт** хэсэгт хасах товч бий.

`projgen add extra` нэмэлтийг шинээр үүсгэсэн төсөлд байх байдлаар нь яг адилхан нэмдэг, `projgen remove extra` нь тэр нэмэлтгүйгээр үүсгэсэн төсөлтэй яг ижил болгодог эсэхийг тест шалгадаг: Go, Java (Maven, Gradle) хослолууд, нэмэлт бүрээр, entity-тэй болон entity-гүйгээр.

## Технологийн хувилбарууд

Үүсгэх төсөлд хамгийн сүүлийн хувилбаруудыг албан ёсны эх сурвалжаас авч ашиглана:

| Юу | Эх сурвалж | Аль хувилбар |
| --- | --- | --- |
| Go (go.mod, Dockerfile, CI) | go.dev/dl | Хамгийн сүүлийн stable |
| Gin, Echo, Fiber, pgx, MySQL driver | proxy.golang.org | `@latest` |
| PostgreSQL image | Docker Hub (official) | Хамгийн сүүлийн `<major>-alpine` (beta биш) |
| MySQL image | Docker Hub (official) | `lts` tag-ийн заадаг хувилбар |
| actions/checkout, actions/setup-go | GitHub releases | Сүүлийн major (`v7` г.м.) |
| Java LTS | api.adoptium.net | Хамгийн сүүлийн LTS |
| Spring Boot, Maven, Maven Wrapper, springdoc, JaCoCo | Maven Central | Хамгийн сүүлийн stable |
| Gradle | services.gradle.org | Одоогийн release |
| SonarQube Gradle plugin (`org.sonarqube`) | Gradle Plugin Portal | Хамгийн сүүлийн stable |

```bash
projgen update     # одоо шалгаж шинэчилнэ
projgen versions   # ашиглагдах хувилбаруудыг харуулна
projgen new --offline   # шалгахгүй, хадгалсан хувилбараар үүсгэнэ
```

`projgen new` хадгалсан хувилбар 24 цагаас хуучин бол автоматаар шалгана. Хувилбарууд тохиргооны хавтсын `versions.json`-д (Windows: `%APPDATA%\projgen`, macOS: `~/Library/Application Support/projgen`, Linux: `~/.config/projgen`) хадгалагдана. Интернэтгүй үед хадгалсан эсвэл binary-д суулгасан хувилбарыг ашиглаж, анхааруулга хэвлэнэ.

### Байгаа төслийг шинэчлэх (`projgen upgrade`)

Өмнө үүсгэсэн төслийг эдгээр хувилбар руу өргөнө:

```bash
projgen upgrade --dry-run    # юу өөрчлөгдөхийг л харуулна
projgen upgrade              # go.mod, Dockerfile, docker-compose, CI, pom.xml / build.gradle.kts, wrapper-ийг шинэчилнэ
```

projgen төслийг хувилбар бүрийн оронд тусгай тэмдэгтэйгээр үүсгээд, тэмдэг орсон мөр бүрийг загвар болгоно (жишээ нь `FROM golang:(…)-alpine AS build`). Төслийн файлд тэр загварт таарах мөрийн хувилбарыг шинэ рүү солино. Тиймээс:

- Зөвхөн хувилбарын мөр өөрчлөгдөнө; таны засвар, entity, бусад мөр хөндөгдөхгүй. `pom.xml`-ийн `<version>0.1.0</version>` зэрэг ерөнхий мөрийг өмнөх мөрөөр нь (`spring-boot-starter-parent`) ялгана.
- Хувилбарыг хэзээ ч бууруулахгүй (`go 1.27.3` нь `1.27`-оос доош биш гэж үзнэ), pre-release руу шилжүүлэхгүй.
- Та өөрчилсөн хувилбарын мөрийг (жишээ нь `FROM` өөр image) хөндөхгүй, жагсааж хэвлэнэ.
- Төсөл аль хувилбараар үүссэнийг мэдэх шаардлагагүй, тиймээс хуучин projgen-ээр үүссэн төсөлд ч ажиллана. CRLF хадгалагдана.

Дараа нь `go mod tidy && go test ./...` (Java: `./mvnw verify` эсвэл `./gradlew build`). Major хувилбар солигдвол код засах шаардлагатай байж болох тул `git diff`-ээр шалгана. Вэб хуудасны **Байгаа төсөлд нэмэх** хэсэгт **Хувилбар шинэчлэх** товч бий.

## Шинэ framework нэмэх

1. `internal/options/options.go` дахь `Frameworks`-д нэмнэ.
2. `internal/generator/templates/http/<нэр>.go.tmpl` бичнэ (`Deps`, `NewRouter`, `Serve`).
3. Шаардлагатай бол `router_test.go.tmpl`-ийн `do` туслахыг өргөтгөнө.
4. `internal/entity/golden_test.go`-ийн `goldenCases`-д шинэ framework-тэй хослол нэмээд snapshot-оо үүсгэнэ (доорхыг үз).

## Тест

```bash
go test ./...                          # хурдан тестүүд
PROJGEN_E2E=1 go test ./internal/generator -run BuildAndTest -timeout 30m
```

Сүүлийнх нь 36 хослол бүрийг үүсгээд `go mod tidy`, `go vet`, `go test` ажиллуулна (интернэт хэрэгтэй). `PROJGEN_E2E_LATEST=1` нэмбэл binary-д суулгасан биш, албан ёсны эх сурвалжийн хамгийн сүүлийн хувилбаруудаар шалгана.

### Fuzz тест

Хэрэглэгчийн оруулгыг уншдаг функцуудад fuzz тест бий. `go test ./...` тэдгээрийн seed-ийг ажиллуулна, e2e workflow 7 хоног бүр шинэ оролт хайна:

| Тест | Шалгадаг зүйл |
| --- | --- |
| `FuzzValidate`, `FuzzRender` (`internal/generator`) | `Validate` хүлээж авсан сонголт бүр үүсч, Go файл бүр зөв Go байна; зөв нэр бүрийн анхдагч module зөв байна |
| `FuzzParse` (`internal/entity`) | Entity, баганын нэр нь энгийн SQL нэр; талбарууд `String()`-ээр буцааж уншигдана |
| `FuzzReadBack` (`internal/entity`) | `projgen add field`-ийн уншдаг талбарууд entity-г үүсгэсэн талбаруудтай ижил (Go, Java, DB-тэй, DB-гүй) |
| `FuzzKeepInsertions` (`internal/merge`) | Зөрчил шийдэх нь мөр алдахгүй, шинээр зохиохгүй |

```bash
go test ./internal/entity -run '^$' -fuzz FuzzReadBack -fuzztime 1m
```

Алдаа олдвол оролт нь `testdata/fuzz/<Тест>/`-д хадгалагдана; засаад тэр файлыг commit хийвэл seed болж үлдэнэ.

### Snapshot (golden) тест

`go test ./...` нь 6 хослолын (4 framework, 3 бүтэц, 3 DB, Go болон Java, бүх нэмэлт) төслийг үүсгэж, `Product`, `order_item` entity нэмээд файл бүрийг `internal/entity/testdata/golden/`-д хадгалсантай харьцуулна. Template өөрчлөгдвөл аль файлын аль мөр өөрчлөгдсөнийг шууд харуулна. Санаатай өөрчлөлт бол snapshot-оо шинэчлээд diff-ийг шалгаж commit хийнэ:

```bash
go test ./internal/entity -run Golden -update
git diff internal/entity/testdata
```

Snapshot-ууд технологийн хувилбараас хамаардаггүй (хувилбаруудыг `v0.0.0-golden` г.м. орлуулдаг), тиймээс `projgen update` эсвэл Dependabot тэдгээрийг өөрчлөхгүй. Migration-ий огноог дарааллын дугаараар (`00000000000001_init.up.sql`) солино. Файл бүр `.golden` төгсгөлтэй тул доторх `.gitignore`, `go.mod`, `pom.xml` зэрэгт git болон бусад хэрэгсэл хамаарахгүй.

### CI (GitHub Actions)

| Workflow | Хэзээ | Юу хийдэг |
| --- | --- | --- |
| `ci.yml` | push, PR бүрт | gofmt, go vet, go test (Ubuntu + Windows), race detector |
| `e2e.yml` | Даваа гараг бүр 09:00 (Улаанбаатар), generator өөрчлөгдөхөд, гараар | 36 хослолыг entity-тэй болон entity-гүйгээр хамгийн сүүлийн хувилбараар шалгана. Entity-тэй 4 Go төсөлд `projgen add extra`-ээр бүх нэмэлтийг нэмээд build, тест хийнэ. Үүссэн repository-г жинхэнэ PostgreSQL, MySQL дээр шалгана. 9 Java хослолыг `mvnw verify`-ээр, 3-ыг `gradlew build`-ээр (entity-тэй болон entity-гүйгээр), Java-гийн JDBC repository-г жинхэнэ DB дээр шалгана. Эвдэрвэл issue нээнэ |
| Dependabot | 7 хоног бүр | projgen-ий Go dependency, Actions-ийн хувилбарыг шинэчлэх PR |
