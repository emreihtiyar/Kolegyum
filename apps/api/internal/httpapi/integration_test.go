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
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"kolegyum/internal/db"
	"kolegyum/internal/engine"
	"kolegyum/internal/fake"
	"kolegyum/internal/mcp"
	"kolegyum/internal/model"
	"kolegyum/internal/secret"
	"kolegyum/internal/store"
	"kolegyum/internal/tools"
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
	servers := mcp.New(pool, box, webpage.NewClient(true))
	provider := httptest.NewServer(fake.Handler("gizli-token-1234", 5*time.Millisecond))
	pages := webpage.New(true)
	kit := tools.New(pages, provider.URL+"/jina")
	eng := engine.New(pool, box, pages, kit, servers, hub)
	stopped := make(chan struct{})
	go func() { eng.Run(ctx); close(stopped) }()
	server := httptest.NewServer(New(Deps{DB: pool, Pool: pool, Box: box, Engine: eng, Tools: kit, MCP: servers, Hub: hub, Closing: ctx.Done()}))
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
	c.do("POST", "/providers", map[string]any{"name": "Sahte", "base_url": provider.URL + "/v1/chat/completions/", "kind": "both", "token": "gizli-token-1234"}, &saved)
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

	t.Run("MCP sunucusu", func(t *testing.T) { testMCPServer(t, client{t, server.URL}, jury) })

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

	t.Run("Araçlar", func(t *testing.T) { testTools(t, c, pool, templates[0], setup, start) })
	t.Run("MCP", func(t *testing.T) { testMCP(t, c, provider.URL, templates[0], setup, start) })
}

func testTools(t *testing.T, c client, pool *pgxpool.Pool, template store.TeamTemplate, setup func(string, int) model.Setup, start func(model.Setup) string) {
	const path = "/tools/jina_search"
	get := func() (item toolItem) {
		t.Helper()
		var list []toolItem
		c.do("GET", "/tools", nil, &list)
		if len(list) != 3 {
			t.Fatalf("araçlar %+v", list)
		}
		return list[2]
	}
	save := func(secret any, values map[string]string) (item toolItem) {
		t.Helper()
		if code := c.do("PUT", path, map[string]any{"secret": secret, "values": values}, &item); code != 200 {
			t.Fatalf("kaydedilemedi: %d", code)
		}
		return item
	}
	test := func(want string) {
		t.Helper()
		var item toolItem
		if c.do("POST", path+"/test", nil, &item); item.Status != want {
			t.Fatalf("deneme %q (%s), beklenen %q", item.Status, item.StatusMessage, want)
		}
	}

	if item := get(); item.Ready || item.Values["count"] != "5" || item.Status != "unknown" {
		t.Fatalf("ayarsız araç %+v", item)
	}
	for _, body := range []map[string]any{{"secret": nil}, {"secret": " "}, {"secret": "a\nb"}, {"secret": "x", "values": map[string]string{"count": "99"}}} {
		if code := c.do("PUT", path, body, nil); code != 422 {
			t.Fatalf("%v kabul edilmemeli: %d", body, code)
		}
	}
	if code := c.do("POST", path+"/test", nil, nil); code != 409 {
		t.Fatalf("anahtarsız deneme: %d", code)
	}
	if a, b := c.do("PUT", "/tools/read_page", map[string]any{}, nil), c.do("PUT", "/tools/yok", map[string]any{}, nil); a != 409 || b != 404 {
		t.Fatalf("ayarı olmayan %d, bilinmeyen %d", a, b)
	}
	save("yanlış", nil)
	test("bad_key")
	if get().Ready {
		t.Fatal("anahtarı reddedilen araç hazır görünmemeli")
	}
	save(fake.JinaEmptyKey, nil)
	test("no_credit")
	if item := save(fake.JinaKey, map[string]string{"count": "3"}); item.SecretHint != "••••1234" || !item.Ready || item.Status != "unknown" {
		t.Fatalf("kayıt %+v", item)
	}
	test("ok")
	if item := save(nil, map[string]string{"count": "3", "content": "full"}); item.Status != "ok" || item.Values["content"] != "full" || item.SecretHint != "••••1234" {
		t.Fatalf("anahtar korunmalı %+v", item)
	}
	var plain bool
	if err := pool.QueryRow(context.Background(), "SELECT strpos(encode(secret_enc, 'escape'), 'jina_') > 0 FROM tool_settings").Scan(&plain); err != nil || plain {
		t.Fatalf("anahtar şifrelenmeli: %v", err)
	}

	// Yalnızca lider ve ilk alt agent Jina kullanır.
	original := template
	template.Agents = slices.Clone(template.Agents)
	template.Agents[0].Tools = []string{"jina_search", "jina_search", "bilinmeyen"}
	template.Leader.Tools = []string{"jina_search"}
	var stored store.TeamTemplate
	if code := c.do("PUT", "/team-templates/"+template.ID, template, &stored); code != 200 || !slices.Equal(stored.Agents[0].Tools, []string{"jina_search"}) {
		t.Fatalf("şablon %d %+v", code, stored.Agents[0].Tools)
	}
	var places []string
	if c.do("GET", path+"/usage", nil, &places); !slices.Equal(places, []string{"Genel: Takım lideri", "Genel: Araştırmacı"}) {
		t.Fatalf("kullanım %v", places)
	}
	// find ilk takımın 1. turdaki raporunu döndürür.
	find := func(d detail, kind string) (report store.AgentRun) {
		t.Helper()
		for _, run := range d.Runs {
			if run.Kind == kind && run.TeamIdx == 0 && run.AgentIdx == 0 && run.Round == 1 {
				c.do("GET", "/reports/"+run.ID, nil, &report)
				return report
			}
		}
		t.Fatalf("%s yok", kind)
		return report
	}
	debate := func(topic string) detail {
		t.Helper()
		d := c.wait(start(setup(topic, 2)), finished)
		if d.Status != "completed" {
			t.Fatalf("%s %v", d.Status, d.Error)
		}
		return d
	}
	d := debate("Jina'lı konu")
	if run := find(d, "presentation"); !slices.Equal(run.Searches, []string{"planı etkileyecek gelişmeler"}) || len(run.Sources) != 3 {
		t.Fatalf("liderin araması sunumda görünmeli: %v %+v", run.Searches, run.Sources)
	}
	if run := find(d, "research"); len(run.Searches) != 1 || len(run.Sources) != 3 || !run.Sources[0].Read {
		t.Fatalf("Jina sonucu kaydedilmedi: %v %+v", run.Searches, run.Sources)
	}
	// Bakiye biterse münazara sürer, durum ayar ekranına yansır.
	save(fake.JinaEmptyKey, nil)
	if run := find(debate("Bakiyesiz konu"), "research"); len(run.Sources) != 0 || get().Status != "no_credit" {
		t.Fatalf("bakiye bitince %+v, durum %q", run.Sources, get().Status)
	}
	if a, b := c.do("DELETE", path, nil, nil), c.do("DELETE", path, nil, nil); a != 204 || b != 404 {
		t.Fatalf("silme %d %d", a, b)
	}
	if run := find(debate("Ayarsız konu"), "research"); len(run.Searches) != 0 {
		t.Fatalf("ayarsız araç verilmemeli: %v", run.Searches)
	}
	c.do("PUT", "/team-templates/"+template.ID, original, nil)
}

func testMCP(t *testing.T, c client, remote string, template store.TeamTemplate, setup func(string, int) model.Setup, start func(model.Setup) string) {
	add := func(name, path, auth string, secret any) store.McpServer {
		t.Helper()
		var s store.McpServer
		if code := c.do("POST", "/mcp", map[string]any{"name": name, "url": remote + path, "auth": auth, "secret": secret}, &s); code != 200 {
			t.Fatalf("%s eklenemedi: %d", name, code)
		}
		return s
	}
	status := func(s store.McpServer, want string, tools int) {
		t.Helper()
		if s.Status != want || len(s.Tools) != tools {
			t.Fatalf("%s: durum %q (%s), %d araç", s.Name, s.Status, s.StatusMessage, len(s.Tools))
		}
	}

	open := add("Notlar", "/mcp", "none", nil)
	status(open, "ok", 2)
	if open.Tools[0].Enabled || !open.Tools[0].ReadOnly || open.Tools[1].ReadOnly {
		t.Fatalf("araçlar kapalı gelmeli: %+v", open.Tools)
	}
	status(add("Eski", "/sse", "none", nil), "ok", 2)
	status(add("Girişsiz", "/mcp-token", "none", nil), "needs_auth", 0)
	status(add("Yanlış", "/mcp-token", "token", "hatalı-token"), "bad_token", 0)
	status(add("Yok", "/bulunmayan", "none", nil), "error", 0)
	locked := add("Kilitli", "/mcp-token", "token", fake.MCPToken)
	status(locked, "ok", 2)
	if locked.SecretHint != "••••1234" {
		t.Fatalf("ipucu %q", locked.SecretHint)
	}
	if code := c.do("PUT", "/mcp/"+locked.ID, map[string]any{"name": "Kilitli", "url": "http://baska.test/mcp", "auth": "token"}, nil); code != 422 {
		t.Fatalf("adres değişince token yeniden istenmeli: %d", code)
	}

	var leaked atomic.Bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { leaked.Store(true) }))
	defer other.Close()
	redirect := http.RedirectHandler(other.URL, http.StatusTemporaryRedirect)
	for name, handler := range map[string]http.HandlerFunc{
		"Yönlenen": redirect.ServeHTTP,
		"Eski yönlenen": func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet { // SSE'ye düşürür
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "event: endpoint\ndata: %s/mesaj\n\n", other.URL)
		},
	} {
		redirecting := httptest.NewServer(handler)
		defer redirecting.Close()
		var moved store.McpServer
		c.do("POST", "/mcp", map[string]any{"name": name, "url": redirecting.URL, "auth": "token", "secret": "gizli"}, &moved)
		if status(moved, "error", 0); leaked.Load() {
			t.Fatalf("%s: istek başka sunucuya gitmemeli", name)
		}
	}

	// OAuth: giriş, dönüş, yenileme ve iptal.
	oauth := add("Girişli", "/mcp-oauth", "oauth", nil)
	status(oauth, "needs_login", 0)
	req, _ := http.NewRequest("POST", c.url+"/api/mcp/"+oauth.ID+"/login", nil)
	req.Header.Set("Origin", c.url)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var login struct{ URL string }
	_ = json.NewDecoder(res.Body).Decode(&login)
	_ = res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(login.URL, "code_challenge=") {
		t.Fatalf("giriş başlamadı: %d %q", res.StatusCode, login.URL)
	}
	// Tarayıcı gibi yönlendirmeleri izler; son adres arayüz sayfasıdır.
	res, err = http.Get(login.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if got := res.Request.URL.Query().Get("baglandi"); got != oauth.ID {
		t.Fatalf("giriş dönüşü: %s", res.Request.URL)
	}
	refresh := func() (s store.McpServer) {
		c.do("POST", "/mcp/"+oauth.ID+"/refresh", nil, &s)
		return s
	}
	status(refresh(), "ok", 2)
	cancel := func(query string) {
		res, err := http.Post(remote+"/oauth/iptal"+query, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
	}
	cancel("")
	status(refresh(), "ok", 2) // reddedilen token yenilenir
	if res, err := http.Get(c.url + "/api/mcp/callback?state=uydurma&code=x"); err != nil || res.Request.URL.Query().Get("hata") == "" {
		t.Fatalf("bilinmeyen dönüş reddedilmeli: %v", err)
	}

	// Yalnızca lider ve ilk alt agent MCP kullanır; yalnızca açık araç verilir.
	for _, s := range []store.McpServer{open, oauth} {
		var saved store.McpServer
		c.do("PUT", "/mcp/"+s.ID+"/tools", map[string]any{"enabled": []string{"not_ara"}}, &saved)
		if !saved.Tools[0].Enabled || saved.Tools[1].Enabled {
			t.Fatalf("araç seçimi: %+v", saved.Tools)
		}
	}
	template.Leader.MCP = []model.MCPRef{{ID: open.ID}}
	template.Agents[0].MCP = []model.MCPRef{{ID: oauth.ID}}
	template.Agents[0].Tools = []string{}
	var stored store.TeamTemplate
	if code := c.do("PUT", "/team-templates/"+template.ID, template, &stored); code != 200 || len(stored.Leader.MCP) != 1 {
		t.Fatalf("şablon %d %+v", code, stored.Leader)
	}
	var places []string
	if c.do("GET", "/mcp/"+oauth.ID+"/usage", nil, &places); len(places) != 1 {
		t.Fatalf("kullanım %v", places)
	}
	id := start(setup("MCP'li konu", 2))
	d := c.wait(id, finished)
	if d.Status != "completed" {
		t.Fatalf("%s %v", d.Status, d.Error)
	}
	for _, run := range d.Runs {
		want := int32(0)
		if run.TeamIdx == 0 && (run.Kind != "research" || run.AgentIdx == 0) {
			want = 1
		}
		if run.Kind == "presentation" {
			want = 0 // sahte model sunumda araç kullanmaz
		}
		if run.CallCount != want || run.Status != "done" {
			t.Fatalf("%d. takım %s %d: %d çağrı, %s", run.TeamIdx, run.Kind, run.AgentIdx, run.CallCount, run.Error)
		}
	}
	found := false
	for _, check := range d.Checks {
		if call, ok := strings.CutPrefix(check.URL, "mcp://"); ok {
			found = true
			var saved store.ToolCall
			c.do("GET", "/debates/"+id+"/tool-calls/"+call, nil, &saved)
			if check.Result != "supported" || saved.Tool != "not_ara" || !strings.Contains(saved.Result, "8 güne") {
				t.Fatalf("MCP kaynağı %+v %+v", check, saved)
			}
		}
	}
	for _, run := range d.Runs {
		if run.TeamIdx == 0 && run.Kind == "presentation" {
			var report struct {
				Calls []store.ToolCall `json:"tool_calls"`
			}
			if c.do("GET", "/reports/"+run.ID, nil, &report); len(report.Calls) != 1 {
				t.Fatalf("sunumda liderin hazırlık çağrısı görünmeli: %+v", report.Calls)
			}
		}
	}
	if !found {
		t.Fatal("MCP sonucu denetlenmedi")
	}

	cancel("?hepsi=1")
	status(refresh(), "needs_login", 2)
}
