# aigw-mcp

MCP server exposing the canonical tool set to agents.

Serves workspace.*, process.*, git.*, quality.* and policy.* tools over MCP and validates each call against its JSON Schema before routing. MCP is the common interface, not the sole enforcement mechanism (ADR-003).

**Durum:** scaffold. Gerçek implementasyon, kök `README.md`'deki faz haritasında
bu modüle atanan fazda tamamlanır.
