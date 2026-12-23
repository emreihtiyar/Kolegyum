package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"kolegyum/internal/model"
	"kolegyum/internal/store"
)

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

// testMCPServer bir AI aracının yapacağı işleri gerçek bir MCP istemcisiyle yapar.
func testMCPServer(t *testing.T, c client, ready model.Jury) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	connect := func(key string) (*sdk.ClientSession, error) {
		return sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, &sdk.StreamableClientTransport{
			Endpoint: c.url + "/api/mcp-server", HTTPClient: &http.Client{Transport: bearer(key)}, DisableStandaloneSSE: true}, nil)
	}
	if code := c.do("POST", "/mcp-server", map[string]any{}, nil); code != 401 {
		t.Fatalf("anahtarsız istek: %d", code)
	}
	if _, err := connect("kolegyum_yanlis"); err == nil {
		t.Fatal("yanlış anahtar kabul edildi")
	}
	if code := c.do("POST", "/access-keys", map[string]string{"name": " "}, nil); code != 422 {
		t.Fatalf("adsız anahtar: %d", code)
	}
	var key struct{ ID, Key, Hint string }
	c.do("POST", "/access-keys", map[string]string{"name": "Deneme"}, &key)
	var raw json.RawMessage
	c.do("GET", "/access-keys", nil, &raw)
	if !strings.HasPrefix(key.Key, "kolegyum_") || strings.Contains(string(raw), key.Key) || strings.Contains(string(raw), "hash") {
		t.Fatalf("anahtar listede görünmemeli: %s", raw)
	}
	cs, err := connect(key.Key)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	try := func(name string, args any) (string, bool) {
		t.Helper()
		res, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return res.Content[0].(*sdk.TextContent).Text, res.IsError
	}
	call := func(name string, args, out any) {
		t.Helper()
		text, failed := try(name, args)
		if failed {
			t.Fatalf("%s: %s", name, text)
		}
		if out != nil {
			if err := json.Unmarshal([]byte(text), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	fails := func(name string, args any, want string) {
		t.Helper()
		if text, failed := try(name, args); !failed || !strings.Contains(text, want) {
			t.Fatalf("%s %q içeren bir hata vermeli: %v %s", name, want, failed, text)
		}
	}
	type m = map[string]any

	list, err := cs.ListTools(ctx, nil)
	if err != nil || len(list.Tools) != 17 {
		t.Fatalf("araçlar: %v %v", list, err)
	}
	var overview struct {
		TeamTemplates []struct{ ID, Name string } `json:"team_templates"`
	}
	call("get_overview", m{}, &overview)
	if len(overview.TeamTemplates) != 4 {
		t.Fatalf("şablonlar %+v", overview)
	}
	var models struct{ Models []struct{ ID string } }
	call("list_models", m{"search": "SOHBET-A", "kind": "chat"}, &models)
	if len(models.Models) != 1 || models.Models[0].ID != "deneme/sohbet-a" {
		t.Fatalf("modeller %+v", models)
	}

	// Takım şablonu: verilmeyen alanlar korunur.
	var team struct {
		ID, Name string
		Leader   struct{ Prompt, Model string }
		Agents   []struct{ Name, Prompt, Model string }
	}
	fails("save_team_template", m{"name": "Eksik"}, "leader.prompt")
	fails("save_team_template", m{"name": "X", "model": "yok/model"}, "list_models")
	call("save_team_template", m{"name": "MCP takımı", "leader": m{"name": "Lider", "prompt": "{{taraf}} görüşünü savun"},
		"agents": []m{{"name": "Biri", "prompt": "Araştır", "model": "deneme/sohbet-a", "tools": []string{"web_search"}}, {"name": "Öteki", "prompt": "Eleştir"}}}, &team)
	id := team.ID
	call("save_team_template", m{"id": id, "agents": []m{{"name": "Biri", "prompt": "Daha çok araştır"}}}, &team)
	if team.ID != id || team.Name != "MCP takımı" || team.Leader.Prompt != "{{taraf}} görüşünü savun" || len(team.Agents) != 1 || team.Agents[0].Prompt != "Daha çok araştır" || team.Agents[0].Model != "deneme/sohbet-a" {
		t.Fatalf("düzenleme %+v", team)
	}
	defer c.do("DELETE", "/team-templates/"+id, nil, nil)

	// Jüri
	var before, after model.Jury
	c.do("GET", "/jury", nil, &before)
	defer c.do("PUT", "/jury", before, nil)
	members := []m{}
	for _, j := range before.Members {
		name := "deneme/sohbet-a"
		if j.Kind == model.KindDecision {
			name = "deneme/karar"
		}
		members = append(members, m{"name": j.Name, "model": name})
	}
	call("save_jury", m{"members": members, "auditor": m{"model": "deneme/karar"}}, nil)
	c.do("GET", "/jury", nil, &after)
	if len(after.Members) != len(ready.Members) || after.Members[0].Prompt != before.Members[0].Prompt || after.Members[0].Model.ModelID != "deneme/sohbet-a" || after.Auditor.AcceptLimit != before.Auditor.AcceptLimit {
		t.Fatalf("jüri %+v", after)
	}
	fails("save_jury", m{"members": []m{}}, "En az bir LLM")

	// Münazara şablonu
	teams := []m{{"name": "A", "side": "Evet", "team_template": "mcp takımı"}, {"name": "B", "side": "Hayır", "team_template": overview.TeamTemplates[0].ID}}
	var tpl struct {
		ID    string
		Topic string
		Teams []m
		Max   int `json:"max_rounds"`
	}
	call("save_debate_template", m{"name": "MCP kurulumu", "model": "deneme/sohbet-a", "teams": teams}, &tpl)
	call("save_debate_template", m{"id": tpl.ID, "max_rounds": 2}, &tpl)
	if len(tpl.Teams) != 2 || tpl.Max != 2 || tpl.Topic != "" {
		t.Fatalf("münazara şablonu %+v", tpl)
	}
	defer c.do("DELETE", "/debate-templates/"+tpl.ID, nil, nil)

	// Münazara: şablondan başlat, bitene kadar izle, sonucu ve raporu oku.
	fails("start_debate", m{"debate_template": tpl.ID}, "Konu gerekli")
	var started struct{ ID string }
	call("start_debate", m{"debate_template": "MCP kurulumu", "topic": "MCP'den gelen konu"}, &started)
	var state struct {
		Status, Winner string
		Round          int `json:"current_round"`
		Verdict        *struct{ Why string }
		Final          []struct {
			ID string `json:"report_id"`
		} `json:"final_presentations"`
	}
	waits := 0
	for state.Status == "" || state.Status == "running" {
		call("get_debate", m{"id": started.ID, "wait_seconds": 20}, &state)
		if waits++; waits > 40 {
			t.Fatal("münazara bitmedi veya bekleme çalışmıyor")
		}
	}
	if state.Status != "completed" || state.Winner != "A" || state.Verdict == nil || state.Verdict.Why == "" || len(state.Final) != 2 {
		t.Fatalf("sonuç %+v", state)
	}
	var round struct {
		Plans, Reports []m
		Jury           []struct {
			Juror  string
			Scores []struct {
				Team string `json:"team_name"`
			}
		}
	}
	call("get_round", m{"id": started.ID, "round": 1}, &round)
	if len(round.Plans) != 2 || len(round.Reports) == 0 || len(round.Jury) != 4 || round.Jury[0].Scores[0].Team != "A" {
		t.Fatalf("tur %+v", round)
	}
	var report struct{ Report string }
	call("get_report", m{"report_id": state.Final[0].ID}, &report)
	if report.Report == "" {
		t.Fatal("rapor boş")
	}
	var debates struct{ Total int }
	call("list_debates", m{"search": "mcp'den", "status": "completed"}, &debates)
	if debates.Total != 1 {
		t.Fatalf("liste %+v", debates)
	}
	fails("get_round", m{"id": started.ID, "round": 9}, "henüz başlamadı")
	fails("get_debate", m{"id": "../providers"}, "geçersiz kimlik")
	fails("stop_debate", m{"id": started.ID, "now": true}, "zaten bitmiş")
	c.do("DELETE", "/debates/"+started.ID, nil, nil)

	// Silinen anahtar açık bağlantıda da çalışmaz.
	var keys []store.AccessKey
	if c.do("GET", "/access-keys", nil, &keys); len(keys) != 1 || keys[0].LastUsedAt == nil {
		t.Fatalf("anahtarlar %+v", keys)
	}
	c.do("DELETE", "/access-keys/"+key.ID, nil, nil)
	if _, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "list_debates"}); err == nil {
		t.Fatal("silinen anahtar hâlâ çalışıyor")
	}
}
