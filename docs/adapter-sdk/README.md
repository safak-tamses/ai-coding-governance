# Adapter SDK

Yeni bir agent eklemek, **core kodu değiştirmeden** `adapters/<id>/` altında
`aigwacf.AgentAdapter`'ı uygulamakla olur (Phase 1 kabul kriteri).

## Sözleşme

```go
type AgentAdapter interface {
    ID() string
    Capabilities() CapabilityManifest
    Detect(ctx) (AgentInstallation, error)
    InspectVersion(ctx, AgentInstallation) (AgentVersion, error)
    InstallGateway(ctx, GatewayConfig) (InstallReport, error)
    RestrictNativeTools(ctx, EnforcementConfig) (EnforcementReport, error)
    VerifyEnforcement(ctx) (VerificationReport, error)
    UninstallGateway(ctx) (UninstallReport, error)
}
```

`BaseAdapter`'ı embed ederek yalnızca desteklediğin metodları override et.

## Kurallar

1. Yalnızca gerçekten desteklenen capability'leri raporla (§5.1, §5.3).
2. Manifest değerleri **conformance testinden** üretilir, beyandan değil.
3. Kurulum idempotent olmalı; orijinal config yedeklenmeli; uninstall yalnızca
   Gateway'in yönettiği kısmı geri almalı (§5.2).
4. `before_tool` event'i olması OS-level enforcement anlamına gelmez.
