# AI Münazara Platformu: Ekranlar ve Özellikler

Bu doküman, arayüzü tasarlayacak agent için yazıldı. Ekranların **ne yapması gerektiğini** anlatır; renk, tipografi ve görsel stil tasarımcıya bırakılmıştır.

`[Varsayım]` ile işaretli maddeler ürün sahibiyle ayrıca konuşulmadı, tasarım sırasında değişebilir.

## 1. Ürün özeti

Kullanıcı bir konu girer. İki veya daha fazla yapay zeka takımı bu konuda farklı tarafları savunur. Her takımda bir **lider** ve ona bağlı **alt agent'lar** vardır. Jüri takımları puanlar; bir takım yeterince öne geçene kadar turlar devam eder.

**Bir turun akışı**

1. Lider konuyu alt agent'lara açıklar ve görev dağıtır.
2. Alt agent'lar web'de araştırma yapar, her biri lidere bir rapor verir.
3. Lider raporları birleştirip takımın sunumunu yazar.
4. **Denetçi**, sunumdaki kaynakların iddiaları gerçekten destekleyip desteklemediğini kontrol eder.
5. **Jüri** her takımı puanlar ve yorum yazar.
6. Sistem kazanma yüzdelerini hesaplar. Eşik aşıldıysa münazara biter, aşılmadıysa takımlar rakip raporlarını ve jüri yorumlarını alarak yeni tura başlar.

Takımlar 1-3. adımları **paralel** yürütür. 4. adım tüm takımların sunumu hazır olunca başlar.

### Terimler

| Terim | Anlamı |
|---|---|
| Takım | Bir tarafı savunan grup: 1 lider + alt agent'lar |
| Taraf | Takımın savunduğu görüş |
| Tur | Yukarıdaki akışın bir kez tamamlanması |
| Sunum | Liderin tur sonunda verdiği takım raporu |
| Jüri üyesi | LLM (puan + yazılı yorum) veya karar modeli (yalnızca puan) |
| Karar modeli | Metin yazmayan, olasılık ve puan döndüren model (ör. Jev) |
| Denetçi | Kaynak kontrolü yapan karar modeli |
| Eşik | Münazarayı bitiren kazanma yüzdesi |

### Genel gereksinimler

- Arayüz dili Türkçe.
- Giriş, kayıt ve profil ekranı **yok**. Tek sabit kullanıcı var.
- Takım sayısı 2 ile 8 arasında (üst sınır ayarlanabilir). Hiçbir ekran yalnızca iki takım varmış gibi tasarlanmamalı; **2, 3, 5 ve 8 takımla** çalışmalı.
- Her takımın tüm ekranlarda aynı kalan bir rengi ve adı olmalı. Renk tek ayırt edici olmamalı.
- Öncelik masaüstü. Mobilde en az münazara izleme, sonuç okuma ve durdurma rahat kullanılmalı. `[Varsayım]`
- Açık ve koyu tema. `[Varsayım]`

## 2. Ekran listesi

| # | Ekran | Amaç |
|---|---|---|
| E1 | Münazaralar | Ana sayfa; süren ve geçmiş münazaralar |
| E2 | Yeni Münazara | Konu, takımlar, jüri ve kuralların kurulumu |
| E3 | Canlı Münazara | Çalışan münazarayı izleme ve kontrol etme |
| E4 | Rapor Detayı | Alt agent raporu veya lider sunumunu okuma |
| E5 | Sonuç | Karar, gerekçe ve tüm sürecin özeti |
| E6 | Takım Şablonları | Şablonları listeleme ve yönetme |
| E7 | Şablon Düzenleme | Roller, prompt'lar, araçlar ve modeller |
| E8 | Jüri ve Denetçi | Varsayılan jüri kadrosu, prompt'lar ve denetçi |
| E9 | Sağlayıcılar | Model sağlayıcıları ve model listeleri |
| E10 | Ayarlar | Varsayılan kurallar |
| E11 | MCP ve Araçlar | Uzak MCP sunucuları, uygulamayla gelen araçların ayarları ve Kolegyum'a bağlanma anahtarları |

**Ana menü:** Münazaralar, Takım Şablonları, Jüri ve Denetçi, Sağlayıcılar, MCP ve Araçlar, Ayarlar. "Yeni Münazara" tuşuna her ekrandan ulaşılabilmeli. Süren münazara varsa menüde belli olmalı.

**Ana akış:** E1 → E2 → E3 → E5. E4, hem E3 hem E5 içinden açılır.

---

## E1. Münazaralar

**Listede her münazara için**
- Konu başlığı, takım adları ve tarafları
- Durum (bkz. bölüm 4)
- Sürüyorsa: kaçıncı tur olduğu ve o anki adım
- Bittiyse: kazanan, kazanma yüzdesi ve bitiş nedeni
- Tarih, tur sayısı, toplam maliyet (sağlayıcı bildiriyorsa)

**İşlemler**
- Yeni münazara başlatma
- Konuya göre arama; duruma göre filtreleme
- Münazarayı açma (sürüyorsa E3, bittiyse E5)
- Aynı kurulumla yeniden başlatma (E2 dolu açılır) `[Varsayım]`
- Silme (onay ister)

**Özel durumlar**
- **İlk kullanım:** Henüz sağlayıcı yoksa kullanıcı önce E9'a yönlendirilir.
- **Boş liste:** Ürünün ne yaptığını kısaca anlatır ve ilk münazaraya yönlendirir.
- Süren münazaralar listede öne çıkar.

---

## E2. Yeni Münazara

Kurulum beş bölümden oluşur. Adım adım sihirbaz ya da tek sayfa olması tasarımcının kararıdır. Kullanıcı bölümler arasında veri kaybetmeden geri dönebilmeli.

### Bölüm 1: Konu
- **Konu veya soru** (zorunlu)
- **Bağlam:** uzun metin alanı (isteğe bağlı)

### Bölüm 2: Takımlar ve taraflar
- Takım sayısını seçme, takım ekleme ve çıkarma
- Her takım için: ad, savunacağı taraf, takım şablonu, model
- **"Otomatik oluştur" tuşu:** Konuya göre takım sayısını, tarafları ve şablonları önerir
  - Öneri hazırlanırken yükleniyor durumu
  - Kısa bir gerekçe
  - Tüm alanlar öneriden sonra düzenlenebilir
  - Kullanıcı elle bir şey girdiyse üzerine yazmadan önce sorar
- Parçalı otomasyon: Kullanıcı takım sayısını kendisi seçip yalnızca tarafları otomatik doldurabilir
- Seçilen şablonun rollerini önizleme

### Bölüm 3: Modeller
- Varsayılan: tüm takımlar aynı modeli kullanır (tek seçim)
- İsteğe bağlı: takım bazında farklı model
- Takımlar farklı model kullanıyorsa sonucun adil olmayabileceğini belirten bir not
- Modeller **model seçiciden** gelir (bkz. bölüm 3)

### Bölüm 4: Jüri ve denetçi
- E8'deki varsayılan kadro dolu gelir: 3 LLM + 1 karar modeli
- Jüri üyesi ekleme, çıkarma ve modelini değiştirme
- **En az bir LLM jüri zorunlu**, çünkü yazılı yorumlar yalnızca LLM'den gelir
- Denetçi modeli ve kaynak kabul sınırı (varsayılan %60)
- Karar modeli yoksa: jüri yalnızca LLM'lerle kurulur, denetçi için LLM seçilir ve kullanıcı bilgilendirilir

### Bölüm 5: Kurallar

| Alan | Varsayılan |
|---|---|
| Kazanma eşiği | Takım sayısına göre: 2 → %70, 3 → %55, 4 → %45, 5 → %38 |
| En az tur | 2 (daha düşük olamaz) |
| En fazla tur | 5 |

- Eşik, takım sayısı değişince güncellenir. Kullanıcı elle değiştirdiyse korunur ve "varsayılana dön" seçeneği çıkar.

### Başlatma
- Seçimlerin özeti
- Tur başına ve en fazla tur için yaklaşık agent çalışması sayısı
- "Münazarayı başlat" tuşu; eksik alan varsa ilgili bölümü işaret eder

---

## E3. Canlı Münazara

Ürünün en önemli ekranı. Kullanıcı şunları ilk bakışta anlamalı: **hangi turdayız, şu an ne oluyor, kim önde, eşiğe ne kadar kaldı?**

### Üst bilgi ve kontroller
- Konu, tur sayısı ("Tur 2 / en fazla 5"), geçen süre, maliyet
- Adım göstergesi: Araştırma → Sunum → Kaynak denetimi → Jüri → Karar
- **Hemen kes:** Onay ister. Karar üretilmez, o ana kadarki kayıt saklanır.
- **Tur sonunda kes:** Tur tamamlanır ve jüri nihai kararını verir. Basıldıktan sonra "bu tur sonunda bitecek" durumu görünür ve geri alınabilir. `[Geri alma: Varsayım]`
- **Yorum gönder** (aşağıda)

### Skor durumu
- Her takımın güncel kazanma yüzdesi; toplam %100
- Eşiğin görünür işareti
- Turlara göre yüzde değişimi
- İlk jüri değerlendirmesinden önce: "henüz puan yok" durumu

### Takım alanı (her takım için)
- Ad, renk, taraf, yüzde
- Lider ve alt agent'lar; her birinin rolü ve durumu
- Çalışan agent'ın o anki işi (ör. "Web'de arıyor: …", "Rapor yazıyor")
- Liderin her alt agent'a verdiği görev
- Tamamlanan raporların kısa özeti; tıklanınca E4 açılır
- Hata veren agent için uyarı: "Takım eksik raporla devam ediyor"
- Çekilen takım için belirgin "çekildi" durumu; önceki raporları açık kalır

### Kaynak denetimi
- Takım bazında destekleyen, desteklemeyen ve erişilemeyen kaynak sayıları
- Detayda: iddia, link, sonuç, destekleme olasılığı

### Jüri değerlendirmesi
- Her jüri üyesi için takımlara verilen puanlar ve ölçüt dökümü (bkz. bölüm 3, puan kartı)
- LLM jürilerin yorumları: güçlü yönler ve eksikler
- Karar modelinde yorum alanı yerine "yazılı yorum üretmez" bilgisi
- Ortalama kazanma yüzdeleri ve karar: "Eşik aşılmadı, Tur 3 başlıyor" gibi

### Yorum gönderme
- Metin alanı ve "Gönder"
- Yorumun **bir sonraki turda** bütün takımlara ve jüriye gideceği açıkça yazmalı
- Bekleyen yorum görünür; tur başlayana kadar düzenlenip silinebilir `[Varsayım]`
- Gönderilen yorumlar ait oldukları turda görünür
- Son turda veya "Tur sonunda kes" seçiliyken pasif olur ve nedeni yazılır

### Turlar arasında gezinme
- Önceki turların tüm içeriği açılabilir
- Eski turu inceleyen kullanıcı otomatik olarak canlı tura atılmaz; "canlı tura dön" seçeneği bulunur

### Bağlantı ve süreklilik
- Sayfa kapatılsa da münazara sunucuda devam eder; geri dönünce güncel durum açılır
- Bağlantı koparsa bunu ve yeniden bağlanmayı gösterir
- Münazara bittiğinde sonuç bildirilir ve E5'e geçiş sunulur

### Çok takım kuralı
2 takımda yan yana karşılaştırma yeterli olabilir. 5-8 takımda tüm takımların özeti aynı anda görünmeli, ayrıntı seçilen takım için açılmalı.

---

## E4. Rapor Detayı

Yan panel veya ayrı sayfa olabilir. Uzun metin rahat okunmalı.

**Alt agent raporu**
- Takım, rol, tur, kullanılan model
- Liderin verdiği görev
- Rapor metni (Markdown: başlık, liste, tablo, link)
- Yapılan aramalar ve kullanılan kaynaklar

**Lider sunumu**
- Takımın o turdaki sunumu
- Dayandığı alt agent raporlarına geçiş
- İddiaların yanında kaynak denetimi işareti
- 2. turdan itibaren rakiplere verilen cevaplar ve savunmada değişen noktalar

**İşlemler:** kopyalama, aynı takımın önceki veya sonraki turuna geçme, aynı turdaki diğer takıma geçme.

---

## E5. Sonuç

**Karar**
- Kazanan takım, tarafı ve kazanma yüzdesi. Beraberlik yoktur.
- Tüm takımların son yüzdeleri
- Bitiş nedeni (bölüm 4)
- Karar zorunlu verildiyse (en fazla tur, tıkanma veya tur sonunda kesme) eşiğin aşılmadığı açıkça belirtilir

**Gerekçe**
- Jürinin nihai açıklaması: neden kazandı, belirleyici argümanlar
- Kaybeden takımların en güçlü noktaları ve eksikleri
- Jüri üyelerinin ayrıştığı noktalar

**Süreç**
- Turlara göre yüzde grafiği
- Her tur için: raporlar, sunumlar, kaynak denetimi, puan kartları, yorumlar
- Kullanıcının gönderdiği yorumlar
- Toplam süre, tur sayısı, maliyet

**Kurulum:** Kullanılan şablon, prompt ve modellerin başlangıç anındaki kopyası (salt okunur).

**İşlemler:** aynı kurulumla yeniden başlatma `[Varsayım]`, silme.

**"Hemen kes" ile duran münazara:** Kazanan gösterilmez. "Karar verilmeden durduruldu" bilgisi ve o ana kadarki kayıt görünür.

---

## E6. Takım Şablonları

- Şablon listesi: ad, açıklama, rol sayısı ve rol adları, varsayılan model
- Yeni şablon oluşturma, düzenleme, kopyalama, silme (onay ister)
- Hazır gelen şablonlar:

| Şablon | Alt agent'lar |
|---|---|
| Genel | Araştırmacı, veri ve istatistik uzmanı, karşı argüman uzmanı |
| Teknik | Mimar, performans ve maliyet uzmanı, güvenlik ve risk uzmanı |
| İş ve strateji | Pazar araştırmacısı, finans uzmanı, uygulama ve risk uzmanı |
| Toplum ve etik | Hukuk ve politika uzmanı, etik uzmanı, sosyal etki uzmanı |

- Boş durum: tüm şablonlar silindiyse yeni oluşturma veya hazır olanları geri yükleme `[Varsayım]`

---

## E7. Şablon Düzenleme

**Şablon bilgileri**
- Ad ve açıklama (otomatik seçim bu açıklamadan yararlanır)
- Takımın varsayılan modeli

**Lider** (zorunlu, silinemez)
- Ad, sistem prompt'u, model

**Alt agent'lar** (en az 1)
- Ekleme, çıkarma, kopyalama, sıralama
- Her biri için: rol adı, sistem prompt'u, model, kullanabileceği araçlar
- Araçlar: E11'deki araçlardan, lider dahil her agent için ayrı seçilir; ayarı eksik olanın yanında nedeni yazar
- MCP sunucuları: lider dahil her agent için ayrı seçilir; açık araç sayısı veya bağlantı sorunu yanında yazar
- Model seçilmezse "takımın modelini kullanır" yazar

**Prompt düzenleyici**
- Uzun metin için geniş alan, büyütme seçeneği
- Eklenebilir değişkenler: konu, bağlam, savunulan taraf, tur numarası, rakip raporları, jüri yorumları, kullanıcı yorumu `[Varsayım]`

**Kaydetme**
- Kaydedilmemiş değişiklik uyarısı
- Bilgi notu: "Değişiklikler yalnızca yeni münazaraları etkiler."
- Uyarı: Seçilen model araç kullanmayı desteklemiyorsa
- Uyarı: Seçilen model veya sağlayıcı artık yoksa

---

## E8. Jüri ve Denetçi

Yeni münazaralara dolu gelecek varsayılanlar burada düzenlenir.

**Jüri kadrosu**
- Üye ekleme, çıkarma; her üye için ad, tür (LLM veya karar modeli), model
- LLM üyeler için sistem prompt'u; karar modeli için puanlama talimatı
- En az bir LLM zorunlu
- LLM jürilerde farklı modeller kullanma önerisi
- Bilgi notu: Jürinin web erişimi yoktur, tüm oylar eşittir

**Puanlama ölçütleri** (bu sürümde salt okunur)

**Denetçi**
- Model (karar modeli, yoksa LLM), talimat, kaynak kabul sınırı (varsayılan %60)

---

## E9. Sağlayıcılar

**Liste:** ad, base URL, tür, bağlantı durumu, model sayısı, son yenilenme zamanı.

**Ekleme ve düzenleme**
- Ad
- Base API URL
- Token (yerel sağlayıcılarda boş bırakılabilir)
- Tür: sohbet, karar (Decision API) veya ikisi birden
- OpenRouter için hazır doldurma seçeneği
- **Bağlantıyı test et:** başarılı, hatalı token, ulaşılamıyor, desteklenmeyen API sonuçları ayrı gösterilir
- Kaydettikten sonra modeller otomatik çekilir

**Token güvenliği:** Kaydedilen token bir daha tam gösterilmez (ör. `••••a1b2`). Yalnızca yenisiyle değiştirilebilir.

**Modeller**
- "Modelleri yenile"
- Sağlayıcının modelleri: ad, tür, bağlam uzunluğu, fiyat, araç desteği (bilgi varsa)
- Arama
- Liste alınamıyorsa model adını elle ekleme

**Silme:** Sağlayıcı bir şablonda veya jüride kullanılıyorsa nerelerde kullanıldığı gösterilir ve onay istenir.

**Yardım notu:** Uygulama sunucuda çalışır. `localhost` adresi kullanıcının bilgisayarını değil sunucuyu gösterir.

---

## E10. Ayarlar

- Varsayılan en az ve en fazla tur
- Takım sayısı üst sınırı (varsayılan 8)
- Takım sayısına göre varsayılan eşikler
- Tıkanma kuralı: art arda 2 turda yüzdeler 3 puandan az değişirse karar verilir
- "Otomatik oluştur" için kullanılacak model
- Web araması için kullanılacak OpenRouter sağlayıcısı; yoksa arama yapılamayacağı uyarısı
- Varsayılanlara dönme

---

## E11. MCP ve Araçlar

Üç bölüm: MCP sunucuları, Araçlar, Kolegyum'a bağlan.

### MCP sunucuları

**Liste:** ad, adres, bağlantı durumu, kimlik doğrulama türü, açık ve toplam araç sayısı, son bağlantı zamanı. "Bağlantıyı dene" ve gerekiyorsa "Giriş yap".

**Ekleme ve düzenleme**
- Ad, sunucu adresi (yalnızca http veya https)
- Kimlik doğrulama: gerekmiyor, token (başlık adı değiştirilebilir), OAuth (istemci bilgileri isteğe bağlı)
- OAuth'ta kayıttan sonra sunucunun giriş sayfası açılır; dönüşte araç seçimi gösterilir

**Araç seçimi:** Araçlar kapalı gelir. Salt okunur olanlar işaretlidir ve tek tuşla açılabilir. Değişiklik yapabilen araçlar için uyarı gösterilir.

**Silme:** Sunucuyu kullanan agent'lar gösterilir ve onay istenir.

**Raporlarda:** MCP kaynakları web linki yerine agent'ın gönderdiğini ve dönen sonucu gösteren bir pencere açar.

### Araçlar

**Kart:** ad, açıklama, durum (Hazır, Anahtar gerekli, Denenmedi, Çalışıyor, Anahtar reddedildi, Bakiye yetersiz, Hata verdi), maskeli anahtar, seçili ayarlar, agent başına sınır.

**Ayar penceresi:** anahtar ve seçenekler aracın kendi tanımından gelir. Kayıtlı anahtar gösterilmez; "Değiştir" denmedikçe korunur.

**Dene:** aracı bir kez gerçekten çalıştırır; ücret doğurabileceği yazılır.

**Silme:** onay penceresi aracı kullanan agent'ları listeler.

### Kolegyum'a bağlan
Başka AI araçları Kolegyum'u MCP ile buradan kullanır.

**Liste:** kopyalanabilir MCP adresi; her anahtarın adı, maskeli sonu ve son kullanımı.

**Oluşturma:** ad istenir, bakiye harcanabileceği yazılır. Anahtar yalnızca oluşturulunca gösterilir; aynı pencerede seçilen araca göre (Claude Code, Claude, Codex, JSON) hazır bağlantı bilgisi vardır.

**Silme:** onay istenir; o anahtarı kullanan araçlar artık bağlanamaz.

---

## 3. Ortak bileşenler

### Model seçici
E2, E7, E8 ve E10'da aynı bileşen kullanılır.
- Sağlayıcıya göre gruplu ve aranabilir; yüzlerce modelle çalışmalı
- Model adı, sağlayıcı, bağlam uzunluğu, fiyat, araç desteği
- Kullanıldığı yere göre süzülür: yalnızca sohbet, yalnızca karar veya ikisi
- Sağlayıcı yoksa E9'a yönlendirir

### Puan kartı

| Ölçüt | En yüksek puan |
|---|---|
| Argümanın gücü ve mantığı | 35 |
| Kanıt | 25 |
| Rakibe verilen cevap | 25 |
| Jürinin belirttiği eksikleri giderme | 15 |

- 1. turda yalnızca ilk iki ölçüt puanlanır ve toplam 100'e tamamlanır. Diğer ikisi "2. turdan itibaren" olarak görünür.
- **Puan ile kazanma yüzdesi farklı şeylerdir** ve karıştırılmamalı. Puan 0-100 arası kalite notudur; yüzde, puan farklarından hesaplanır ve takımlar arasında toplamı %100'dür. Kısa bir açıklama bulunmalı.

### Diğerleri
- Agent durum göstergesi
- Kaynak denetimi işareti
- Markdown rapor görüntüleyici
- Onay penceresi (silme ve "Hemen kes" için)
- Boş, yükleniyor ve hata durumları

## 4. Durumlar

**Münazara**

| Durum | Açıklama |
|---|---|
| Sürüyor | Turlar çalışıyor |
| Tur sonunda bitecek | Kullanıcı "Tur sonunda kes" dedi |
| Tamamlandı | Kazanan belli |
| Durduruldu | "Hemen kes"; karar yok |
| Hata | Devam edilemiyor; "yeniden dene" sunulur `[Varsayım]` |

**Bitiş nedenleri:** eşik aşıldı, rakipler çekildi, puanlar değişmedi (tıkanma), en fazla tura ulaşıldı, kullanıcı tur sonunda bitirdi.

**Takım:** araştırıyor, sunum yazıyor, sunum hazır, çekildi. Çekilme 2. turdan itibaren mümkündür. 2 takımda diğer takım kazanır; daha fazla takımda kalanlar devam eder ve eşik yeniden hesaplanır.

**Agent:** bekliyor, çalışıyor, tamamlandı, hata verdi.

**Kaynak:** destekliyor, desteklemiyor (jüriye "kabul edilmedi" olarak bildirilir), sayfaya erişilemedi.

Durumlar yalnızca renkle değil, metin veya simgeyle de anlatılmalı.

## 5. Tasarım için örnek veri

**Konu:** "Şirketimiz yeni ürün için mikroservis mi, monolit mi kullanmalı?"
**Takım A:** Monolit ile başlanmalı. **Takım B:** Baştan mikroservis kurulmalı.
**Durum:** Tur 2 tamamlandı, eşik %70.

| Jüri üyesi | A puanı | B puanı | A yüzdesi | B yüzdesi |
|---|---|---|---|---|
| Jüri 1 (LLM) | 82 | 70 | %77 | %23 |
| Jüri 2 (LLM) | 78 | 74 | %60 | %40 |
| Jüri 3 (LLM) | 75 | 77 | %45 | %55 |
| Jüri 4 (karar modeli) | 80 | 71 | %71 | %29 |
| **Ortalama** | | | **%63** | **%37** |

Sonuç: Eşik aşılmadı, Tur 3 başlıyor.

**5 takımlı örnek yüzdeler:** %34, %24, %18, %14, %10 (eşik %38).

**Gerçekçi uç durumlar:** 200 karakterlik konu başlığı, 3.000 kelimelik rapor, 15 kaynaklı sunum, bir alt agent'ı hata vermiş takım, çekilmiş takım.

## 6. Bu sürümde olmayanlar

Giriş ve kullanıcı yönetimi, bağlama dosya yükleme, PDF çıktısı, paylaşım linki, puanlama ölçütlerini düzenleme, jüri oylarına ağırlık verme.

## 7. Tasarımdan beklenenler

1. E1-E10 ekranlarının masaüstü tasarımı
2. E1, E3 ve E5'in mobil tasarımı
3. E3'ün 2, 3 ve 8 takımlı hâlleri
4. E3'ün şu anları: araştırma sürerken, jüri değerlendirmesi sonrası, bir takım çekilmişken
5. Boş, yükleniyor ve hata durumları
6. Ortak bileşenler

**Öncelik sırası:** E3, E2, E5, E7, E9, ardından diğerleri.
