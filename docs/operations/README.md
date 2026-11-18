# Operations

Runbook'lar (master plan §12.4 offline davranışı, §22 NFR, §12 §23 dağıtım).

## Kurulum / yaşam döngüsü
```bash
aigw install && aigw start && aigw status && aigw doctor
aigw enroll --organization <org> --enrollment-token <token>
```

## Offline davranış (§12.4)
| Durum | Davranış |
|---|---|
| Control Plane erişilemiyor | Son geçerli imzalı policy ile devam |
| Kritik policy süresi doldu | Mutating işlemler fail-closed |
| Audit API erişilemiyor | Şifreli lokal queue |
| Gateway durdu | Kontrollü execution engellenir |
| Bundle imzası geçersiz | Bundle reddedilir; önceki korunur |

**Durum:** scaffold runbook'ları.
