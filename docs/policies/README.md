# Policies

- `policy.schema.json` — canonical policy JSON Schema (§9.5, §11.3). Policy
  Builder formu ve YAML editörü **aynı** şemayı üretir.
- Örnekler: `../../policy-packs/`.

## Policy / Validator / Action ayrımı (§9.1)
- **Policy** hangi standardın uygulanacağını tanımlar.
- **Validator** operasyonun standarda uygunluğunu doğrular.
- **Action** sonuçta ne yapılacağını belirler.

## Karar vs mod (§9.4)
`DENY` bir **karar** sonucudur; `BLOCK` bir **enforcement modudur**. Karıştırma.

## Yaşam döngüsü (§9.7)
DRAFT → SCHEMA_VALIDATION → STATIC_TESTS → SIMULATION → APPROVAL → PUBLISHED →
SIGNED → DISTRIBUTED → MONITORING → (ROLLBACK). Yeni kurallar önce OBSERVE/
simulation; kritik olanlar onay sonrası BLOCK.
