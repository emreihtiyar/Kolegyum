package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"kolegyum/internal/defaults"
	"kolegyum/internal/model"
	"kolegyum/internal/store"
)

// Seed kullanıcının ayarı henüz yoksa hazır şablonları, jüriyi ve kuralları ekler.
func Seed(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		created, err := q.CreateUserSettings(ctx, store.CreateUserSettingsParams{UserID: staticUser, Settings: defaults.Settings(), Jury: defaults.Jury()})
		if err != nil || created == 0 {
			return err
		}
		return addDefaultTemplates(ctx, q, staticUser, nil)
	})
}

func addDefaultTemplates(ctx context.Context, q *store.Queries, user string, skip map[string]bool) error {
	for _, t := range defaults.Templates() {
		if skip[t.Name] {
			continue
		}
		_, err := q.CreateTeamTemplate(ctx, store.CreateTeamTemplateParams{UserID: user, Name: t.Name, Description: t.Description, Leader: t.Leader, Agents: t.Agents})
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *api) listTeamTemplates(w http.ResponseWriter, r *http.Request) error {
	list, err := a.q.ListTeamTemplates(r.Context(), userOf(r))
	return respond(w, list, err)
}

func (a *api) getTeamTemplate(w http.ResponseWriter, r *http.Request) error {
	t, err := a.q.GetTeamTemplate(r.Context(), store.GetTeamTemplateParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	return respond(w, t, err)
}

type teamTemplateInput struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Model       *model.ModelRef `json:"model"`
	Leader      model.Agent     `json:"leader"`
	Agents      []model.Agent   `json:"agents"`
}

const maxAgents = 10

func (in *teamTemplateInput) validate() error {
	var p problems
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" {
		p.add("name", "Şablon adı gerekli")
	}
	in.Model = clean(in.Model)
	check := func(field string, agent *model.Agent) {
		if agent.Name = strings.TrimSpace(agent.Name); agent.Name == "" {
			p.add(field+".name", "Rol adı gerekli")
		}
		if strings.TrimSpace(agent.Prompt) == "" {
			p.add(field+".prompt", "Prompt gerekli")
		}
		agent.Model = clean(agent.Model)
		tools := []string{}
		for _, t := range agent.Tools {
			if t == model.ToolSearch || t == model.ToolRead {
				tools = append(tools, t)
			}
		}
		agent.Tools = tools
		servers := []model.MCPRef{}
		for _, ref := range agent.MCP {
			if ref = (model.MCPRef{ID: ref.ID}); ref.ID != "" && !slices.Contains(servers, ref) {
				servers = append(servers, ref)
			}
		}
		agent.MCP = servers
	}
	check("leader", &in.Leader)
	in.Leader.Tools = []string{} // lider web'de araştırma yapmaz; MCP kullanabilir
	for i := range in.Agents {
		check(fmt.Sprintf("agents.%d", i), &in.Agents[i])
	}
	if len(in.Agents) == 0 {
		p.add("agents", "En az bir alt agent gerekli")
	}
	if len(in.Agents) > maxAgents {
		p.add("agents", fmt.Sprintf("En fazla %d alt agent olabilir", maxAgents))
	}
	return p.err()
}

// clean yarım seçilmiş modeli boş sayar ve yalnızca kopyada bulunan sağlayıcı adını atar.
func clean(ref *model.ModelRef) *model.ModelRef {
	if ref.Empty() {
		return nil
	}
	return &model.ModelRef{ProviderID: ref.ProviderID, ModelID: ref.ModelID}
}

func (a *api) createTeamTemplate(w http.ResponseWriter, r *http.Request) error {
	in, err := read[teamTemplateInput](r)
	if err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	t, err := a.q.CreateTeamTemplate(r.Context(), store.CreateTeamTemplateParams{UserID: userOf(r), Name: in.Name, Description: in.Description, Model: in.Model, Leader: in.Leader, Agents: in.Agents})
	return respond(w, t, err)
}

func (a *api) updateTeamTemplate(w http.ResponseWriter, r *http.Request) error {
	in, err := read[teamTemplateInput](r)
	if err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	t, err := a.q.UpdateTeamTemplate(r.Context(), store.UpdateTeamTemplateParams{ID: chi.URLParam(r, "id"), UserID: userOf(r), Name: in.Name, Description: in.Description, Model: in.Model, Leader: in.Leader, Agents: in.Agents})
	return respond(w, t, err)
}

func (a *api) deleteTeamTemplate(w http.ResponseWriter, r *http.Request) error {
	n, err := a.q.DeleteTeamTemplate(r.Context(), store.DeleteTeamTemplateParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	return done(w, n, err)
}

// restoreTeamTemplates silinmiş hazır şablonları geri ekler; aynı adlı olanlara dokunmaz.
func (a *api) restoreTeamTemplates(w http.ResponseWriter, r *http.Request) error {
	list, err := a.q.ListTeamTemplates(r.Context(), userOf(r))
	if err != nil {
		return err
	}
	names := map[string]bool{}
	for _, t := range list {
		names[t.Name] = true
	}
	if err := addDefaultTemplates(r.Context(), a.q, userOf(r), names); err != nil {
		return err
	}
	return a.listTeamTemplates(w, r)
}

// ---- Münazara şablonları

type debateTemplateInput struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Setup       model.Setup `json:"setup"`
}

// validate yalnızca adı zorunlu tutar: şablon yarım bir kurulum olabilir, eksikler münazara
// başlatılırken tamamlanır.
func (in *debateTemplateInput) validate() error {
	var p problems
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" {
		p.add("name", "Şablon adı gerekli")
	}
	if len(in.Setup.Teams) > maxTeamsLimit || len(in.Setup.Jury) > maxJurors {
		p.add("setup", "Kurulum çok büyük")
	}
	in.Setup = trimSetup(in.Setup)
	return p.err()
}

func (a *api) listDebateTemplates(w http.ResponseWriter, r *http.Request) error {
	list, err := a.q.ListDebateTemplates(r.Context(), userOf(r))
	return respond(w, list, err)
}

func (a *api) createDebateTemplate(w http.ResponseWriter, r *http.Request) error {
	in, err := read[debateTemplateInput](r)
	if err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	t, err := a.q.CreateDebateTemplate(r.Context(), store.CreateDebateTemplateParams{UserID: userOf(r), Name: in.Name, Description: in.Description, Setup: in.Setup})
	return respond(w, t, err)
}

func (a *api) updateDebateTemplate(w http.ResponseWriter, r *http.Request) error {
	in, err := read[debateTemplateInput](r)
	if err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	t, err := a.q.UpdateDebateTemplate(r.Context(), store.UpdateDebateTemplateParams{ID: chi.URLParam(r, "id"), UserID: userOf(r), Name: in.Name, Description: in.Description, Setup: in.Setup})
	return respond(w, t, err)
}

func (a *api) deleteDebateTemplate(w http.ResponseWriter, r *http.Request) error {
	n, err := a.q.DeleteDebateTemplate(r.Context(), store.DeleteDebateTemplateParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	return done(w, n, err)
}

// ---- Jüri ve ayarlar

func (a *api) getJury(w http.ResponseWriter, r *http.Request) error {
	s, err := a.q.GetUserSettings(r.Context(), userOf(r))
	return respond(w, s.Jury, err)
}

const maxJurors = 9

func validateJury(p *problems, members []model.Juror, auditor *model.Auditor) {
	written := false
	for i := range members {
		m, field := &members[i], fmt.Sprintf("jury.%d", i)
		if m.Name = strings.TrimSpace(m.Name); m.Name == "" {
			p.add(field+".name", "Ad gerekli")
		}
		if strings.TrimSpace(m.Prompt) == "" {
			p.add(field+".prompt", "Talimat gerekli")
		}
		if m.Kind != model.KindChat && m.Kind != model.KindDecision {
			p.add(field+".kind", "Tür seç")
		}
		written = written || m.Kind == model.KindChat
		m.Model = clean(m.Model)
	}
	if !written {
		p.add("jury", "En az bir LLM jüri üyesi gerekli; yazılı yorumlar yalnızca LLM'den gelir")
	}
	if len(members) > maxJurors {
		p.add("jury", fmt.Sprintf("En fazla %d jüri üyesi olabilir", maxJurors))
	}
	if auditor.Kind != model.KindChat && auditor.Kind != model.KindDecision {
		p.add("auditor.kind", "Tür seç")
	}
	if strings.TrimSpace(auditor.Prompt) == "" {
		p.add("auditor.prompt", "Talimat gerekli")
	}
	if auditor.AcceptLimit < 1 || auditor.AcceptLimit > 100 {
		p.add("auditor.accept_limit", "1 ile 100 arasında olmalı")
	}
	auditor.Model = clean(auditor.Model)
}

func (a *api) saveJury(w http.ResponseWriter, r *http.Request) error {
	in, err := read[model.Jury](r)
	if err != nil {
		return err
	}
	var p problems
	validateJury(&p, in.Members, &in.Auditor)
	if err := p.err(); err != nil {
		return err
	}
	return respond(w, in, a.q.SaveJury(r.Context(), store.SaveJuryParams{UserID: userOf(r), Jury: in}))
}

func (a *api) getSettings(w http.ResponseWriter, r *http.Request) error {
	s, err := a.q.GetUserSettings(r.Context(), userOf(r))
	return respond(w, map[string]any{"settings": s.Settings, "defaults": defaults.Settings()}, err)
}

const (
	maxTeamsLimit  = 8
	maxRoundsLimit = 20
)

func validateRounds(p *problems, prefix string, minRounds, maxRounds int) {
	if minRounds < 2 || minRounds > maxRoundsLimit {
		p.add(prefix+"min_rounds", fmt.Sprintf("2 ile %d arasında olmalı", maxRoundsLimit))
	}
	if maxRounds < minRounds || maxRounds > maxRoundsLimit {
		p.add(prefix+"max_rounds", fmt.Sprintf("En az tur sayısından küçük, %d'den büyük olamaz", maxRoundsLimit))
	}
}

func validThreshold(v float64, teams int) bool { return v > 100/float64(teams) && v <= 99 }

func (a *api) saveSettings(w http.ResponseWriter, r *http.Request) error {
	in, err := read[model.Settings](r)
	if err != nil {
		return err
	}
	var p problems
	validateRounds(&p, "", in.MinRounds, in.MaxRounds)
	if in.MaxTeams < 2 || in.MaxTeams > maxTeamsLimit {
		p.add("max_teams", fmt.Sprintf("2 ile %d arasında olmalı", maxTeamsLimit))
	}
	for n := 2; n <= maxTeamsLimit; n++ {
		if !validThreshold(in.Thresholds[n], n) {
			p.add(fmt.Sprintf("thresholds.%d", n), fmt.Sprintf("%%%d'den büyük, en fazla %%99 olmalı", 100/n))
		}
	}
	if in.Stagnation && (in.StagnationPoints <= 0 || in.StagnationPoints > 50) {
		p.add("stagnation_points", "0'dan büyük, en fazla 50 olmalı")
	}
	in.SuggestModel, in.SearchModel = clean(in.SuggestModel), clean(in.SearchModel)
	if err := p.err(); err != nil {
		return err
	}
	return respond(w, in, a.q.SaveSettings(r.Context(), store.SaveSettingsParams{UserID: userOf(r), Settings: in}))
}
