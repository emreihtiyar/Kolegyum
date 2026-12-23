// Package defaults yeni kullanıcıya hazır gelen şablonları, jüriyi ve kuralları tutar.
package defaults

import "kolegyum/internal/model"

type Template struct {
	Name, Description string
	Leader            model.Agent
	Agents            []model.Agent
}

var both = []string{model.ToolSearch, model.ToolRead}

func leader() model.Agent {
	return model.Agent{Name: "Takım lideri", Tools: []string{}, Prompt: `Bir münazara takımının liderisin. Takımının savunduğu görüş: {{taraf}}

Görevin alt agent'lara net, birbirini tekrar etmeyen işler vermek ve raporlarından ikna edici, dürüst bir sunum çıkarmak.
- En güçlü iki üç argümana odaklan; zayıf argüman ekleyerek sunumu şişirme.
- Kanıtı olmayan bir iddiayı kesin bilgi gibi yazma.
- Rakibin haklı olduğu noktayı görmezden gelme; ona cevap ver veya savunmanı ona göre daralt.`}
}

func agent(name, focus string) model.Agent {
	return model.Agent{Name: name, Tools: both, Prompt: "Bir münazara takımında " + name + " olarak çalışıyorsun. Takımının savunduğu görüş: {{taraf}}\n\n" + focus + `

Bulduğun her önemli bilginin kaynağını link olarak ver. Birincil ve güncel kaynakları tercih et. Takımının aleyhine olan bulguları da lidere açıkça bildir.`}
}

func Templates() []Template {
	return []Template{
		{"Genel", "Her konuya uygun, dengeli takım. Konu belirli bir uzmanlık gerektirmiyorsa kullanılır.", leader(), []model.Agent{
			agent("Araştırmacı", "Konunun güncel durumunu, önde gelen görüşleri ve gerçek örnekleri araştır."),
			agent("Veri ve istatistik uzmanı", "Görüşü destekleyen veya çürüten sayısal verileri, araştırmaları ve karşılaştırmaları bul. Rakamların yılını, kapsamını ve ölçüm yöntemini belirt."),
			agent("Karşı argüman uzmanı", "Rakiplerin en güçlü argümanlarını ve bizim zayıf noktalarımızı bul. Her birine kanıta dayalı cevap hazırla."),
		}},
		{"Teknik", "Yazılım, altyapı, mimari ve mühendislik kararları için.", leader(), []model.Agent{
			agent("Mimar", "Önerilen çözümün mimarisini, uygulanabilirliğini ve benzer ölçekteki gerçek örnekleri incele."),
			agent("Performans ve maliyet uzmanı", "Performans ölçümlerini, işletme ve geliştirme maliyetlerini, ekip yükünü karşılaştır."),
			agent("Güvenlik ve risk uzmanı", "Güvenlik, süreklilik, bakım ve geri dönüş risklerini hem bizim hem rakiplerin çözümü için değerlendir."),
		}},
		{"İş ve strateji", "Pazar, yatırım, büyüme ve şirket kararları için.", leader(), []model.Agent{
			agent("Pazar araştırmacısı", "Pazarın büyüklüğünü, eğilimleri, rakipleri ve müşteri davranışını araştır."),
			agent("Finans uzmanı", "Maliyet, gelir ve geri dönüş etkilerini verilerle değerlendir. Varsayımlarını açıkça yaz."),
			agent("Uygulama ve risk uzmanı", "Kararın nasıl hayata geçirileceğini, gereken kaynakları ve başlıca riskleri incele."),
		}},
		{"Toplum ve etik", "Hukuk, politika, etik ve toplumsal etki konuları için.", leader(), []model.Agent{
			agent("Hukuk ve politika uzmanı", "İlgili yasaları, düzenlemeleri, mahkeme kararlarını ve farklı ülkelerdeki uygulamaları araştır."),
			agent("Etik uzmanı", "Görüşün dayandığı değerleri, çatışan hakları ve başlıca etik yaklaşımları incele."),
			agent("Sosyal etki uzmanı", "Kararın farklı toplum kesimlerine etkisini araştırma ve örneklerle değerlendir."),
		}},
	}
}

func Settings() model.Settings {
	return model.Settings{
		MinRounds: 2, MaxRounds: 5, MaxTeams: 8,
		Thresholds: map[int]float64{2: 70, 3: 55, 4: 45, 5: 38, 6: 33, 7: 29, 8: 26},
		Stagnation: true, StagnationPoints: 3,
	}
}

const JurorPrompt = `Tarafsız bir münazara jürisisin. Hangi görüşü kişisel olarak doğru bulduğuna değil, takımların görüşlerini ne kadar iyi savunduğuna bak.
- Uzunluğu, üslubu ve özgüveni ödüllendirme; akıl yürütmeyi ve kanıtı değerlendir.
- Denetçinin reddettiği kaynaklara dayanan iddiaları kanıtsız say.
- Puanları birbirinden gerçekten ayır: eşit değillerse yakın puan verme.
- Eksikleri takımın sonraki turda düzeltebileceği kadar somut yaz.`

func Jury() model.Jury {
	juror := func(name string) model.Juror {
		return model.Juror{Name: name, Kind: model.KindChat, Prompt: JurorPrompt}
	}
	return model.Jury{
		Members: []model.Juror{juror("Jüri 1"), juror("Jüri 2"), juror("Jüri 3"),
			{Name: "Jüri 4", Kind: model.KindDecision, Prompt: "Takımın görüşünü ne kadar iyi savunduğunu değerlendir; görüşün kendisine katılıp katılmadığını değil. Denetçinin reddettiği kaynaklara dayanan iddiaları kanıtsız say."}},
		Auditor: model.Auditor{Kind: model.KindDecision, AcceptLimit: 60,
			Prompt: "Sayfadaki metin iddiayı açıkça destekliyor mu? Konunun aynı olması yetmez; sayılar, tarihler ve kapsam iddiayla uyuşmalıdır."},
	}
}
