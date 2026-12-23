package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"kolegyum/internal/llm"
	"kolegyum/internal/model"
	"kolegyum/internal/webpage"
)

// webSearch OpenRouter'ın web aramasını Ayarlar'da seçilen model üzerinden kullanır.
type webSearch struct{}

func (webSearch) Spec() Spec {
	return Spec{
		ID: model.ToolSearch, Name: "Web araması", Limit: 6, SearchModel: true,
		Description: "OpenRouter’ın web araması. Ayarlar’da seçilen web araması modeliyle çalışır.",
		Prompt:      "Web'de arama yapar; başlık, adres ve alıntı döndürür.",
		Parameters:  textParam("query", "Arama sorgusu"), Subject: "query",
		Activity: "Web'de arıyor", Search: true,
	}
}

func (webSearch) Run(ctx context.Context, env Env, args map[string]any) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	res, err := env.Ask(ctx, llm.ChatRequest{
		Messages: []any{llm.User(fmt.Sprintf("Web'de tam olarak şunu ara ve bulduğun sonuçları kaynaklarıyla kısaca listele: %s", args["query"]))},
		Tools:    []any{map[string]any{"type": "openrouter:web_search", "parameters": map[string]any{"max_results": 6, "max_total_results": 8}}},
	})
	if err != nil {
		return Result{}, err
	}
	var text strings.Builder
	var out Result
	for _, a := range res.Annotations {
		c := a.Citation
		if a.Type != "url_citation" || c.URL == "" || strings.Contains(text.String(), c.URL+"\n") {
			continue
		}
		out.Sources = append(out.Sources, model.Source{URL: c.URL, Title: c.Title})
		fmt.Fprintf(&text, "## %s\n%s\n%s\n\n", c.Title, c.URL, clip(c.Content, 1500))
	}
	if out.Text = text.String(); out.Text == "" {
		out.Text = "Kaynaklı sonuç bulunamadı. Arama modelinin notu: " + clip(res.Content, 2000)
	}
	return out, nil
}

type readPage struct{ pages *webpage.Reader }

func (readPage) Spec() Spec {
	return Spec{
		ID: model.ToolRead, Name: "Web sayfası okuma", Limit: 8,
		Description: "Bir web sayfasını açıp metnini okur. Ayar gerektirmez.",
		Prompt:      "Bir web sayfasının metnini getirir.",
		Guide:       "Önemli iddiaların sayfasını açıp doğrula.",
		Parameters:  textParam("url", "Sayfanın tam adresi"), Subject: "url",
		Activity: "Sayfa okuyor",
	}
}

func (t readPage) Run(ctx context.Context, _ Env, args map[string]any) (Result, error) {
	url := args["url"].(string)
	page, err := t.pages.Read(ctx, url)
	if err != nil {
		return Result{}, err
	}
	return Result{Text: page.Title + "\n\n" + clip(page.Text, 12000), Sources: []model.Source{{URL: url, Title: page.Title, Read: true}}}, nil
}
