# Kolegyum

Yapay zeka takımlarının bir konuyu münazara ettiği platform. Her takımın bir lideri ve alt agent'ları vardır; her tur araştırır, sunar ve rakiplerine cevap verirler. Kaynakları denetçi kontrol eder, jüri puanlar. Bir takım kazanma eşiğini aşınca gerekçeli karar çıkar.

| Klasör | İçerik |
|---|---|
| `apps/api` | Go sunucusu: chi, pgx, goose |
| `apps/web` | React arayüzü: Vite, TypeScript, Tailwind, React Router, TanStack Query; canlıda nginx sunar |
| `docs/ui` | Ekran dokümanı ve tasarım dosyaları |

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

Kontroller (`make db` açıkken): `make -j2 test`. SQL sorguları değişince: `make sqlc`.

### Para harcamadan deneme

`make fake`, gerçek model kullanmayan bir sağlayıcı açar. Uygulamada **Sağlayıcılar → Sağlayıcı ekle** ile `http://localhost:8082/v1` adresini, tür olarak "Sohbet ve karar"ı seç; token boş kalsın. Konuya eklenen işaretler özel durumları oluşturur:

| İşaret | Durum |
|---|---|
| `[çekil]` | Son takım 2. turda çekilir |
| `[agent-hata]` | Bir alt agent hata verir, takım eksik raporla sürer |
| `[bakiye]` | Jüri modellerinin bakiyesi biter, münazara durur |
| `[denk]` | Takımlar eşit puan alır |

Aynı komut sahte MCP sunucuları da açar: `http://localhost:8082/mcp` (giriş istemez), `/sse` (eski taşıma biçimi), `/mcp-token` (token: `mcp-deneme-1234`) ve `/mcp-oauth` (OAuth; izni kendiliğinden verir).

`make api` Jina aramalarını da sahte servise yollar. Anahtarlar: `jina_deneme-1234` (çalışır), `jina_bakiyesiz` (bakiye yok); diğerleri reddedilir. Gerçek Jina ile denemek için: `make api JINA_URL=`

## Araçlar

**MCP ve Araçlar** sekmesindeki **Araçlar** bölümü, uygulamayla gelen araçları ve ayarlarını gösterir. Hangi agent'ın hangi aracı kullanacağı **Takım Şablonları**'nda, lider dahil her agent için ayrı seçilir.

| Araç | Gereken |
|---|---|
| Web araması | OpenRouter ve **Ayarlar**'da web araması modeli |
| Web sayfası okuma | Yok |
| Jina AI araması | [Jina](https://jina.ai) API anahtarı. Aramalar Jina bakiyesinden düşer, münazara maliyetine eklenmez |

### Yeni araç ekleme

1. `apps/api/internal/tools` içinde `Tool` arayüzünü uygulayan bir tür yaz. `Spec` aracın adını, modele verilen tanımını, anahtarını ve ayarlarını bildirir; `Run` aracı çalıştırır. Örnek: `jina.go`.
2. Türü `tools.go` içindeki `New` listesine ekle.

Ayar ekranı, anahtarın şifrelenmesi, şablondaki seçim ve kaynakların rapora yazılması bu tanımdan çalışır; başka yerde değişiklik gerekmez.

## MCP

**MCP ve Araçlar** sekmesinden uzak MCP sunucuları (Streamable HTTP veya SSE) bağlanır; yerel komutla çalışan sunucular desteklenmez.

1. Sunucuyu ekle. Kimlik doğrulama olarak token (istenirse özel başlıkla) veya OAuth seçilebilir. OAuth'ta sunucu otomatik istemci kaydını desteklemiyorsa dönüş adresi `https://ALAN-ADIN/api/mcp/callback` olan bir istemci oluşturup kimliğini gir.
2. Agent'ların kullanacağı araçları aç. Araçlar kapalı gelir; açık araçlar onay sorulmadan çağrılır.
3. **Takım Şablonları**'nda lider ve alt agent'lar için hangi sunucuların kullanılacağını seç.

Her çağrının sonucu saklanır. Raporlar sonuca `mcp://` linkiyle atıf yapar, denetçi iddiayı bu sonuçla karşılaştırır.

## Kolegyum'u başka bir AI aracından kullanma

Kolegyum'un kendisi de bir MCP sunucusudur (Streamable HTTP): `https://ALAN-ADIN/api/mcp-server`

**MCP ve Araçlar** sekmesindeki **Kolegyum'a bağlan** bölümünden erişim anahtarı oluştur; pencere Claude Code, Claude, Codex ve JSON ayarı kullanan araçlar için hazır komutu gösterir. Araç anahtarı `Authorization: Bearer <anahtar>` başlığıyla gönderir.

| İş | Araçlar |
|---|---|
| Hazırlık | `get_overview`, `list_models`, `suggest_teams` |
| Münazara | `start_debate`, `list_debates`, `get_debate` (aşama, puanlar, sonuç), `get_round`, `get_report`, `add_comment`, `stop_debate`, `retry_debate` |
| Şablonlar ve jüri | `get_team_template`, `save_team_template`, `get_jury`, `save_jury`, `get_debate_template`, `save_debate_template` |

- Bu adres `BASIC_AUTH` parolasını sormaz, yalnızca erişim anahtarıyla açılır. Anahtarın özeti saklanır; kaybolursa sil ve yenisini oluştur.
- Anahtarı olan araç münazara başlatarak model bakiyeni harcayabilir. Şablon silemez; sağlayıcıları, token'ları ve ayarları değiştiremez.

## Kod haritası (`apps/api/internal`)

| Paket | Görevi |
|---|---|
| `engine` | Münazara akışı (`debate.go`), agent döngüsü (`agent.go`), denetim ve jüri (`judge.go`), puan hesabı (`scoring.go`), sabit talimatlar (`prompts.go`) |
| `llm` | OpenRouter ve OpenAI uyumlu istemci |
| `mcpserver` | Kolegyum'un MCP sunucusu; araçlar uygulamanın API'sini süreç içinden çağırır |
| `defaults` | Hazır takım şablonları, jüri ve ayarlar |
| `httpapi` | REST uçları ve canlı bildirim (SSE) |
| `tools` | Kodla eklenen araçlar ve ortak arayüzleri |
| `webpage` | Agent'ların ve denetçinin sayfa okuması; iç ağ adreslerini engeller |
| `secret` | Token şifreleme |

Tamamlanan her iş veritabanına yazılır. Sunucu yeniden başlarsa münazara kaldığı yerden devam eder; yalnızca yarım kalan iş yinelenir.

## Dokploy'a kurma

1. **Settings → Git** bölümünden GitHub hesabını bağla ve bu repoya erişim ver.
2. Projede bir **PostgreSQL** servisi oluştur ve deploy et. **Internal Connection URL** değerini kopyala.
3. Aynı sunucuda bir **Compose** servisi oluştur. Kaynak: GitHub, repo: `Kolegyum`, dal: `main`, compose yolu: `./docker-compose.yml`.
4. **Environment** sekmesine ekle:
   ```
   DATABASE_URL=<Internal Connection URL>
   ENCRYPTION_KEY=<en az 32 karakter>
   BASIC_AUTH=<kullanici:parola>
   ```
   - `ENCRYPTION_KEY` sağlayıcı token'larını, araç anahtarlarını ve MCP giriş bilgilerini şifreler. `openssl rand -base64 32` ile üret ve sakla: değişirse token'ların yeniden girilmesi gerekir.
   - `BASIC_AUTH` bütün siteyi parolayla korur. Uygulamada giriş ekranı olmadığı için bunu boş bırakırsan adresi bilen herkes senin bakiyenle münazara başlatabilir. Parolada `$` kullanma; Compose onu değişken sanar.
5. **Domains** sekmesinde alan adını ekle. Servis: `kolegyum-web`, port: `80`, HTTPS açık. API'ye alan adı verme.
6. **Deploy**'a bas. `https://alan-adin/api/health` adresi `{"database":"ok","status":"ok"}` döndürmeli.

7. Uygulamada **Sağlayıcılar**'dan sağlayıcını ekle, **Ayarlar**'dan web araması modelini ve **Jüri ve Denetçi**'den jüri modellerini seç.

Bundan sonra `main` dalına her push otomatik dağıtılır. Alan adı değişirse servis yeniden dağıtılmalıdır.

## Health check

| Servis | Adres | Ne zaman sağlıksız |
|---|---|---|
| `kolegyum-api` | `/api/health` | Sunucu cevap vermiyor veya veritabanına ulaşamıyor |
| `kolegyum-web` | `/healthz` (container içi) | nginx cevap vermiyor |

Web'in kontrolü bilerek API'ye bakmaz: API düşse de site açılır ve hatayı gösterebilir.
