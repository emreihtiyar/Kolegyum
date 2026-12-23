package fake

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// JinaKey sahte Jina aramasının kabul ettiği, JinaEmptyKey ise bakiyesi bitmiş saydığı anahtardır.
const (
	JinaKey      = "jina_deneme-1234"
	JinaEmptyKey = "jina_bakiyesiz"
)

// addJina s.jina.ai'nin arama cevabını taklit eder. Hata gövdesi gerçek servisinkiyle aynı biçimdedir.
func addJina(mux *http.ServeMux) {
	fail := func(w http.ResponseWriter, code int, message string) {
		reply(w, code, map[string]any{"data": nil, "code": code, "name": "Error", "status": code * 100, "message": message, "readableMessage": "Error: " + message})
	}
	mux.HandleFunc("POST /jina", func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer " + JinaKey:
		case "Bearer " + JinaEmptyKey:
			fail(w, 402, "Insufficient balance")
			return
		default:
			fail(w, 401, "Invalid API key, please get a new one from https://jina.ai")
			return
		}
		var in struct {
			Q   string `json:"q"`
			Num int    `json:"num"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.Q == "" {
			fail(w, 400, "q is required")
			return
		}
		data := []any{}
		for n := range min(in.Num, 3) {
			item := map[string]any{"title": fmt.Sprintf("Örnek kaynak %d", n+1), "url": fmt.Sprintf("http://%s/sayfa/%d", r.Host, n+1),
				"description": "Ekiplerin yüzde 40'ı teslim süresini kısalttı.", "content": "", "usage": map[string]int{"tokens": 1000}}
			if r.Header.Get("X-Respond-With") != "no-content" {
				item["content"] = "Bu sayfa yerel deneme için üretilmiştir. Ekiplerin yüzde 40'ı ilk yıl içinde teslim süresini kısalttığını bildirdi."
			}
			data = append(data, item)
		}
		reply(w, 200, map[string]any{"code": 200, "status": 20000, "data": data})
	})
}
