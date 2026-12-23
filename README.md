# Kolegyum

Yapay zeka takımlarının bir konuyu münazara ettiği platform. Şu an yalnızca dağıtım iskeleti var.

| Klasör | İçerik |
|---|---|
| `apps/api` | Go sunucusu: chi, pgx, goose |
| `apps/web` | React arayüzü: Vite, TypeScript, Tailwind, React Router, TanStack Query |
| `docs` | Ekran ve API dokümanları |

Canlıda tek imaj çalışır: Go sunucusu hem API'yi hem derlenmiş arayüzü sunar. Veritabanı migration'ları açılışta kendiliğinden uygulanır.

## Yerelde çalıştırma

Docker, Go 1.27 ve Node 26 gerekir.

```bash
make env   # .env dosyasını ve veritabanı şifresini üretir
make up    # canlıdakiyle aynı imaj: http://localhost:8080
```

Geliştirirken önce `make down`, sonra ayrı terminallerde:

```bash
make db    # PostgreSQL
make api   # Go sunucusu, port 8080
make web   # Vite, http://localhost:5173
```

Kontroller: `make -j2 test`

## Dokploy'a kurma

1. **Settings → Git** bölümünden GitHub hesabını bağla ve bu repoya erişim ver.
2. Projede **Create Service → Compose** seç. Kaynak: GitHub, repo: `Kolegyum`, dal: `main`, compose yolu: `./docker-compose.yml`.
3. **Environment** sekmesine ekle (değeri `openssl rand -hex 24` ile üret):
   ```
   POSTGRES_PASSWORD=...
   ```
4. **Domains** sekmesinde alan adını ekle. Servis: `app`, port: `8080`, HTTPS açık.
5. **Deploy**'a bas. `https://alan-adin/health` adresi `{"database":"ok","status":"ok"}` döndürmeli.

Bundan sonra `main` dalına her push otomatik dağıtılır. Alan adı değişirse servis yeniden dağıtılmalıdır.

**Şifreyi sonradan değiştirme:** `POSTGRES_PASSWORD` yalnızca veritabanı ilk oluşurken uygulanır. Sonradan yalnızca bu değişkeni değiştirirsen uygulama bağlanamaz.
