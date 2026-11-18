# Security & Threat Model

Master plan §15'in özeti. Tam liste için master plan'a bakın.

## Güven sınırları
- Model çıktısı, agent tool argümanları, repository içeriği ve MCP yanıtları
  **untrusted input**'tur.
- User/device identity agent beyanından değil güvenilir mekanizmadan doğrulanır.
- Policy bundle imzası doğrulanmadan uygulanmaz.

## Başlıca tehditler (§15.1)
Native write/shell bypass · interpreter üzerinden FS erişimi · symlink/traversal ·
TOCTOU · subagent bypass · direct external MCP · malicious MCP output ·
prompt injection · credential exposure · network exfiltration · gateway
termination · local policy tampering · plugin supply-chain · audit tampering ·
identity spoofing · policy downgrade · malicious model provider.

## Katmanlar (§15.2)
Agent native restriction → controlled MCP tools → local execution broker →
OS sandbox → FS isolation → process allowlist → network egress policy → managed
endpoint → signed policy bundles → plugin signing/sandbox → device mTLS →
CI/CD enforcement → audit integrity.

## Yetkili kullanıcı gerçeği (§15.4)
Tam admin/root yetkili kötü niyetli kullanıcıya karşı local daemon tek başına
mutlak koruma sağlamaz. E4 için MDM/endpoint policy + OS policy + managed
credentials + controlled runtime + CI/CD gates birlikte gereklidir.

Bypass test matrisi: `tests/bypass/`.
