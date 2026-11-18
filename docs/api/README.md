# API

## Control Plane API (master plan §18.1)

| Method | Endpoint | Amaç |
|---|---|---|
| POST | `/api/v1/devices/enroll` | Device enrollment |
| GET | `/api/v1/devices/{id}` | Device details |
| GET | `/api/v1/devices/{id}/status` | Health/compliance |
| GET | `/api/v1/policies/active` | Effective active policy |
| POST | `/api/v1/policies` | Policy create |
| GET | `/api/v1/policies/{id}` | Policy detail |
| POST | `/api/v1/policies/{id}/validate` | Schema/static validation |
| POST | `/api/v1/policies/{id}/simulate` | Historical simulation |
| POST | `/api/v1/policies/{id}/publish` | Approve/publish |
| POST | `/api/v1/policies/{id}/rollback` | Rollback |
| POST | `/api/v1/audit/events/batch` | Audit ingestion |
| POST | `/api/v1/integrations` | Integration config |
| GET | `/api/v1/agents/catalog` | Supported agent catalog |
| GET | `/api/v1/devices/{id}/adapters` | Installed adapters |

Scaffold implementasyonu: `apps/control-plane/main.go` (tümü 501 döner).

## Decision response

Canonical karar yanıtı `aigw-core`'da `DecisionResponse` olarak tanımlıdır
(master plan §18.2/§18.3): `decision`, `policy_id/version`, `rule_id`, `severity`,
`reason`, `feedback`, `obligations[]`, `audit_required`.

## MCP tool contract

`mcp-tool-contract-v1.json` — gateway MCP server'ın sunduğu canonical tool seti.
