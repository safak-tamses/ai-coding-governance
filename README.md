<p align="center">
  <img src="docs/architecture/images/logo-mark.png" alt="AIGW logo" width="120" />
</p>

<h1 align="center">AI Coding Governance Platform</h1>
<p align="center"><em>Universal Agent Integration &amp; Enterprise Enforcement — Gateway-first</em></p>

<p align="center">
  <img src="docs/architecture/images/hero-gateway.png" alt="AIGW gateway concept" width="820" />
</p>

> **Durum:** 13 fazın tamamı ve planın alt-öğeleri gerçek kodla uygulandı —
> **darwin + linux + windows cross-compile derlenir, `go vet` temiz, 27 test
> paketi / 65 test fonksiyonu** varsayılan `go test ./...` koşumunda geçiyor ve
> kritik akışlar gerçek servislerle runtime'da doğrulandı: WASM/WASI (wazero),
> **gerçek PostgreSQL** (embedded), **OIDC login uçtan uca**, SAML + mTLS,
> Linux Landlock (varsayılan açık), OTel exporter, Unix-soket MCP, bypass +
> conformance + daemon-lifecycle suite'leri, CI policy-gate, **çalıştırılmış
> release pipeline** (codesign + macOS .pkg), 15 ekranlı canlı admin UI.
> Faz-bazlı kanıtlı durum:
> [`docs/IMPLEMENTATION-STATUS.md`](docs/IMPLEMENTATION-STATUS.md). Mimari
> kaynağı: [`../AI_Coding_Governance_Platform_Master_Plan.md`](../AI_Coding_Governance_Platform_Master_Plan.md).
>
> Doğrulamak için: `go build ./... && go vet ./... && go test ./...`

---

## Ne işe yarar?

Şirketler **Claude Code, GitHub Copilot, Cursor, Gemini CLI, Codex, Continue,
Cline, Aider, OpenHands** ve lokal model tabanlı coding agent'ları kullanmaya
devam ederken; bu araçların yaptığı **dosya, terminal, Git, dependency, network
ve harici tool** operasyonlarını ortak bir kontrol katmanından geçirir.

**Ana prensip:** Modelin ürettiği cevabı denetlemek yetmez — modelin ürettiği
**tool çağrılarının gerçek dünyada ne yaptığı** kontrol edilmelidir. Bu yüzden
ürün bir LLM proxy'si değil, bir **Controlled Tool Execution Gateway**'dir
(ADR-001).

## Mimari özet

```
Developer / IDE
      │
      ▼
Agent Runtime  (Claude / Copilot / Cursor / Continue / …)
      │  MCP tool call  |  native adapter event
      ▼
Agent Compatibility Framework  →  Canonical Normalizer  →  Identity/Workspace
      │
      ▼
            ┌───────── Policy Runtime ─────────┐
            ▼              ▼                    ▼
          DENY         APPROVAL               ALLOW
            │              │                    │
      Agent Feedback   Approval UI       Execution Broker
                                               │
                                     Sandbox → Controlled Workspace
                                               │
                                   Post-exec checks → Audit → Result
```

Ayrıntı: [`docs/architecture/README.md`](docs/architecture/README.md).

## Enforcement seviyeleri

<p align="center">
  <img src="docs/architecture/images/enforcement-levels.png" alt="E0–E4 defense in depth" width="640" />
</p>

| Seviye | Tanım |
|---|---|
| **E0** Observe | Gözlem; blok garantisi yok |
| **E1** Advisory | Uyarı/feedback; bypass mümkün |
| **E2** Native | Agent'ın resmi permission/hook/tool mekanizmaları |
| **E3** Runtime | Kontrollü execution + OS sandbox |
| **E4** Enterprise | E3 + MDM/endpoint + network + CI korumaları |

> "Destekleniyor" ≠ "zorunlu enforcement sağlanıyor." Her adapter seviyesini
> **conformance testiyle** doğrular ve açıkça raporlar (master plan §5.4).

## Repo yapısı

```
ai-coding-governance/
├── apps/              # çalıştırılabilir binary'ler
│   ├── aigw-cli/        # yönetim CLI'ı (aigw) — Go
│   ├── gateway-agent/   # Local Governance Runtime daemon — Go
│   ├── control-plane/   # Enterprise Control Plane (modular monolith) — Go
│   └── admin-console/   # Admin UI — React + TypeScript
├── crates/            # çekirdek kütüphane paketleri (14)
├── adapters/          # agent adapter'ları (11)
├── model-providers/   # model provider adapter'ları (9)
├── policy-packs/      # örnek kurumsal policy'ler (9)
├── plugins/           # validator plugin'leri (7)
├── integrations/      # SonarQube/Git/Jira vb. (5)
├── deployment/        # docker/k8s/helm/installers/mdm
├── tests/             # unit…e2e + bypass/security/conformance
└── docs/              # mimari, API, adapter-sdk, security, policies, ADR
```

> **Not (Go):** Plan §16 Local Gateway için Rust önerir; bu scaffold tercih
> gereği **Go** ile kuruldu (Control Plane için plan zaten Go'ya izin verir).
> `crates/` adı plandaki modül haritasıyla birebir izlenebilirlik için korundu;
> içindekiler Go paketleridir.

### Çekirdek paketler (`crates/`)

| Paket | Sorumluluk |
|---|---|
| `aigw-core` | Canonical operation/decision/audit tipleri (§18) |
| `aigw-agent-acf` | `AgentAdapter` sözleşmesi + capability manifest (§5) |
| `aigw-mcp` | MCP server, tool endpoint'leri (§4.2) |
| `aigw-policy` | Deterministik policy runtime (§9) |
| `aigw-execution` | Tool router / execution broker |
| `aigw-filesystem` | Workspace-bounded filesystem broker (§8.1) |
| `aigw-process` | argv tabanlı process broker (§8.2) |
| `aigw-sandbox` | OS-level izolasyon |
| `aigw-validation` | `Validator` sözleşmesi + runtime (§10) |
| `aigw-plugin-runtime` | WASM/WASI plugin runtime (§10.2) |
| `aigw-audit` | Lokal audit + şifreli kuyruk (§13) |
| `aigw-identity` | Kullanıcı/cihaz/workspace kimliği (§15.3) |
| `aigw-distribution` | İmzalı policy bundle + control-plane client (§12) |
| `aigw-observability` | OpenTelemetry metrics/traces/logs (§13.3) |

## Hızlı başlangıç

> Go 1.23+ gerekir. (Bu scaffold üretilirken makinede Go kurulu değildi;
> aşağıdaki komutlar derleme ortamında geçerlidir.)

```bash
# CLI'ı çalıştır
go run ./apps/aigw-cli doctor
go run ./apps/aigw-cli agents configure --provider claude-code

# daemon'ı başlat (scaffold)
go run ./apps/gateway-agent

# control-plane (scaffold modular monolith)
go run ./apps/control-plane   # :8080/healthz

# admin console
cd apps/admin-console && npm install && npm run dev
```

## Faz haritası

| Faz | Kapsam | İlgili dizinler |
|---|---|---|
| 0 | Feasibility & threat model | `docs/security`, `tests/bypass` |
| 1 | Agent Compatibility Framework | `crates/aigw-agent-acf` |
| 2 | Local Gateway Core | `apps/gateway-agent`, `crates/aigw-mcp`, `aigw-audit` |
| 3 | Controlled execution & sandbox | `crates/aigw-filesystem`, `aigw-process`, `aigw-sandbox` |
| 4 | Multi-agent & model integrations | `adapters/*`, `model-providers/*` |
| 5 | Policy engine & rule runtime | `crates/aigw-policy`, `policy-packs/*` |
| 6 | Validation & plugin ecosystem | `crates/aigw-plugin-runtime`, `plugins/*` |
| 7 | Enterprise Control Plane | `apps/control-plane`, `apps/admin-console` |
| 8 | Identity, distribution, device mgmt | `crates/aigw-identity`, `aigw-distribution` |
| 9 | Audit, analytics, observability | `crates/aigw-observability`, `aigw-audit` |
| 10 | Quality & enterprise integrations | `integrations/*`, `plugins/*` |
| 11 | Advanced agent & IDE integrations | `adapters/*` |
| 12 | Production hardening & release | `deployment/*` |

Tam faz detayları master plan §19'da. MVP kapsamı §21'de.

## Lisans

[MIT](LICENSE).
