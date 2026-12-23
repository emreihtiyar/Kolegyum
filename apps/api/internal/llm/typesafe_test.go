package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kolegyum/internal/model"
)

// typeSafe, TypeSafe API'sinin yayımlanan OpenAPI şemasındaki cevapları verir.
func typeSafe(t *testing.T) Endpoint {
	write := func(w http.ResponseWriter, status int, body string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { write(w, 404, `{"detail":"Not Found"}`) })
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer dogru" {
			write(w, 401, `{"detail":{"error_type":"authentication_error","message":"Cannot authenticate"}}`)
			return
		}
		write(w, 200, `{"models":[{"name":"jev-latest","description":"Alias","release_date":"2026-12-16"},{"name":"jev-1.16.0","description":"Jev","release_date":"2026-12-16"}]}`)
	})
	mux.HandleFunc("POST /v1/systemone", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Model string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Model != "jev-1.16.0" {
			write(w, 422, `{"detail":[{"loc":["body","model"],"msg":"Unknown model","type":"value_error"}]}`)
			return
		}
		write(w, 200, `{"model":"jev-1.16.0","answers":{"a":{"type":"noul","noul":0.9},"b":{"type":"score","score":2.5,"confidence":0.8,"legend":{},"probabilities":{}}},"usage":{"input_tokens":12,"output_tokens":2}}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return Endpoint{BaseURL: srv.URL + "/v1", Token: "dogru"}
}

func TestTypeSafe(t *testing.T) {
	ctx, ep := context.Background(), typeSafe(t)
	for _, kind := range []string{model.KindDecision, model.KindBoth, model.KindChat} {
		models, err := ListModels(ctx, ep, kind)
		if err != nil || len(models) != 2 || models[1].ID != "jev-1.16.0" || models[1].Kind != model.KindDecision {
			t.Fatalf("%s: %+v %v", kind, models, err)
		}
	}
	_, err := ListModels(ctx, Endpoint{BaseURL: ep.BaseURL, Token: "yanlis"}, model.KindDecision)
	if status, _ := Diagnose(err); status != StatusBadToken || !strings.Contains(err.Error(), "Cannot authenticate") {
		t.Fatalf("hatalı token: %s %v", status, err)
	}
	questions := map[string]Question{"a": {Type: "noul"}, "b": {Type: "score", Criteria: []string{"az", "orta", "çok"}}}
	answers, usage, err := Decide(ctx, ep, "jev-1.16.0", "metin", questions)
	if err != nil || answers["a"].Noul != 0.9 || answers["b"].Score != 2.5 || usage.In != 12 {
		t.Fatalf("%+v %+v %v", answers, usage, err)
	}
	if _, _, err = Decide(ctx, ep, "yok", "metin", questions); err == nil || !strings.Contains(err.Error(), "Unknown model") {
		t.Fatalf("doğrulama hatası okunmadı: %v", err)
	}
}
