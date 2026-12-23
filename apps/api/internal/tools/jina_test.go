package tools

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestJina(t *testing.T) {
	var got *http.Request
	var body map[string]any
	answers := []struct {
		status int
		text   string
	}{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, body = r, nil
		_ = json.NewDecoder(r.Body).Decode(&body)
		a := answers[0]
		if len(answers) > 1 {
			answers = answers[1:]
		}
		w.WriteHeader(a.status)
		_, _ = io.WriteString(w, a.text)
	}))
	defer server.Close()
	j := newJina(server.URL)
	j.pause = time.Millisecond
	run := func(options map[string]string, status int, text string) (Result, error) {
		answers = append(answers[:0], struct {
			status int
			text   string
		}{status, text})
		return j.Run(context.Background(), Env{Secret: "anahtar", Options: j.Spec().Values(options)}, map[string]any{"query": "soru"})
	}

	list := `{"code":200,"status":20000,"data":[{"title":"A","url":"https://a.test/","description":"özet","content":"uzun metin"},"bozuk",{"title":"adressiz"},{"url":"https://b.test/","description":"b"}]}`
	res, err := run(map[string]string{"country": "tr", "count": "geçersiz"}, 200, list)
	if err != nil || len(res.Sources) != 2 || res.Sources[0].Read || !strings.Contains(res.Text, "özet") || strings.Contains(res.Text, "uzun metin") {
		t.Fatalf("özet: %v %+v", err, res)
	}
	if got.Header.Get("Authorization") != "Bearer anahtar" || got.Header.Get("X-Respond-With") != "no-content" || body["q"] != "soru" || body["gl"] != "tr" || body["num"] != 5.0 {
		t.Fatalf("istek: %v %v", got.Header, body)
	}
	if res, err = run(map[string]string{"content": "full"}, 200, list); err != nil || !res.Sources[0].Read || res.Sources[1].Read || !strings.Contains(res.Text, "uzun metin") {
		t.Fatalf("tam metin: %v %+v", err, res)
	}
	if _, sent := body["gl"]; sent || got.Header.Get("X-Respond-With") != "" {
		t.Fatalf("istek: %v %v", got.Header, body)
	}
	if res, err = run(nil, 422, `{"data":null,"code":422,"message":"No search results available for query soru"}`); err != nil || len(res.Sources) != 0 || res.Text == "" {
		t.Fatalf("boş sonuç: %v %+v", err, res)
	}

	for _, c := range []struct {
		status int
		text   string
		want   string // boşsa sıradan hata
	}{
		{401, `{"message":"Invalid API key"}`, StatusBadKey}, {402, `{"message":"x"}`, StatusNoCredit}, {429, ``, ""}, {500, `<html>`, ""},
		{200, `<html>`, ""}, {200, `{"data":{"title":"tek"}}`, ""}, {307, ``, ""},
	} {
		_, err := run(nil, c.status, c.text)
		var e *Error
		if err == nil || errors.As(err, &e) != (c.want != "") || e != nil && e.Status != c.want {
			t.Errorf("%d %s: %v", c.status, c.text, err)
		}
	}

	// Geçici istek sınırı beklenerek aşılır.
	answers = append(answers[:0], struct {
		status int
		text   string
	}{429, ""}, struct {
		status int
		text   string
	}{200, list})
	if res, err := j.Run(context.Background(), Env{Options: j.Spec().Values(nil)}, map[string]any{"query": "soru"}); err != nil || len(res.Sources) != 2 {
		t.Fatalf("yeniden deneme: %v", err)
	}
}

// TestSpecs her aracın arayüzün ve motorun beklediği alanları doldurduğunu denetler.
func TestSpecs(t *testing.T) {
	seen := map[string]bool{}
	for _, tool := range New(nil, "") {
		s := tool.Spec()
		props, _ := s.Parameters["properties"].(map[string]any)
		if s.ID == "" || seen[s.ID] || s.Name == "" || s.Description == "" || s.Prompt == "" || s.Activity == "" || s.Limit < 1 || props[s.Subject] == nil {
			t.Errorf("eksik tanım: %+v", s)
		}
		if s.Key != nil && (s.Key.Label == "" || s.Sample == "") {
			t.Errorf("%s: anahtarlı aracın etiketi ve deneme konusu olmalı", s.ID)
		}
		for _, o := range s.Options {
			if !o.Has(o.Default) {
				t.Errorf("%s.%s: varsayılan değer seçeneklerde yok", s.ID, o.ID)
			}
		}
		seen[s.ID] = true
	}
}
