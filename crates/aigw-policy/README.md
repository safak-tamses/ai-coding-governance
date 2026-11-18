# aigw-policy

Policy runtime: deterministic evaluation of corporate rules.

Loads YAML policies, compiles them, evaluates ALLOW/DENY/APPROVAL/TRANSFORM via an OPA/Rego- or Cedar-like engine, and resolves scope precedence (org→BU→dept→project→repo→lang). Critical security deny rules cannot be overridden by a lower-scope allow (master plan §9).

**Durum:** scaffold. Gerçek implementasyon, kök `README.md`'deki faz haritasında
bu modüle atanan fazda tamamlanır.
