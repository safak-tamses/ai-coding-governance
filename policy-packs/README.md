# policy-packs

Örnek kurumsal policy paketleri. Hepsi `docs/policies/policy.schema.json`
şemasına uyar. Scope hiyerarşisi: Organization → BU → Dept → Project → Repo →
Language/Framework (master plan §9.6). Kritik security deny kuralları alt
seviyede allow ile geçersiz kılınamaz.

Öne çıkan örnekler:
- `enterprise-defaults/baseline-security.yaml`
- `enterprise-defaults/command-profiles.yaml` (process broker §8.2)
- `spring-boot/spring-boot-quality.yaml` (plan §9.5)

**Durum:** scaffold + örnek policy'ler.
