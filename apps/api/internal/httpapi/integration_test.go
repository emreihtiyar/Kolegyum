package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"kolegyum/internal/db"
	"kolegyum/internal/engine"
	"kolegyum/internal/fake"
	"kolegyum/internal/model"
	"kolegyum/internal/secret"
	"kolegyum/internal/store"
	"kolegyum/internal/webpage"
)

type client struct {
	t   *testing.T
	url string
}

func (c client) do(method, path string, body, out any) int {
	c.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, c.url+"/api"+path, bytes.NewReader(b))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var raw bytes.Buffer
	_, _ = raw.ReadFrom(res.Body)
	if out != nil {
		if err := json.Unmarshal(raw.Bytes(), out); err != nil {
			c.t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, raw.String())
		}
	}
	return res.StatusCode
}

type detail struct {
	store.Debate
	Teams       []store.DebateTeam          `json:"teams"`
	Rounds      []store.Round               `json:"rounds"`
	Runs        []store.ListRunSummariesRow `json:"runs"`
	Checks      []store.SourceCheck         `json:"checks"`
	Evaluations []store.Evaluation          `json:"evaluations"`
	Comments    []store.Comment             `json:"comments"`
}

func (c client) wait(id string, until func(detail) bool) detail {
	c.t.Helper()
	var d detail
	for range 400 {
		d = detail{}
		c.do("GET", "/debates/"+id, nil, &d)
		if until(d) {
			return d
		}
		time.Sleep(50 * time.Millisecond)
	}
	c.t.Fatalf("beklenen duruma ulaşılmadı: %s %s tur %d hata %v", d.Status, d.Step, d.CurrentRound, d.Error)
	return d
}

func finished(d detail) bool { return d.Status != "running" }

// TestDebates geçici bir veritabanı kullanır; ayrı şema yetmez, motorun kilidi veritabanı genelidir. TEST_DATABASE_URL yoksa atlanır (make test verir).
func TestDebates(t *testing.T) {
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL tanımlı değil")
	}
	ctx, cancel := context.WithCancel(context.Background())
	name := fmt.Sprintf("test_%d", time.Now().UnixNano())
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	target.Path = "/" + name
	pool, err := db.Open(ctx, target.String())
	if err != nil {
		t.Fatal(err)
	}
	if err := Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	box, _ := secret.New(strings.Repeat("k", 32))
	hub := engine.NewHub()
	eng := engine.New(pool, box, webpage.New(true), hub)
	stopped := make(chan struct{})
	go func() { eng.Run(ctx); close(stopped) }()
	provider := httptest.NewServer(fake.Handler("gizli-token-1234", 5*time.Millisecond))
	server := httptest.NewServer(New(Deps{DB: pool, Pool: pool, Box: box, Engine: eng, Hub: hub, Closing: ctx.Done()}))
	t.Cleanup(func() {
		cancel()
		<-stopped
		server.Close()
		provider.Close()
		pool.Close()
		_, _ = admin.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		_ = admin.Close(context.Background())
	})
	c := client{t, server.URL}

	// Sağlayıcı
	var bad, saved map[string]any
	c.do("POST", "/providers/test", map[string]any{"base_url": provider.URL + "/v1", "kind": "both", "token": "yanlış"}, &bad)
	if bad["status"] != "bad_token" {
		t.Fatalf("hatalı token: %v", bad)
	}
	c.do("POST", "/providers", map[string]any{"name": "Sahte", "base_url": provider.URL + "/v1", "kind": "both", "token": "gizli-token-1234"}, &saved)
	if saved["status"] != "ok" || saved["model_count"] != 4.0 || saved["token_hint"] != "••••1234" || saved["token_enc"] != nil {
		t.Fatalf("sağlayıcı: %v", saved)
	}
	id := saved["id"].(string)
	if code := c.do("PUT", "/providers/"+id, map[string]any{"name": "Sahte", "base_url": "http://baska.test/v1", "kind": "both"}, nil); code != 422 {
		t.Fatalf("adres değişince token yeniden istenmeli: %d", code)
	}
	chat := &model.ModelRef{ProviderID: id, ModelID: "deneme/sohbet-a"}
	decision := &model.ModelRef{ProviderID: id, ModelID: "deneme/karar"}

	var templates []store.TeamTemplate
	c.do("GET", "/team-templates", nil, &templates)
	if len(templates) != 4 {
		t.Fatalf("hazır şablon sayısı %d", len(templates))
	}
	var current struct{ Settings model.Settings }
	c.do("GET", "/settings", nil, &current)
	current.Settings.SearchModel = chat
	if code := c.do("PUT", "/settings", current.Settings, nil); code != 200 {
		t.Fatalf("ayarlar: %d", code)
	}
	var jury model.Jury
	c.do("GET", "/jury", nil, &jury)
	for i := range jury.Members {
		jury.Members[i].Model = chat
		if jury.Members[i].Kind == model.KindDecision {
			jury.Members[i].Model = decision
		}
	}
	jury.Auditor.Model = decision

	setup := func(topic string, teams int) model.Setup {
		s := model.Setup{Topic: topic, Model: chat, Jury: jury.Members, Auditor: jury.Auditor, Rules: model.Rules{MinRounds: 2, MaxRounds: 3}}
		for i := range teams {
			s.Teams = append(s.Teams, model.TeamSetup{Name: fmt.Sprintf("Takım %c", 'A'+i), Side: fmt.Sprintf("Görüş %d", i+1), TemplateID: templates[i%4].ID})
		}
		return s
	}
	start := func(s model.Setup) string {
		t.Helper()
		var out map[string]any
		if code := c.do("POST", "/debates", s, &out); code != 200 {
			t.Fatalf("münazara başlamadı: %d %v", code, out)
		}
		return out["id"].(string)
	}

	t.Run("eksik kurulum reddedilir", func(t *testing.T) {
		s := setup("", 2)
		s.Model = nil
		var out struct{ Fields []fieldError }
		if code := c.do("POST", "/debates", s, &out); code != 422 || len(out.Fields) != 3 {
			t.Fatalf("%d %+v", code, out.Fields)
		}
	})

	t.Run("eşik aşılınca biter", func(t *testing.T) {
		d := c.wait(start(setup("Mikroservis mi monolit mi?", 2)), finished)
		if d.Status != "completed" || d.Winner == nil || *d.Winner != 0 || *d.EndReason != "threshold" || d.CurrentRound != 2 {
			t.Fatalf("%s kazanan %v neden %v tur %d hata %v", d.Status, d.Winner, d.EndReason, d.CurrentRound, d.Error)
		}
		if d.Verdict == nil || len(d.Verdict.Teams) != 2 || d.Cost <= 0 || d.CostPartial {
			t.Fatalf("karar %+v maliyet %v %v", d.Verdict, d.Cost, d.CostPartial)
		}
		if len(d.Evaluations) != 8 || len(d.Runs) != 2*2*5 {
			t.Fatalf("%d değerlendirme, %d iş", len(d.Evaluations), len(d.Runs))
		}
		got := map[string]int{}
		for _, check := range d.Checks {
			got[check.Result]++
		}
		if got["supported"] != 4 || got["rejected"] != 4 || got["unreachable"] != 4 {
			t.Fatalf("kaynak denetimi %v", got)
		}
	})

	t.Run("beş takım", func(t *testing.T) {
		d := c.wait(start(setup("Beş görüş", 5)), finished)
		sum := 0.0
		for _, team := range d.Teams {
			sum += *team.Percent
		}
		if d.Status != "completed" || sum < 99.5 || sum > 100.5 || d.Threshold != 38 {
			t.Fatalf("%s toplam %v eşik %v", d.Status, sum, d.Threshold)
		}
	})

	t.Run("çekilen takım", func(t *testing.T) {
		d := c.wait(start(setup("Konu "+fake.Withdraw, 2)), finished)
		if d.Status != "completed" || *d.EndReason != "withdrawn" || *d.Winner != 0 || d.Teams[1].WithdrawnRound == nil {
			t.Fatalf("%s %v %+v", d.Status, d.EndReason, d.Teams)
		}
		d = c.wait(start(setup("Konu "+fake.Withdraw+fake.Even, 3)), finished)
		if d.Status != "completed" || *d.EndReason != "max_rounds" || d.Threshold != 70 || d.Teams[2].Percent != nil {
			t.Fatalf("%s %v eşik %v %+v", d.Status, d.EndReason, d.Threshold, d.Teams)
		}
	})

	t.Run("hata veren agent takımı durdurmaz", func(t *testing.T) {
		d := c.wait(start(setup("Konu "+fake.FailAgent, 2)), finished)
		failed := 0
		for _, run := range d.Runs {
			if run.Status == "failed" {
				failed++
			}
		}
		if d.Status != "completed" || failed != 4 {
			t.Fatalf("%s, %d hata", d.Status, failed)
		}
	})

	t.Run("jüri çalışamazsa hata, sonra yeniden deneme", func(t *testing.T) {
		id := start(setup("Konu "+fake.NoCredit, 2))
		d := c.wait(id, finished)
		if d.Status != "error" || !strings.Contains(*d.Error, "bakiye") {
			t.Fatalf("%s %v", d.Status, d.Error)
		}
		before := len(d.Runs)
		if code := c.do("POST", "/debates/"+id+"/retry", nil, nil); code != 204 {
			t.Fatalf("yeniden deneme %d", code)
		}
		d = c.wait(id, finished)
		if d.Status != "error" || len(d.Runs) != before {
			t.Fatalf("tamamlanan işler tekrarlanmamalı: %s %d/%d", d.Status, len(d.Runs), before)
		}
	})

	t.Run("hemen kes", func(t *testing.T) {
		id := start(setup("Durdurulacak "+fake.Even, 2))
		c.wait(id, func(d detail) bool { return len(d.Runs) > 2 })
		if code := c.do("POST", "/debates/"+id+"/stop", nil, nil); code != 204 {
			t.Fatalf("durdurma %d", code)
		}
		d := c.wait(id, func(d detail) bool {
			for _, run := range d.Runs {
				if run.Status == "running" || run.Status == "waiting" {
					return false
				}
			}
			return d.Status == "stopped"
		})
		if d.Winner != nil {
			t.Fatal("durdurulan münazaranın kazananı olmamalı")
		}
	})

	t.Run("tur sonunda kes ve yorum", func(t *testing.T) {
		id := start(setup("Kesilecek "+fake.Even, 2))
		if code := c.do("POST", "/debates/"+id+"/comments", map[string]string{"body": "Maliyeti de tartışın"}, nil); code != 200 {
			t.Fatalf("yorum %d", code)
		}
		c.wait(id, func(d detail) bool { return d.CurrentRound == 2 })
		if code := c.do("PUT", "/debates/"+id+"/stop-at-round-end", nil, nil); code != 204 {
			t.Fatalf("tur sonunda kes %d", code)
		}
		if code := c.do("POST", "/debates/"+id+"/comments", map[string]string{"body": "Geç kaldı"}, nil); code != 409 {
			t.Fatalf("kesilecek münazaraya yorum %d", code)
		}
		d := c.wait(id, finished)
		if *d.EndReason != "user" || d.CurrentRound != 2 || len(d.Comments) != 1 || d.Comments[0].Round != 2 {
			t.Fatalf("%v tur %d %+v", *d.EndReason, d.CurrentRound, d.Comments)
		}
	})

	t.Run("otomatik oluştur", func(t *testing.T) {
		var out engine.Suggestion
		if code := c.do("POST", "/debates/suggest", map[string]any{"topic": "Konu", "count": 3, "model": chat}, &out); code != 200 || len(out.Teams) != 3 || out.Teams[0].TemplateID == "" {
			t.Fatalf("%d %+v", code, out)
		}
	})

	t.Run("sağlayıcı kullanımı", func(t *testing.T) {
		var places []string
		c.do("GET", "/providers/"+id+"/usage", nil, &places)
		if len(places) != 1 || !strings.HasPrefix(places[0], "Ayarlar") {
			t.Fatalf("%v", places)
		}
	})
}
