// Package fake, testlerde ve yerel denemede kullanılan sahte bir model sağlayıcısıdır.
// Motorun prompt'larını tanır ve her adıma uygun, sabit cevaplar üretir.
package fake

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Konu metnindeki işaretler özel durumları dener.
const (
	Withdraw  = "[çekil]"      // son takım 2. turda çekilir
	FailAgent = "[agent-hata]" // her takımın ilk alt agent'ı hata verir
	NoCredit  = "[bakiye]"     // jüri çağrıları 402 döndürür
	Even      = "[denk]"       // takımlar hep eşit puan alır
)

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type tool struct {
	Type     string `json:"type"`
	Function struct {
		Name string `json:"name"`
	} `json:"function"`
}

type request struct {
	Model      string          `json:"model"`
	Messages   []message       `json:"messages"`
	Tools      []tool          `json:"tools"`
	ToolChoice string          `json:"tool_choice"`
	State      json.RawMessage `json:"state"`
	Questions  map[string]struct {
		Type     string `json:"type"`
		Criteria any    `json:"criteria"`
	} `json:"questions"`
}

// Handler sahte sağlayıcıyı sunar. delay her model cevabından önce beklenir; token boş değilse
// istekler bu token'ı taşımalıdır.
func Handler(token string, delay time.Duration) http.Handler {
	mux := http.NewServeMux()
	api := func(pattern string, h func(w http.ResponseWriter, r *http.Request, in request)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if token != "" && r.Header.Get("Authorization") != "Bearer "+token {
				reply(w, 401, errorBody("Geçersiz token"))
				return
			}
			var in request
			if r.Method == http.MethodPost {
				if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
					reply(w, 400, errorBody(err.Error()))
					return
				}
				select {
				case <-r.Context().Done():
					return
				case <-time.After(delay):
				}
			}
			h(w, r, in)
		})
	}
	api("GET /v1/models", func(w http.ResponseWriter, _ *http.Request, _ request) {
		data := []any{}
		for _, name := range []string{"deneme/sohbet-a", "deneme/sohbet-b", "deneme/sohbet-c"} {
			data = append(data, map[string]any{"id": name, "name": name, "context_length": 128000,
				"architecture": map[string]any{"output_modalities": []string{"text"}}, "pricing": map[string]string{"prompt": "0.000001", "completion": "0.000004"},
				"supported_parameters": []string{"tools", "structured_outputs"}})
		}
		data = append(data, map[string]any{"id": "deneme/karar", "name": "deneme/karar", "context_length": 32000,
			"architecture": map[string]any{"output_modalities": []string{"decisions"}}, "pricing": map[string]string{"prompt": "0.0000001", "completion": "0"}})
		reply(w, 200, map[string]any{"data": data})
	})
	api("POST /v1/chat/completions", chat)
	api("POST /v1/decisions", decide)
	mux.HandleFunc("GET /sayfa/{n}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<html><head><title>Örnek kaynak %[1]s</title></head><body><article><h1>Örnek kaynak %[1]s</h1>
<p>Bu sayfa yerel deneme için üretilmiştir. Ekiplerin yüzde 40'ı ilk yıl içinde teslim süresini kısalttığını bildirdi.</p></article></body></html>`, r.PathValue("n"))
	})
	addMCP(mux)
	addJina(mux)
	return mux
}

// mcpCall istekteki ilk not arama aracını bir kez çağırtır; sonuç geldiyse bağlantısını döndürür.
func mcpCall(in request) (call map[string]any, source string) {
	for _, m := range in.Messages {
		if m.Role != "tool" {
			continue
		}
		if _, rest, ok := strings.Cut(m.Content, "mcp://"); ok {
			id, _, _ := strings.Cut(rest, "\n")
			return nil, "mcp://" + id
		}
		if strings.HasPrefix(m.Content, "Araç hata") {
			return nil, ""
		}
	}
	for _, t := range in.Tools {
		if strings.HasSuffix(t.Function.Name, "_not_ara") && in.ToolChoice != "none" {
			return map[string]any{"id": "call_mcp", "type": "function", "function": map[string]string{"name": t.Function.Name, "arguments": `{"sorgu":"teslim süresi"}`}}, ""
		}
	}
	return nil, ""
}

func errorBody(text string) any { return map[string]any{"error": map[string]string{"message": text}} }

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

var (
	teamHeading = regexp.MustCompile(`(?m)^# Takım (\d+)`)
	agentLine   = regexp.MustCompile(`(?m)^(\d+)\. `)
	roundLine   = regexp.MustCompile(`(\d+)\. tur \(en fazla`)
	mcpLink     = regexp.MustCompile(`mcp://[a-z0-9]{10}`)
	countLine   = regexp.MustCompile(`Tam (\d+) takım`)
)

func chat(w http.ResponseWriter, r *http.Request, in request) {
	system, user := in.Messages[0].Content, in.Messages[0].Content
	if len(in.Messages) > 1 {
		user = in.Messages[1].Content
	}
	base := "http://" + r.Host
	has := func(s string) bool { return strings.Contains(user, s) }
	answer := func(msg map[string]any) {
		msg["role"] = "assistant"
		reply(w, 200, map[string]any{"choices": []any{map[string]any{"message": msg}}, "usage": map[string]any{"prompt_tokens": 1200, "completion_tokens": 400, "cost": 0.0028}})
	}
	text := func(s string) { answer(map[string]any{"content": s}) }
	object := func(v any) {
		b, _ := json.Marshal(v)
		text("```json\n" + string(b) + "\n```")
	}
	round := "1"
	if m := roundLine.FindStringSubmatch(user); m != nil {
		round = m[1]
	}

	switch {
	case len(in.Tools) > 0 && in.Tools[0].Type == "openrouter:web_search":
		cites := []any{}
		for n := range 3 {
			cites = append(cites, map[string]any{"type": "url_citation", "url_citation": map[string]string{
				"url": fmt.Sprintf("%s/sayfa/%d", base, n+1), "title": fmt.Sprintf("Örnek kaynak %d", n+1), "content": "Ekiplerin yüzde 40'ı ilk yıl içinde teslim süresini kısalttı."}})
		}
		answer(map[string]any{"content": "Üç sonuç bulundu.", "annotations": cites})

	case has("continue|revise|withdraw"):
		_, teams, _ := strings.Cut(user, "# Takımlar\n")
		teams, _, _ = strings.Cut(teams, "\n\n")
		lines := strings.Split(strings.TrimSpace(teams), "\n")
		if has(Withdraw) && round == "2" && strings.Contains(lines[len(lines)-1], "(senin takımın)") {
			object(map[string]any{"decision": "withdraw", "position": "", "reason": "Rakip kanıtlar görüşümüzün temel varsayımını çürütüyor.", "briefing": "", "tasks": []any{}})
			return
		}
		tasks := []any{}
		_, agents, _ := strings.Cut(user, "Alt agent'ların:")
		for i := range agentLine.FindAllString(agents, -1) {
			tasks = append(tasks, map[string]any{"agent": i + 1, "task": fmt.Sprintf("%s. tur için %d numaralı konuyu araştır: teslim süresi, maliyet ve gerçek örnekler.", round, i+1)})
		}
		decision, position := "continue", ""
		if round == "2" {
			decision, position = "revise", "Görüşümüzü küçük ve orta ölçekli ekiplerle sınırlıyoruz."
		}
		object(map[string]any{"decision": decision, "position": position, "reason": "Eldeki kanıtlar görüşümüzü destekliyor.", "briefing": "Teslim süresi ve maliyet üzerinde yoğunlaşın.", "tasks": tasks})

	case has("Araştırman bitince liderine"):
		if has(FailAgent) && has("1 numaralı konuyu") {
			reply(w, 400, errorBody("Bu istek sahte sağlayıcı tarafından reddedildi"))
			return
		}
		call, source := mcpCall(in)
		if call != nil {
			answer(map[string]any{"content": nil, "tool_calls": []any{call}})
			return
		}
		used := 0
		for _, m := range in.Messages {
			if m.Role == "tool" && !strings.Contains(m.Content, "mcp://") && !strings.HasPrefix(m.Content, "Araç hata") {
				used++
			}
		}
		search := ""
		for _, t := range in.Tools {
			if t.Function.Name == "web_search" || t.Function.Name == "jina_search" {
				search = t.Function.Name
			}
		}
		if search != "" && in.ToolChoice != "none" && used < 2 {
			name, args := search, `{"query":"yazılım ekiplerinde teslim süresi araştırması"}`
			if used == 1 {
				name, args = "read_page", fmt.Sprintf(`{"url":"%s/sayfa/1"}`, base)
			}
			answer(map[string]any{"content": nil, "tool_calls": []any{map[string]any{"id": fmt.Sprintf("call_%d", used), "type": "function", "function": map[string]string{"name": name, "arguments": args}}}})
			return
		}
		note := ""
		if source != "" {
			note = fmt.Sprintf("- Kendi ölçümümüzde teslim süresi 14 günden 8 güne indi [Ekip notları](%s).\n", source)
		}
		text(fmt.Sprintf("## Özet\nEkiplerin önemli bir bölümü teslim süresini kısalttı. Maliyet etkisi ekip büyüklüğüne göre değişiyor.\n\n## Bulgular\n- Ekiplerin yüzde 40'ı ilk yıl içinde teslim süresini kısalttı [Örnek kaynak 1](%s/sayfa/1).\n%s\n| Ölçüt | Önce | Sonra |\n|---|---|---|\n| Teslim süresi | 14 gün | 8 gün |\n\n## Aleyhimize olan bulgular\nKüçük ekiplerde kazanç sınırlı kalıyor.", base, note))

	case has("Birazdan bu turun planını yapıp"):
		call, source := mcpCall(in)
		if call != nil {
			answer(map[string]any{"content": nil, "tool_calls": []any{call}})
			return
		}
		if source == "" {
			if slices.ContainsFunc(in.Tools, func(t tool) bool { return t.Function.Name == "jina_search" }) && len(in.Messages) == 2 {
				answer(map[string]any{"content": nil, "tool_calls": []any{map[string]any{"id": "call_plan", "type": "function", "function": map[string]string{"name": "jina_search", "arguments": `{"query":"planı etkileyecek gelişmeler"}`}}}})
				return
			}
			source = base + "/sayfa/1"
		}
		text("Teslim süresi geçen yıl kısaldı [Ekip notları](" + source + ").")

	case has("takımının bu turdaki sunumunu yaz"):
		more := ""
		if m := mcpLink.FindString(user); m != "" {
			more = " Kendi ölçümümüzde teslim süresi 14 günden 8 güne indi [Ekip notları](" + m + ")."
		}
		if round != "1" {
			more += "\n\n## Rakiplere cevap\nRakibin ölçek argümanı küçük ekipler için geçerli değil.\n\n## Bu turda değişenler\nJürinin istediği maliyet karşılaştırmasını ekledik."
		}
		text(fmt.Sprintf("## Özet\nSavunduğumuz yaklaşım teslim süresini kısaltıyor ve ilk yıl maliyetini düşürüyor.\n\n## Argümanlar\nEkiplerin yüzde 40'ı ilk yıl içinde teslim süresini kısalttı [Örnek kaynak 1](%[1]s/sayfa/1). İlk yıl işletme maliyeti üçte bir azaldı [Örnek kaynak 2](%[1]s/sayfa/2). Bakım yükü tek ekibe sığıyor [Kaldırılmış sayfa](%[1]s/yok).%[2]s", base, more))

	case has("Ölçütler:"):
		if has(NoCredit) {
			reply(w, 402, errorBody("Yetersiz bakiye"))
			return
		}
		teams, seen := []any{}, []string{}
		for _, m := range teamHeading.FindAllStringSubmatch(user, -1) {
			if slices.Contains(seen, m[1]) {
				continue
			}
			seen = append(seen, m[1])
			var n int
			fmt.Sscan(m[1], &n)
			team := map[string]any{"team": n, "argument": 26, "evidence": 18, "strengths": "Argüman açık, kanıtlar iddiayla uyumlu.", "weaknesses": "Uzun vadeli maliyet karşılaştırması eksik."}
			if !has(Even) {
				team["argument"] = max(8, 30-n*4)
				team["evidence"] = max(6, 21-n*2)
			}
			if strings.Contains(user, `"rebuttal":0`) {
				team["rebuttal"], team["gaps"] = 18, 10
				if !has(Even) {
					team["rebuttal"], team["gaps"] = max(6, 23-n*4), max(3, 14-n*2)
				}
			}
			teams = append(teams, team)
		}
		object(map[string]any{"teams": teams})

	case has("Münazara bitti."):
		teams := []any{}
		for _, m := range teamHeading.FindAllStringSubmatch(user, -1) {
			var n int
			fmt.Sscan(m[1], &n)
			teams = append(teams, map[string]any{"team": n, "strongest": "Teslim süresi verisi doğrudan ve doğrulanabilirdi.", "weaknesses": "Uzun vadeli maliyeti yeterince ele almadı."})
		}
		object(map[string]any{"why": "Kazanan takım iddialarını doğrulanmış kaynaklarla destekledi ve jürinin eksiklerini giderdi.",
			"decisive": []string{"Teslim süresindeki ölçülebilir kısalma", "İlk yıl maliyetinin düşük kalması"}, "teams": teams, "disagreements": "Üyeler uzun vadeli maliyetin ağırlığında ayrıştı."})

	case has("destekleme olasılığını"):
		object(map[string]any{"probability": 82, "note": "Sayfa aynı oranı veriyor."})

	case has("Takım şablonları"):
		count := 2
		if m := countLine.FindStringSubmatch(user); m != nil {
			fmt.Sscan(m[1], &count)
		}
		teams := []any{}
		for n := range count {
			teams = append(teams, map[string]any{"name": fmt.Sprintf("Görüş %d", n+1), "side": fmt.Sprintf("Konuya %d. yaklaşım benimsenmelidir.", n+1), "template": n%2 + 1})
		}
		object(map[string]any{"reason": "Konu birbirinden açıkça ayrılan görüşler içeriyor.", "teams": teams})

	default:
		reply(w, 400, errorBody("Sahte sağlayıcı bu isteği tanımıyor: "+system[:min(80, len(system))]))
	}
}

func decide(w http.ResponseWriter, _ *http.Request, in request) {
	answers := map[string]any{}
	for name, q := range in.Questions {
		if q.Type == "noul" {
			p := 0.86
			if strings.Contains(string(in.State), "maliyeti üçte bir") {
				p = 0.21
			}
			answers[name] = map[string]any{"type": "noul", "noul": p}
		} else {
			answers[name] = map[string]any{"type": "score", "score": 2.6}
		}
	}
	reply(w, 200, map[string]any{"answers": answers, "usage": map[string]any{"input_tokens": 900, "output_tokens": 0, "cost": 0.0001}})
}
