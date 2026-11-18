# Architecture Decision Records

Master plan Appendix B'den türetilmiştir; ADR-009 bu scaffold'a özgüdür.

## ADR-001 — Gateway-first architecture
**Karar:** Tool execution Gateway birincil enforcement sınırıdır.
**Gerekçe:** Tek başına LLM proxy, lokal tool execution'ı kontrol edemez.
**Sonuç:** Her agent mutasyonları Gateway'e yönlendirmeli veya native/OS enforcement ile korunmalıdır.

## ADR-002 — Agent ve model provider ayrımı
**Karar:** Agent Adapter ve Model Provider Adapter bağımsız soyutlamalardır.
**Gerekçe:** Ollama/LM Studio/vLLM model runtime'ıdır; Continue/Cline/Claude Code agent runtime'ıdır.
**Sonuç:** Bir agent, governance mantığı değişmeden birden çok model provider kullanabilir.

## ADR-003 — MCP ortak tool interface, tek güvenlik mekanizması değil
**Karar:** MCP tercih edilen birlikte çalışır tool yüzeyidir; enforcement ayrıca native tool restriction ve OS/runtime kontrolü gerektirir.
**Gerekçe:** MCP native tool'ları otomatik intercept etmez.

## ADR-004 — ~~Rust~~ → Go local runtime (bkz. ADR-009)
**Orijinal karar (plan):** Local daemon ve execution bileşenleri Rust.
**Gerekçe:** Tek binary dağıtım, kaynak verimliliği, güçlü tip sistemi.
**Durum:** Bu scaffold'da ADR-009 ile Go tercih edildi.

## ADR-005 — Modular monolith Control Plane
**Karar:** İlk Control Plane sürümü modular monolith.
**Gerekçe:** Domain sınırları net kalırken operasyonel karmaşıklığı azaltır.

## ADR-006 — Kritik policy için deterministik enforcement
**Karar:** Kritik allow/deny kararları deterministik validator ve güvenilir kanıta dayanmalıdır.
**Gerekçe:** Tek başına LLM evaluator çıktısı güvenilir bir güvenlik sınırı değildir.

## ADR-007 — İmzalı policy bundle'ları
**Karar:** Local runtime yalnızca doğrulanmış policy bundle uygular.
**Gerekçe:** Tampering'i önler ve offline çalışmayı destekler.

## ADR-008 — Enforcement capability şeffaflığı
**Karar:** Her provider adapter'ı doğrulanmış capability ve enforcement seviyesini yayınlar.
**Gerekçe:** "Entegrasyon mevcut" ile "tüm operasyonlar enforce ediliyor" karıştırılmamalıdır.

## ADR-009 — Implementation dili: Go
**Karar:** Bu monorepo scaffold Rust yerine **Go** ile kuruldu.
**Gerekçe:** Proje sahibinin açık tercihi ("go ile yapacaksın"). Plan §16 Control
Plane için zaten Spring Boot/Go'ya izin verir; Go tek toolchain ile hem local
runtime hem control-plane hem CLI'ı kapsar, hızlı derleme ve kolay dağıtım sağlar.
**Sonuç:** `crates/` altındaki modüller Go paketidir (isim, plandaki modül
haritasıyla izlenebilirlik için korundu). Sandbox/WASM gibi sistem-seviyesi
bileşenler için gerekirse ileride cgo veya ayrı yardımcı process değerlendirilir.
