# crates

Çekirdek kütüphane paketleri (Go). İsimlendirme plandaki modül haritasıyla (§7.2)
birebir izlenebilirlik için korunmuştur. Bağımlılık yönü: her paket `aigw-core`'a,
adapter'lar `aigw-agent-acf`'e, plugin'ler `aigw-validation`'a dayanır.

Liste ve sorumluluklar için kök `README.md` → "Çekirdek paketler".

**Durum:** scaffold. `aigw-core`, `aigw-agent-acf`, `aigw-validation` gerçek tip
ve sözleşmeleri içerir; diğerleri stub.
