package mcpserver

import (
	"context"
	"fmt"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"kolegyum/internal/model"
	"kolegyum/internal/store"
)

func contains(text, search string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(strings.TrimSpace(search)))
}

func more(total, limit int) string {
	if total <= limit {
		return ""
	}
	return fmt.Sprintf("%d kayıttan ilk %d tanesi gösteriliyor; search ile daralt.", total, limit)
}

type debate struct {
	store.Debate
	Teams       []store.DebateTeam          `json:"teams"`
	Rounds      []store.Round               `json:"rounds"`
	Runs        []store.ListRunSummariesRow `json:"runs"`
	Checks      []store.SourceCheck         `json:"checks"`
	Evaluations []store.Evaluation          `json:"evaluations"`
	Comments    []store.Comment             `json:"comments"`
}

func (d *debate) team(idx int) string {
	if idx < 0 || idx >= len(d.Teams) {
		return ""
	}
	return d.Teams[idx].Name
}

type teamState struct {
	Name           string   `json:"name"`
	Side           string   `json:"side"`
	Percent        *float64 `json:"percent,omitempty"`
	WithdrawnRound *int32   `json:"withdrawn_round,omitempty"`
	WithdrawReason string   `json:"withdraw_reason,omitempty"`
}

func teamStates(teams []store.DebateTeam) []teamState {
	out := []teamState{}
	for _, t := range teams {
		out = append(out, teamState{t.Name, t.Side, t.Percent, t.WithdrawnRound, t.WithdrawReason})
	}
	return out
}

type report struct {
	ID          string `json:"report_id"`
	Team        string `json:"team"`
	Role        string `json:"role"`
	Kind        string `json:"kind"`
	Model       string `json:"model,omitempty"`
	Status      string `json:"status"`
	Task        string `json:"task,omitempty"`
	Activity    string `json:"activity,omitempty"`
	Summary     string `json:"summary,omitempty"`
	SourceCount int32  `json:"source_count,omitempty"`
	Error       string `json:"error,omitempty"`
}

func (d *debate) report(r store.ListRunSummariesRow) report {
	return report{r.ID, d.team(int(r.TeamIdx)), r.Role, r.Kind, r.Model, r.Status, r.Task, r.Activity, r.Summary, r.SourceCount, r.Error}
}

// state münazaranın özetidir; uzun metinler get_round ve get_report ile alınır.
func (d *debate) state() any {
	type round struct {
		Number   int32              `json:"number"`
		Percents map[string]float64 `json:"percents,omitempty"`
		Finished bool               `json:"finished"`
	}
	type teamVerdict struct {
		Team       string `json:"team"`
		Strongest  string `json:"strongest"`
		Weaknesses string `json:"weaknesses"`
	}
	type verdict struct {
		Why           string        `json:"why"`
		Decisive      []string      `json:"decisive"`
		Teams         []teamVerdict `json:"teams"`
		Disagreements string        `json:"disagreements,omitempty"`
	}
	out := struct {
		ID                 string      `json:"id"`
		Topic              string      `json:"topic"`
		Status             string      `json:"status"`
		Step               string      `json:"step"`
		Round              int32       `json:"current_round"`
		MaxRounds          int         `json:"max_rounds"`
		Threshold          float64     `json:"threshold"`
		StopsAtRoundEnd    bool        `json:"stops_at_round_end,omitempty"`
		Teams              []teamState `json:"teams"`
		Rounds             []round     `json:"rounds"`
		Working            []report    `json:"working,omitempty"`
		Winner             string      `json:"winner,omitempty"`
		EndReason          *string     `json:"end_reason,omitempty"`
		Verdict            *verdict    `json:"verdict,omitempty"`
		FinalPresentations []report    `json:"final_presentations,omitempty"`
		Error              *string     `json:"error,omitempty"`
		Cost               float64     `json:"cost_usd"`
		CostPartial        bool        `json:"cost_is_partial,omitempty"`
		CreatedAt          time.Time   `json:"created_at"`
		FinishedAt         *time.Time  `json:"finished_at,omitempty"`
	}{ID: d.ID, Topic: d.Topic, Status: d.Status, Step: d.Step, Round: d.CurrentRound, MaxRounds: d.Setup.Rules.MaxRounds, Threshold: d.Threshold,
		StopsAtRoundEnd: d.StopRequested && d.Status == "running", Teams: teamStates(d.Teams), Rounds: []round{}, EndReason: d.EndReason, Error: d.Error,
		Cost: d.Cost, CostPartial: d.CostPartial, CreatedAt: d.CreatedAt, FinishedAt: d.FinishedAt}
	for _, r := range d.Rounds {
		item := round{r.Number, map[string]float64{}, r.FinishedAt != nil}
		for i, p := range r.Percents {
			if p != nil {
				item.Percents[d.team(i)] = *p
			}
		}
		out.Rounds = append(out.Rounds, item)
	}
	for _, r := range d.Runs {
		if r.Status == "running" {
			out.Working = append(out.Working, d.report(r))
		}
		if d.Status == "completed" && r.Kind == "presentation" && r.Round == d.CurrentRound {
			out.FinalPresentations = append(out.FinalPresentations, d.report(r))
		}
	}
	if d.Winner != nil {
		out.Winner = d.team(int(*d.Winner))
	}
	if v := d.Verdict; v != nil {
		out.Verdict = &verdict{Why: v.Why, Decisive: v.Decisive, Teams: []teamVerdict{}, Disagreements: v.Disagreements}
		for _, t := range v.Teams {
			out.Verdict.Teams = append(out.Verdict.Teams, teamVerdict{d.team(t.Team), t.Strongest, t.Weaknesses})
		}
	}
	return out
}

func (d *debate) round(n int32) (any, error) {
	type plan struct {
		Team     string       `json:"team"`
		Decision string       `json:"decision"`
		Position string       `json:"position"`
		Reason   string       `json:"reason,omitempty"`
		Briefing string       `json:"briefing,omitempty"`
		Tasks    []model.Task `json:"tasks,omitempty"`
	}
	type check struct {
		Team        string   `json:"team"`
		Claim       string   `json:"claim"`
		URL         string   `json:"url"`
		Result      string   `json:"result"`
		Probability *float64 `json:"probability,omitempty"`
		Note        string   `json:"note,omitempty"`
	}
	type score struct {
		TeamName string `json:"team_name"`
		model.Score
	}
	type evaluation struct {
		Juror  string  `json:"juror"`
		Status string  `json:"status"`
		Scores []score `json:"scores"`
		Error  string  `json:"error,omitempty"`
	}
	out := struct {
		Round    int32        `json:"round"`
		Plans    []plan       `json:"plans"`
		Reports  []report     `json:"reports"`
		Checks   []check      `json:"source_checks"`
		Jury     []evaluation `json:"jury"`
		Comments []string     `json:"user_comments,omitempty"`
	}{n, []plan{}, []report{}, []check{}, []evaluation{}, nil}
	if n < 1 || n > d.CurrentRound {
		return nil, fmt.Errorf("bu tur henüz başlamadı; şu anki tur %d", d.CurrentRound)
	}
	for _, r := range d.Runs {
		switch {
		case r.Round != n:
		case r.Kind != "plan":
			out.Reports = append(out.Reports, d.report(r))
		case r.Plan != nil:
			out.Plans = append(out.Plans, plan{d.team(int(r.TeamIdx)), r.Plan.Decision, r.Plan.Position, r.Plan.Reason, r.Plan.Briefing, r.Plan.Tasks})
		}
	}
	for _, c := range d.Checks {
		if c.Round == n {
			out.Checks = append(out.Checks, check{d.team(int(c.TeamIdx)), c.Claim, c.URL, c.Result, c.Probability, c.Note})
		}
	}
	for _, e := range d.Evaluations {
		if e.Round != n {
			continue
		}
		item := evaluation{Status: e.Status, Scores: []score{}, Error: e.Error}
		if int(e.JurorIdx) < len(d.Setup.Jury) {
			item.Juror = d.Setup.Jury[e.JurorIdx].Name
		}
		for _, x := range e.Scores {
			item.Scores = append(item.Scores, score{d.team(x.Team), x})
		}
		out.Jury = append(out.Jury, item)
	}
	for _, c := range d.Comments {
		if c.Round == n {
			out.Comments = append(out.Comments, c.Body)
		}
	}
	return out, nil
}

const maxWait = 50 // saniye; istemcilerin çoğu bir dakikada zaman aşımına uğrar

// wait adım veya durum değişene kadar bekler.
func (s *server) wait(ctx context.Context, id string, seconds int) (*debate, error) {
	deadline := time.Now().Add(time.Duration(min(seconds, maxWait)) * time.Second)
	var first *debate
	for {
		d := &debate{}
		if err := s.get(ctx, "/debates/{id}", id, d); err != nil {
			return nil, err
		}
		if first == nil {
			first = d
		}
		if d.Status != "running" || d.Step != first.Step || d.CurrentRound != first.CurrentRound || time.Now().After(deadline) || !s.pause(ctx, time.Second) {
			return d, nil
		}
	}
}

func (s *server) addDebateTools(m *sdk.Server) {
	add(m, "suggest_teams", "Takım öner", "Konu için savunulabilecek görüşleri ve uygun takım şablonlarını önerir. Model bakiyesi harcar. Sonuç start_debate'in teams alanına verilebilir.", adds,
		func(ctx context.Context, in struct {
			Topic   string `json:"topic" jsonschema:"Münazara konusu"`
			Context string `json:"context,omitempty" jsonschema:"Ek bilgi"`
			Count   int    `json:"count,omitempty" jsonschema:"Takım sayısı; boşsa model seçer"`
			Model   string `json:"model,omitempty" jsonschema:"Ayarlarda öneri modeli seçilmemişse kullanılacak model"`
		}) (any, error) {
			c, err := s.catalog(ctx)
			if err != nil {
				return nil, err
			}
			ref, err := c.model(in.Model)
			if err != nil {
				return nil, err
			}
			var out struct {
				Reason string            `json:"reason"`
				Teams  []model.TeamSetup `json:"teams"`
			}
			if err := s.call(ctx, "POST", "/debates/suggest", map[string]any{"topic": in.Topic, "context": in.Context, "count": in.Count, "model": ref}, &out); err != nil {
				return nil, err
			}
			teams := []teamData{}
			for _, t := range out.Teams {
				teams = append(teams, teamData{t.Name, t.Side, t.TemplateID, c.label(t.Model)})
			}
			return map[string]any{"reason": out.Reason, "teams": teams}, nil
		})

	type startInput struct {
		DebateTemplate string `json:"debate_template,omitempty" jsonschema:"Münazara şablonunun adı veya kimliği. Verilen diğer alanlar şablondakilerin yerine geçer"`
		setupData
	}
	add(m, "start_debate", "Münazara başlat", "Yeni bir münazara başlatır ve kimliğini döndürür. Kullanıcının model bakiyesini harcar. Şablon verilmezse topic, teams ve genellikle model gerekir; jüri ve kurallar kayıtlı ayarlardan gelir.", adds,
		func(ctx context.Context, in startInput) (any, error) {
			c, err := s.catalog(ctx)
			if err != nil {
				return nil, err
			}
			var setup model.Setup
			if in.DebateTemplate != "" {
				t, err := s.debateTemplate(ctx, in.DebateTemplate)
				if err != nil {
					return nil, err
				}
				setup = t.Setup
			}
			if setup, err = s.complete(ctx, setup); err != nil {
				return nil, err
			}
			if setup, err = c.setup(setup, in.setupData); err != nil {
				return nil, err
			}
			var out struct{ ID string }
			if err := s.call(ctx, "POST", "/debates", setup, &out); err != nil {
				return nil, err
			}
			return map[string]string{"id": out.ID, "next": "İlerlemeyi get_debate ile izle; wait_seconds ver."}, nil
		})

	add(m, "list_debates", "Münazaraları listele", "Münazaraları en yeniden eskiye listeler.", reads,
		func(ctx context.Context, in struct {
			Search string `json:"search,omitempty" jsonschema:"Konuda aranacak metin"`
			Status string `json:"status,omitempty" jsonschema:"running, completed, stopped veya error"`
		}) (any, error) {
			var list []struct {
				store.ListDebatesRow
				Teams []store.DebateTeam `json:"teams"`
			}
			if err := s.call(ctx, "GET", "/debates", nil, &list); err != nil {
				return nil, err
			}
			type item struct {
				ID        string      `json:"id"`
				Topic     string      `json:"topic"`
				Status    string      `json:"status"`
				Round     int32       `json:"current_round"`
				Teams     []teamState `json:"teams"`
				Winner    string      `json:"winner,omitempty"`
				CreatedAt time.Time   `json:"created_at"`
			}
			const limit = 30
			out, total := []item{}, 0
			for _, d := range list {
				if in.Status != "" && d.Status != in.Status || !contains(d.Topic, in.Search) {
					continue
				}
				if total++; len(out) == limit {
					continue
				}
				x := item{d.ID, d.Topic, d.Status, d.CurrentRound, teamStates(d.Teams), "", d.CreatedAt}
				if d.Winner != nil && int(*d.Winner) < len(d.Teams) {
					x.Winner = d.Teams[*d.Winner].Name
				}
				out = append(out, x)
			}
			return map[string]any{"debates": out, "total": total, "note": more(total, limit)}, nil
		})

	add(m, "get_debate", "Münazara durumu ve sonucu", "Münazaranın aşamasını, puanlarını, o an çalışan agent'ları ve bittiyse kazananı ile gerekçeli kararı döndürür. status: running, completed, stopped, error. step: research, presentation, audit, jury, decision.", reads,
		func(ctx context.Context, in struct {
			ID   string `json:"id" jsonschema:"Münazara kimliği"`
			Wait int    `json:"wait_seconds,omitempty" jsonschema:"Aşama değişene veya münazara bitene kadar en fazla bu kadar saniye bekle (0-50)"`
		}) (any, error) {
			d, err := s.wait(ctx, in.ID, in.Wait)
			if err != nil {
				return nil, err
			}
			return d.state(), nil
		})

	add(m, "get_round", "Tur ayrıntıları", "Bir turda takımların planlarını, rapor özetlerini, kaynak denetimini ve jüri puanlarını döndürür.", reads,
		func(ctx context.Context, in struct {
			ID    string `json:"id" jsonschema:"Münazara kimliği"`
			Round int32  `json:"round" jsonschema:"Tur numarası, 1'den başlar"`
		}) (any, error) {
			d := &debate{}
			if err := s.get(ctx, "/debates/{id}", in.ID, d); err != nil {
				return nil, err
			}
			return d.round(in.Round)
		})

	add(m, "get_report", "Raporu oku", "Bir araştırma raporunun veya takım sunumunun tam metnini ve kaynaklarını döndürür.", reads,
		func(ctx context.Context, in struct {
			ID string `json:"report_id" jsonschema:"get_debate veya get_round'daki report_id"`
		}) (any, error) {
			var r store.AgentRun
			if err := s.get(ctx, "/reports/{id}", in.ID, &r); err != nil {
				return nil, err
			}
			return map[string]any{"role": r.Role, "kind": r.Kind, "round": r.Round, "status": r.Status, "task": r.Task, "report": r.Report, "sources": r.Sources, "searches": r.Searches, "error": r.Error}, nil
		})

	add(m, "add_comment", "Yorum ekle", "Süren münazaraya yorum yazar; takımlar ve jüri sonraki turda dikkate alır.", adds,
		func(ctx context.Context, in struct {
			ID   string `json:"id" jsonschema:"Münazara kimliği"`
			Body string `json:"body" jsonschema:"Yorum, en fazla 4000 karakter"`
		}) (any, error) {
			path, err := at("/debates/{id}/comments", in.ID)
			if err != nil {
				return nil, err
			}
			var c store.Comment
			if err := s.call(ctx, "POST", path, map[string]string{"body": in.Body}, &c); err != nil {
				return nil, err
			}
			return map[string]any{"id": c.ID, "round": c.Round}, nil
		})

	add(m, "stop_debate", "Münazarayı durdur", "Münazarayı durdurur. now=false: içinde bulunulan tur biter ve kazanan seçilir. now=true: hemen kesilir, kazanan seçilmez ve geri alınamaz.", changes,
		func(ctx context.Context, in struct {
			ID  string `json:"id" jsonschema:"Münazara kimliği"`
			Now bool   `json:"now" jsonschema:"true ise hemen keser"`
		}) (any, error) {
			method, path := "PUT", "/debates/{id}/stop-at-round-end"
			if in.Now {
				method, path = "POST", "/debates/{id}/stop"
			}
			return s.act(ctx, method, path, in.ID)
		})

	add(m, "retry_debate", "Yeniden dene", "Hata veren münazarayı kaldığı yerden sürdürür. Model bakiyesi harcar.", adds,
		func(ctx context.Context, in idInput) (any, error) {
			return s.act(ctx, "POST", "/debates/{id}/retry", in.ID)
		})
}

// act münazaranın durumunu değiştirir ve yeni durumu döndürür.
func (s *server) act(ctx context.Context, method, path, id string) (any, error) {
	path, err := at(path, id)
	if err != nil {
		return nil, err
	}
	d := &debate{}
	if err := s.call(ctx, method, path, nil, nil); err != nil {
		return nil, err
	}
	if err := s.get(ctx, "/debates/{id}", id, d); err != nil {
		return nil, err
	}
	return d.state(), nil
}
