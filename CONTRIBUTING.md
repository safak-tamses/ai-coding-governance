# Katkı rehberi

## Geliştirme
```bash
go build ./...      # tüm Go paketleri
go test ./...       # testler
go vet ./...        # statik analiz
cd apps/admin-console && npm install && npm run dev
```

## Yeni agent adapter'ı
`adapters/<id>/` altında `aigwacf.AgentAdapter`'ı uygula (core'u değiştirme).
`BaseAdapter`'ı embed et, yalnızca desteklediğin metodları override et. Capability
manifest değerleri conformance testinden gelir. Bkz. `docs/adapter-sdk/README.md`.

## Commit
Küçük, odaklı commit'ler. Her modül kendi fazına göre doldurulur (kök README →
faz haritası). Scaffold stub'ları `ErrNotImplemented`/`501` döndürerek sessizce
başarılı görünmemelidir.
