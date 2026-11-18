# aigw-audit

Local audit store and encrypted event queue (SQLite).

Writes canonical audit events locally, applies data minimization/redaction, and batches to the Control Plane with retry/backpressure; fail-closed when unavailable per policy (master plan §13).

**Durum:** scaffold. Gerçek implementasyon, kök `README.md`'deki faz haritasında
bu modüle atanan fazda tamamlanır.
