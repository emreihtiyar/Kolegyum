# Kolegyum

Yapay zeka takımlarının bir konuyu münazara ettiği platform. Şu an yalnızca dağıtım iskeleti var.

| Klasör | İçerik |
|---|---|
| `apps/api` | Go sunucusu: chi, pgx, goose |
| `apps/web` | React arayüzü: Vite, TypeScript, Tailwind, React Router, TanStack Query; canlıda nginx sunar |
| `docs` | Ekran ve API dokümanları |

```
tarayıcı → kolegyum-web (nginx) ─┬─ React dosyaları
                                 └─ /api/* → kolegyum-api (Go) → PostgreSQL
```

Tarayıcı tek adres görür, bu yüzden CORS ayarı gerekmez. Veritabanı migration'ları API açılırken kendiliğinden uygulanır.

## Yerelde çalıştırma

Docker, Go 1.27 ve Node 26 gerekir.

```bash
make up    # canlıdaki imajlar ve yerel veritabanı: http://localhost:8080
```

Geliştirirken ayrı terminallerde:

```bash
make db                        # PostgreSQL
make api                       # Go sunucusu, port 8081
cd apps/web && npm install     # yalnızca ilk sefer
make web                       # http://localhost:5173, /api isteklerini 8081'e iletir
```

Kontroller: `make -j2 test`

## Dokploy'a kurma

1. **Settings → Git** bölümünden GitHub hesabını bağla ve bu repoya erişim ver.
2. Projede bir **PostgreSQL** servisi oluştur ve deploy et. **Internal Connection URL** değerini kopyala.
3. Aynı sunucuda bir **Compose** servisi oluştur. Kaynak: GitHub, repo: `Kolegyum`, dal: `main`, compose yolu: `./docker-compose.yml`.
4. **Environment** sekmesine ekle:
   ```
   DATABASE_URL=<Internal Connection URL>
   ```
5. **Domains** sekmesinde alan adını ekle. Servis: `kolegyum-web`, port: `80`, HTTPS açık. API'ye alan adı verme.
6. **Deploy**'a bas. `https://alan-adin/api/health` adresi `{"database":"ok","status":"ok"}` döndürmeli.

Bundan sonra `main` dalına her push otomatik dağıtılır. Alan adı değişirse servis yeniden dağıtılmalıdır.

## Health check

| Servis | Adres | Ne zaman sağlıksız |
|---|---|---|
| `kolegyum-api` | `/api/health` | Sunucu cevap vermiyor veya veritabanına ulaşamıyor |
| `kolegyum-web` | `/healthz` (container içi) | nginx cevap vermiyor |

Web'in kontrolü bilerek API'ye bakmaz: API düşse de site açılır ve hatayı gösterebilir.
