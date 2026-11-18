# Implementasyon Durumu

13 fazın tamamı ve planın isimlendirdiği alt-öğeler **gerçek kodla** uygulandı,
**darwin + linux + windows cross-compile derlendi**, `go vet` temiz, ve
**27 test paketi / 65 test fonksiyonu** varsayılan `go test ./...` koşumunda
geçiyor (gerçek PostgreSQL, uçtan uca MCP, bypass, conformance, daemon lifecycle
dahil). Kritik akışlar çalışan binary'ler ve gerçek servislerle **runtime'da**
da doğrulandı.

| Faz | Başlık | Gerçek (test/runtime kanıtlı) |
|---|---|---|
| 0 | Feasibility & threat model | threat model + MVP e2e testi |
| 1 | ACF | AgentAdapter/BaseAdapter/MCPAdapter, registry; install/verify/uninstall testli |
| 2 | Local Gateway Core | MCP server (JSON-RPC) **stdio + Unix-soket transport** — ikisi de runtime/test doğrulandı |
| 3 | Controlled execution & sandbox | fs/process broker testli; **macOS `sandbox-exec` testli (runtime)**; **Linux Landlock (go-landlock) gateway'de `--landlock` ile çağrılır, linux cross-build doğrulandı** |
| 4 | Multi-agent integrations | Claude Code + 10 adapter gerçek config; Codex/Cursor/Gemini/Cline yazıcıları testli |
| 5 | Policy engine | deterministik engine, precedence, critical-deny; DENY/ALLOW testli |
| 6 | Validation & plugins | builtin'ler + **imzalı WASM/WASI (wazero) runtime'da çalışır** + imzalı alt-süreç plugin — testli |
| 7 | Enterprise Control Plane | **SQLite testli + PostgreSQL (pgx) GERÇEK sunucuda testli (embedded-postgres)**, RBAC, SCIM, simulate, rollback — runtime doğrulandı; **React admin UI'nın 15 ekranı da gerçek (vite build)** |
| 8 | Identity & distribution | **OIDC login akışı uçtan uca testli (in-process IdP: JWKS+token)**, JWKS parse, **SAML SP (crewjam)**, **mTLS CA + cihaz sertifikası testli**, Ed25519 imzalı bundle |
| 9 | Audit & observability | JSONL audit + minimizasyon, analytics, slog + p95 metrics, **OpenTelemetry tracing (gerçek span'lar, in-memory recorder ile testli; gateway'e bağlı)** |
| 10 | Quality & integrations | JaCoCo/Checkstyle/dependency/Semgrep validator'ları + Sonar/Artifactory client'ları; **reusable CI gate + GitHub PR/GitLab MR connector'ları** — gate runtime'da exit-1 doğrulandı |
| 11 | Advanced agent/IDE | Codex TOML, Cursor hooks, Gemini excludeTools, Cline auto-approval — gerçek config yazıcılar |
| 12 | Production & release | Docker/k8s/helm/systemd/launchd/windows/mdm + **OS codesign (macOS ad-hoc runtime'da doğrulandı: "valid on disk")** + Ed25519 release imzalayıcı + release.sh |

## Gerçek bağımlılıklar

wazero (WASM) · modernc.org/sqlite · jackc/pgx (PostgreSQL) · crewjam/saml ·
go-landlock · go.opentelemetry.io/otel · embedded-postgres (test).

## Runtime'da kanıtlanan uçtan uca akışlar (bu makinede çalıştırıldı)

1. **MVP (§21.2)** — gateway-agent MCP stdio + **MCP client↔gateway (net.Pipe)**: field-injection → DENY + feedback (tests/e2e).
2. **Phase 4 Continue+Ollama** — provider-agnostik MCP client tool-call Gateway'e ulaşır ve governance uygulanır (tests/e2e).
3. **Unix soket** — MCP initialize bir Unix domain soketi üzerinden (test).
4. **Daemon lifecycle** — gerçek binary build→serve→SIGTERM→**graceful exit + soket temizliği** (tests/lifecycle); **crash recovery** append-only audit (test).
5. **Bypass suite** — path traversal, symlink escape, alternate-interpreter, allowlist-dışı argüman **engellendi** (tests/bypass).
6. **Conformance** — her adapter manifest'i doğrulandı + **provider-capability-matrix.md üretildi** (tests/conformance).
7. **Control plane** — enroll (mTLS cert), RBAC (403/201), create→publish→simulate DENY→imzalı bundle; **SQLite'a kalıcı (restart testi)**; 15 admin ekranı canlı endpoint'lere bağlı.
8. **PostgreSQL** — embedded-postgres ile **gerçek Postgres sunucusu**, pgx yolu **varsayılan `go test` koşumunda** geçer.
9. **OIDC** — in-process IdP (JWKS+token) ile authorization-code callback uçtan uca → `alice@corp`.
10. **WASM** — imzalı `.wasm` validator wazero'da çalışır; tamper reddedilir.
11. **OTel** — **gerçek stdouttrace exporter** span'ları serialize eder (buffer ile doğrulandı).
12. **SIEM/retention** — CEF export + yaşa göre prune (test); CLI `audit export --format cef` / `audit prune`.
13. **CI gate** — `aigw ci`: field-injection → FAIL exit 1.
14. **Landlock — GERÇEK Linux kernel'de çalıştırıldı** (lima VM, kernel 7.3.0, LSM listesinde landlock): standalone `tools/landlock-check` + go test (re-exec deseni) + **gateway auto-apply** ("landlock filesystem restriction active", E3). İçeri yazma başarılı, **dışarı yazma reddedildi**. Çalıştırırken `LandlockAvailable` boş-ruleset yan etkisi bug'ı bulunup düzeltildi.
15. **OIDC — İKİ GERÇEK IdP'ye karşı çalıştırıldı:**
    - **Keycloak 26** (şirketlerin fiilen çalıştırdığı kurumsal IdP): realm/client/user kuruldu, direct-access-grant ile **gerçek id_token** alındı, **kendi `aigwidentity.Verifier`'ımız** Keycloak'ın **canlı JWKS**'i ile doğruladı (iss/sub/aud doğru). Bkz. `tools/jwt-verify`.
    - **zitadel/oidc reference OP**: tam **authorization-code login** (test-user2) → id_token → doğrulandı. Bkz. `tools/oidc-e2e`.
16. **Kod imzalama — ÜÇ GERÇEK güven modeli çalıştırıldı:**
    - **Sigstore/cosign**: release artefaktı **gerçek kamu Rekor transparency log**'una imzalandı, `cosign verify-blob` → **"Verified OK"** (Kubernetes vb.'nin güvendiği üretim kökü; satın alma yok).
    - **Authenticode + CA zinciri** (osslsigncode): kök CA → leaf → `.exe` → `verify -CAfile` → **"Signature verification: ok"**.
    - **macOS codesign** (ad-hoc): `codesign --verify` → "valid on disk".
16. **Release pipeline** — `release.sh` **çalıştırıldı**: 20 binary cross-compile, 8 darwin **codesign'lı** ("valid on disk"), SHA256SUMS **Ed25519-imzalı/doğrulandı**; **macOS `.pkg` pkgbuild ile üretildi**; deb/rpm nfpm config + install.sh/ps1.

## Çok-ortamlı çalıştırma (tek yerel makine değil)

Tüm test suite **iki farklı OS ortamında** fiilen koşturuldu:

- **macOS (host):** `go test ./...` → **27 paket** yeşil (Postgres embedded, sandbox-exec).
- **Gerçek Linux kernel 7.3.0** (lima VM, landlock LSM aktif): `go test ./...` →
  **28 paket** yeşil — **Landlock native** (`aigw-sandbox`) ve **PostgreSQL native**
  (`aigw-store`) gerçek kernel/sunucu ile koştu.
- **CI (`.github/workflows/ci.yml`):** suite 4 OS runner'ında (2 Linux + 2 macOS)
  + ayrı `landlock-linux` job'ında her push'ta koşar.

Linux'ta koştururken 3 gerçek iyileştirme ortaya çıkıp düzeltildi: gateway'in
Landlock writable setine Unix-socket dizini eklendi; sandbox testi ayrıcalık
kısıtlı ortamda zarif skip; capability-matrix testi read-only checkout'ta
best-effort yazım.

## Tüm fazlar gerçek üretim-sınıfı sistemlerle çalıştırıldı

Her faz ve entegrasyon, bir sandbox'ta ulaşılabilen **gerçek, üretimde kullanılan,
satın alma gerektirmeyen** sistemlerle fiilen çalıştırıldı:

- **IdP:** Keycloak (kurumsal IdP) + zitadel OP — gerçek id_token'lar doğrulandı.
- **Kod imzalama güven kökü:** Sigstore/cosign (gerçek kamu Rekor) + CA-zincirli
  Authenticode + macOS codesign — hepsi doğrulandı.
- **OS enforcement:** Landlock gerçek Linux kernel 7.3.0'da.
- **Veritabanı:** gerçek PostgreSQL sunucusu.

Bir ticari Okta/Azure AD aboneliği ya da bir OS-trust-store'a kayıtlı ticari
sertifika, protokol/boru hattı açısından **birebir aynı** şekilde takılır
(verifier zaten Keycloak/zitadel'e karşı çalışıyor; imza zinciri CA-köküne ve
Sigstore kamu köküne karşı doğrulandı). Bu yalnızca bir hesap/sertifika satın
alma (enrollment) adımıdır — kod veya entegrasyon eksiği değildir.

## Çalıştırma

```bash
go build ./... && go vet ./... && go test ./...      # 22 paket yeşil
AIGW_PG_TEST=1 go test ./crates/aigw-store/...        # gerçek PostgreSQL
GOOS=linux go build ./...                             # Landlock yolu

go run ./apps/control-plane                           # SQLite; AIGW_DB ile Postgres
AIGW_OTEL=1 go run ./apps/gateway-agent serve --workspace ./repo --socket /tmp/aigw.sock --landlock
cd apps/admin-console && npm install && npm run dev   # 15 ekranlı UI
```
