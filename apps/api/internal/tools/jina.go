package tools

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"kolegyum/internal/model"
)

// jina, Jina AI'ın arama servisidir (https://jina.ai/reader). Belge: https://s.jina.ai/openapi.json
type jina struct {
	client *http.Client
	hosts  map[string]string // bölge -> adres
	pause  time.Duration     // sınır aşımında ilk bekleme; her denemede iki katına çıkar
}

func newJina(override string) jina {
	return jina{
		hosts: map[string]string{"global": cmp.Or(override, "https://s.jina.ai/"), "eu": cmp.Or(override, "https://eu.s.jina.ai/")},
		client: &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // anahtar başka bir adrese taşınmaz
		}},
		pause: 2 * time.Second,
	}
}

const jinaAttempts = 4

func (jina) Spec() Spec {
	return Spec{
		ID: "jina_search", Name: "Jina AI araması", Limit: 6,
		Description: "Jina AI’ın arama motoru. Aramalar kendi Jina bakiyenden düşer ve münazara maliyetine eklenmez.",
		Key:         &Key{Label: "Jina API anahtarı", Hint: "“jina_” ile başlar.", URL: "https://jina.ai/api-dashboard/key-manager"},
		Options: []Option{
			{ID: "content", Label: "Sonuç içeriği", Default: "summary", Hint: "Tam metin daha yavaştır ve daha çok token harcar. Özet seçiliyse agent’a “Web sayfası okuma” aracını da ver.", Choices: []Choice{
				{"summary", "Yalnızca özet"}, {"full", "Sayfaların tam metni"}}},
			{ID: "count", Label: "Sonuç sayısı", Default: "5", Choices: []Choice{{"3", "3"}, {"5", "5"}, {"8", "8"}, {"10", "10"}}},
			{ID: "country", Label: "Ülke", Hint: "Sonuçlar bu ülkeden aranmış gibi sıralanır.", Choices: []Choice{
				{"", "Belirtme"}, {"tr", "Türkiye"}, {"us", "ABD"}, {"gb", "Birleşik Krallık"}, {"de", "Almanya"}, {"fr", "Fransa"}}},
			{ID: "region", Label: "Sunucu bölgesi", Default: "global", Hint: "Avrupa seçilirse arama Jina’nın AB sunucularında işlenir.", Choices: []Choice{{"global", "Genel"}, {"eu", "Avrupa Birliği"}}},
		},
		Prompt:     "Jina AI ile web'de arama yapar; her sonuç için başlık, adres ve içerik döndürür.",
		Parameters: textParam("query", "Arama sorgusu"), Subject: "query",
		Activity: "Jina ile arıyor", Search: true, Sample: "Türkiye",
	}
}

type jinaResult struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Content     string `json:"content"`
	Date        string `json:"date"`
}

func (j jina) Run(ctx context.Context, env Env, args map[string]any) (Result, error) {
	count, _ := strconv.Atoi(env.Options["count"])
	full := env.Options["content"] == "full"
	body := map[string]any{"q": args["query"], "num": count}
	if c := env.Options["country"]; c != "" {
		body["gl"] = c
	}
	found, err := j.search(ctx, env, body, full)
	if err != nil {
		return Result{}, err
	}
	var out Result
	var text strings.Builder
	limit := 24000 / max(1, min(len(found), count)) // sonuçların tamamı modelin bağlamını doldurmasın
	for _, r := range found {
		if r.URL == "" || len(out.Sources) == count {
			continue
		}
		read := full && strings.TrimSpace(r.Content) != ""
		content := cmp.Or(r.Description, r.Content)
		if read {
			content = r.Content
		} else {
			content = clip(content, 1500)
		}
		title := cmp.Or(r.Title, r.URL)
		out.Sources = append(out.Sources, model.Source{URL: r.URL, Title: title, Read: read})
		fmt.Fprintf(&text, "## %s\n%s\n", title, r.URL)
		if r.Date != "" {
			fmt.Fprintf(&text, "Tarih: %s\n", r.Date)
		}
		fmt.Fprintf(&text, "%s\n\n", clip(content, limit))
	}
	if out.Text = text.String(); out.Text == "" {
		out.Text = "Sonuç bulunamadı. Farklı bir sorgu dene."
	}
	return out, nil
}

func (j jina) search(ctx context.Context, env Env, body map[string]any, full bool) ([]jinaResult, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	for attempt := 1; ; attempt++ {
		status, raw, err := j.post(ctx, env, payload, full)
		if err != nil {
			return nil, err
		}
		if (status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable) && attempt < jinaAttempts {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(j.pause << (attempt - 1)):
			}
			continue
		}
		return parseJina(status, raw)
	}
}

func (j jina) post(ctx context.Context, env Env, payload []byte, full bool) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, j.hosts[env.Options["region"]], bytes.NewReader(payload))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+env.Secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Retain-Images", "none")
	if !full {
		req.Header.Set("X-Respond-With", "no-content")
	}
	res, err := j.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, ctx.Err()
		}
		return 0, nil, errors.New("Jina'ya ulaşılamadı veya cevap çok gecikti")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	return res.StatusCode, raw, err
}

func parseJina(status int, raw []byte) ([]jinaResult, error) {
	var in struct {
		Data    json.RawMessage `json:"data"`
		Message string          `json:"message"`
	}
	decodeErr := json.Unmarshal(raw, &in)
	message := cmp.Or(clip(in.Message, 300), http.StatusText(status))
	switch {
	case status == http.StatusUnauthorized:
		return nil, &Error{StatusBadKey, "Jina anahtarı kabul etmedi: " + message}
	case status == http.StatusPaymentRequired:
		return nil, &Error{StatusNoCredit, "Jina bakiyesi yetersiz: " + message}
	case status == http.StatusTooManyRequests:
		return nil, errors.New("Jina istek sınırı doldu; biraz sonra yeniden dene")
	case status == http.StatusUnprocessableEntity && strings.Contains(strings.ToLower(in.Message), "no search results"):
		return nil, nil // Jina boş sonucu hata olarak bildirir
	case status != http.StatusOK:
		return nil, fmt.Errorf("Jina hata döndürdü (%d): %s", status, message)
	case decodeErr != nil:
		return nil, errors.New("Jina'nın cevabı okunamadı")
	}
	var items []json.RawMessage
	if err := json.Unmarshal(in.Data, &items); err != nil {
		return nil, errors.New("Jina beklenen biçimde bir sonuç listesi döndürmedi")
	}
	var out []jinaResult
	for _, item := range items {
		var r jinaResult
		if json.Unmarshal(item, &r) == nil {
			out = append(out, r)
		}
	}
	return out, nil
}
