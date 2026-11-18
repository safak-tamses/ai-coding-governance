# Mimari

Bu doküman master plan'ın (§3–§5, §7–§13) özet mimari görünümüdür. Tam metin
kök dizindeki `AI_Coding_Governance_Platform_Master_Plan.md` dosyasındadır.

![Gateway concept](images/hero-gateway.png)

## Control Plane vs Data Plane (§3.3)

- **Control Plane** — merkezi policy yönetimi, kimlik, cihaz kaydı, policy
  compile/sign/distribution, entegrasyon konfigürasyonu, raporlama.
- **Data Plane** — geliştirici makinesindeki Local Governance Runtime; tool
  request değerlendirme, execution, validation, lokal audit.

Kaynak kodu varsayılan olarak Control Plane'e gitmez.

## Hedef tool-execution akışı (§3.1)

```mermaid
flowchart TD
    A[Developer / IDE] --> B[Agent Runtime]
    B -->|MCP tool call / native event| C[Agent Compatibility Framework]
    C --> D[Canonical Request Normalizer]
    D --> E[Identity & Workspace Resolver]
    E --> F[Policy Runtime]
    F -->|DENY| G[Agent Feedback]
    F -->|APPROVAL| H[Approval UI]
    F -->|ALLOW| I[Execution Broker]
    I --> J[Sandbox Manager]
    J --> K[Controlled Workspace]
    K --> L[Post-execution checks]
    L --> M[Audit Event]
    M --> N[Agent Result]
```

## Local Governance Runtime modülleri (§7.2)

```mermaid
flowchart LR
    AH[agent-host] --> MCP[mcp-server]
    MCP --> RN[request-normalizer]
    RN --> IC[identity-context]
    IC --> PR[policy-runtime]
    PR --> TR[tool-router]
    TR --> FB[filesystem-broker]
    TR --> PB[process-broker]
    FB --> SB[sandbox-manager]
    PB --> SB
    TR --> VR[validator-runtime]
    VR --> PL[plugin-runtime]
    PR --> PC[policy-cache]
    TR --> AS[audit-store]
    AS --> CP[control-plane-client]
    AS --> OB[observability]
```

## Enforcement seviyeleri (§5.4)

![Enforcement levels E0-E4](images/enforcement-levels.png)

| Seviye | Garanti |
|---|---|
| E0 Observe | Yalnızca gözlem |
| E1 Advisory | Uyarı; bypass mümkün |
| E2 Native | Agent permission/hook/tool |
| E3 Runtime | Kontrollü execution + OS sandbox |
| E4 Enterprise | E3 + MDM/endpoint + network + CI |

## Faz bağımlılıkları (§20)

```mermaid
flowchart TD
    P0[P0 Feasibility] --> P1[P1 ACF] --> P2[P2 Gateway Core]
    P2 --> P3[P3 Execution & Sandbox]
    P2 --> P4[P4 Multi-Agent]
    P3 --> P5[P5 Policy Runtime]
    P4 --> P5
    P5 --> P6[P6 Plugins]
    P5 --> P7[P7 Control Plane]
    P7 --> P8[P8 Identity & Distribution] --> P9[P9 Audit & Analytics]
    P6 --> P10[P10 SDLC Integrations]
    P8 --> P10
    P4 --> P11[P11 IDE Expansion]
    P3 --> P12[P12 Production]
    P9 --> P12
    P10 --> P12
    P11 --> P12
```

## İlgili dokümanlar

- [API](../api/README.md) · [Adapter SDK](../adapter-sdk/README.md)
- [Security & threat model](../security/README.md)
- [Policies](../policies/README.md) · [ADR'ler](../decisions/README.md)
