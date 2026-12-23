package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"kolegyum/internal/model"
	"kolegyum/internal/store"
)

type debateItem struct {
	store.ListDebatesRow
	Teams []store.DebateTeam `json:"teams"`
}

func (a *api) listDebates(w http.ResponseWriter, r *http.Request) error {
	list, err := a.q.ListDebates(r.Context(), userOf(r))
	if err != nil {
		return err
	}
	teams, err := a.q.ListTeamsOfUser(r.Context(), userOf(r))
	if err != nil {
		return err
	}
	byDebate := map[string][]store.DebateTeam{}
	for _, t := range teams {
		byDebate[t.DebateID] = append(byDebate[t.DebateID], t)
	}
	out := make([]debateItem, len(list))
	for i, d := range list {
		out[i] = debateItem{d, byDebate[d.ID]}
	}
	return respond(w, out, nil)
}

func (a *api) stats(w http.ResponseWriter, r *http.Request) error {
	s, err := a.q.DebateStats(r.Context(), userOf(r))
	if err != nil {
		return err
	}
	models, err := a.q.ModelWins(r.Context(), userOf(r))
	return respond(w, struct {
		store.DebateStatsRow
		Models []store.ModelWinsRow `json:"models"`
	}{s, models}, err)
}

func (a *api) suggest(w http.ResponseWriter, r *http.Request) error {
	in, err := read[struct {
		Topic   string          `json:"topic"`
		Context string          `json:"context"`
		Count   int             `json:"count"` // 0: sayıyı da model seçer
		Model   *model.ModelRef `json:"model"` // ayarlarda model seçilmemişse kullanılır
	}](r)
	if err != nil {
		return err
	}
	s, err := a.q.GetUserSettings(r.Context(), userOf(r))
	if err != nil {
		return err
	}
	var p problems
	if strings.TrimSpace(in.Topic) == "" {
		p.add("topic", "Önce konuyu yaz")
	}
	if in.Count != 0 && (in.Count < 2 || in.Count > s.Settings.MaxTeams) {
		p.add("teams", "Takım sayısı geçersiz")
	}
	if err := p.err(); err != nil {
		return err
	}
	ref := s.Settings.SuggestModel
	if ref.Empty() {
		ref = in.Model
	}
	if ref.Empty() {
		return conflict("Otomatik oluşturma için Ayarlar'dan bir model seç veya burada ortak modeli belirle")
	}
	templates, err := a.q.ListTeamTemplates(r.Context(), userOf(r))
	if err != nil {
		return err
	}
	if len(templates) == 0 {
		return conflict("Önce bir takım şablonu oluştur")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	out, err := a.Engine.Suggest(ctx, userOf(r), ref, in.Topic, in.Context, in.Count, s.Settings.MaxTeams, templates)
	if err != nil {
		return &httpError{Status: http.StatusBadGateway, Message: "Öneri alınamadı: " + err.Error()}
	}
	return respond(w, out, nil)
}

// trimSetup kurulumdan yalnızca kullanıcının girdiği alanları bırakır.
func trimSetup(in model.Setup) model.Setup {
	out := model.Setup{Topic: strings.TrimSpace(in.Topic), Context: strings.TrimSpace(in.Context), Model: clean(in.Model),
		Teams: []model.TeamSetup{}, Jury: []model.Juror{}, Auditor: in.Auditor, Rules: in.Rules}
	out.Auditor.Model = clean(in.Auditor.Model)
	for _, t := range in.Teams {
		out.Teams = append(out.Teams, model.TeamSetup{Name: strings.TrimSpace(t.Name), Side: strings.TrimSpace(t.Side), TemplateID: t.TemplateID, Model: clean(t.Model)})
	}
	for _, j := range in.Jury {
		j.Model = clean(j.Model)
		out.Jury = append(out.Jury, j)
	}
	return out
}

func (a *api) createDebate(w http.ResponseWriter, r *http.Request) error {
	in, err := read[model.Setup](r)
	if err != nil {
		return err
	}
	setup, err := a.prepare(r.Context(), userOf(r), in)
	if err != nil {
		return err
	}
	var d store.Debate
	err = pgx.BeginFunc(r.Context(), a.Pool, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		var err error
		if d, err = q.CreateDebate(r.Context(), store.CreateDebateParams{UserID: userOf(r), Topic: setup.Topic, Setup: setup, Threshold: setup.Rules.Threshold}); err != nil {
			return err
		}
		for i, t := range setup.Teams {
			if err := q.CreateDebateTeam(r.Context(), store.CreateDebateTeamParams{DebateID: d.ID, Idx: int32(i), Name: t.Name, Side: t.Side}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	a.Engine.Wake()
	return respond(w, map[string]string{"id": d.ID}, nil)
}

// prepare kurulumu doğrular ve münazaranın bağımsız kopyasını hazırlar: şablonlar, prompt'lar
// ve her rolün kullanacağı model bu anda sabitlenir.
func (a *api) prepare(ctx context.Context, user string, in model.Setup) (model.Setup, error) {
	setup := trimSetup(in)
	us, err := a.q.GetUserSettings(ctx, user)
	if err != nil {
		return setup, err
	}
	settings := us.Settings
	models, err := a.q.ListModels(ctx, user)
	if err != nil {
		return setup, err
	}
	templates, err := a.q.ListTeamTemplates(ctx, user)
	if err != nil {
		return setup, err
	}
	servers, err := a.q.ListMCPServers(ctx, user)
	if err != nil {
		return setup, err
	}
	var p problems

	find := func(field, kind string, ref *model.ModelRef) *model.ModelRef {
		if ref.Empty() {
			p.add(field, "Model seç")
			return nil
		}
		for _, m := range models {
			if m.ProviderID == ref.ProviderID && m.ModelID == ref.ModelID {
				if m.Kind != kind {
					p.add(field, "Bu rol için uygun türde bir model seç")
				}
				return &model.ModelRef{ProviderID: m.ProviderID, ModelID: m.ModelID, ProviderName: m.ProviderName}
			}
		}
		p.add(field, "Seçili model artık yok: "+ref.ModelID)
		return nil
	}

	if setup.Topic == "" {
		p.add("topic", "Konu gerekli")
	} else if len([]rune(setup.Topic)) > 500 {
		p.add("topic", "En fazla 500 karakter olabilir; ayrıntıları bağlama yaz")
	}
	if len([]rune(setup.Context)) > 50_000 {
		p.add("context", "En fazla 50.000 karakter olabilir")
	}

	n := len(setup.Teams)
	if n < 2 || n > settings.MaxTeams {
		p.add("teams", fmt.Sprintf("2 ile %d arasında takım gerekli", settings.MaxTeams))
	}
	names := map[string]bool{}
	for i := range setup.Teams {
		t, field := &setup.Teams[i], fmt.Sprintf("teams.%d", i)
		switch {
		case t.Name == "":
			p.add(field+".name", "Takım adı gerekli")
		case names[strings.ToLower(t.Name)]:
			p.add(field+".name", "Bu ad başka bir takımda kullanılıyor")
		}
		names[strings.ToLower(t.Name)] = true
		if t.Side == "" {
			p.add(field+".side", "Savunulacak görüşü yaz")
		}
		var tpl *store.TeamTemplate
		for j := range templates {
			if templates[j].ID == t.TemplateID {
				tpl = &templates[j]
			}
		}
		if tpl == nil {
			p.add(field+".template_id", "Takım şablonu seç")
			continue
		}
		t.TemplateName = tpl.Name
		resolve := func(agent model.Agent) model.Agent {
			for _, ref := range []*model.ModelRef{agent.Model, t.Model, setup.Model, tpl.Model} {
				if !ref.Empty() {
					agent.Model = ref
					break
				}
			}
			before := len(p)
			agent.Model = find(field+".model", model.KindChat, agent.Model)
			if len(p) > before && before > 0 && p[before-1].Field == p[before].Field {
				p = p[:before] // aynı takım için aynı uyarı bir kez yazılır
			}
			// Sonradan silinen sunucular kopyaya alınmaz.
			var chosen []model.MCPRef
			for _, s := range servers {
				if slices.ContainsFunc(agent.MCP, func(ref model.MCPRef) bool { return ref.ID == s.ID }) {
					chosen = append(chosen, model.MCPRef{ID: s.ID, Name: s.Name})
				}
			}
			agent.MCP = chosen
			return agent
		}
		leader := resolve(tpl.Leader)
		t.Leader = &leader
		t.Agents = []model.Agent{}
		for _, agent := range tpl.Agents {
			t.Agents = append(t.Agents, resolve(agent))
		}
	}

	validateJury(&p, setup.Jury, &setup.Auditor)
	for i := range setup.Jury {
		setup.Jury[i].Model = find(fmt.Sprintf("jury.%d.model", i), setup.Jury[i].Kind, setup.Jury[i].Model)
	}
	setup.Auditor.Model = find("auditor.model", setup.Auditor.Kind, setup.Auditor.Model)

	rules := &setup.Rules
	validateRounds(&p, "rules.", rules.MinRounds, rules.MaxRounds)
	rules.Thresholds = settings.Thresholds
	rules.Stagnation, rules.StagnationPoints = settings.Stagnation, settings.StagnationPoints
	if n >= 2 {
		if !rules.ThresholdCustom {
			rules.Threshold = settings.Thresholds[n]
		} else if !validThreshold(rules.Threshold, n) {
			p.add("rules.threshold", fmt.Sprintf("%%%d'den büyük, en fazla %%99 olmalı", 100/n))
		}
	}
	setup.SearchModel = nil
	if !settings.SearchModel.Empty() {
		setup.SearchModel = find("search_model", model.KindChat, settings.SearchModel)
	}
	return setup, p.err()
}

func (a *api) getDebate(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	d, err := a.q.GetDebate(ctx, store.GetDebateParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	if err != nil {
		return err
	}
	teams, e1 := a.q.ListTeams(ctx, d.ID)
	rounds, e2 := a.q.ListRounds(ctx, d.ID)
	runs, e3 := a.q.ListRunSummaries(ctx, d.ID)
	checks, e4 := a.q.ListChecks(ctx, d.ID)
	evaluations, e5 := a.q.ListEvaluations(ctx, d.ID)
	comments, e6 := a.q.ListComments(ctx, d.ID)
	return respond(w, struct {
		store.Debate
		Teams       []store.DebateTeam          `json:"teams"`
		Rounds      []store.Round               `json:"rounds"`
		Runs        []store.ListRunSummariesRow `json:"runs"`
		Checks      []store.SourceCheck         `json:"checks"`
		Evaluations []store.Evaluation          `json:"evaluations"`
		Comments    []store.Comment             `json:"comments"`
	}{d, teams, rounds, runs, checks, evaluations, comments}, errors.Join(e1, e2, e3, e4, e5, e6))
}

func (a *api) getReport(w http.ResponseWriter, r *http.Request) error {
	run, err := a.q.GetRunByID(r.Context(), store.GetRunByIDParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	if err != nil {
		return err
	}
	if run.Kind == "presentation" {
		// Liderin plan öncesi hazırlığı ayrı bir rapor değildir; sunumda gösterilir.
		plan, err := a.q.GetRun(r.Context(), store.GetRunParams{DebateID: run.DebateID, Round: run.Round, TeamIdx: run.TeamIdx, Kind: "plan"})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		run.Searches = append(slices.Clone(plan.Searches), run.Searches...)
		for _, s := range plan.Sources {
			i := slices.IndexFunc(run.Sources, func(o model.Source) bool { return o.URL == s.URL })
			if i < 0 {
				run.Sources = append(run.Sources, s)
			} else if s.Read {
				run.Sources[i].Read = true
			}
		}
	}
	calls, err := a.q.ListToolCalls(r.Context(), run.ID)
	return respond(w, struct {
		store.AgentRun
		ToolCalls []store.ToolCall `json:"tool_calls"`
	}{run, calls}, err)
}

func (a *api) deleteDebate(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	n, err := a.q.DeleteDebate(r.Context(), store.DeleteDebateParams{ID: id, UserID: userOf(r)})
	a.Engine.Cancel(id)
	a.Hub.Notify(id)
	return done(w, n, err)
}

// stateChange durum koşulu tutmayan istekte "bulunamadı" yerine nedenini döndürür.
func (a *api) stateChange(w http.ResponseWriter, r *http.Request, rows int64, err error, message string) error {
	id := chi.URLParam(r, "id")
	if err == nil && rows == 0 {
		if _, err := a.q.GetDebate(r.Context(), store.GetDebateParams{ID: id, UserID: userOf(r)}); err != nil {
			return err
		}
		return conflict(message)
	}
	a.Hub.Notify(id)
	return done(w, rows, err)
}

func (a *api) stopDebate(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	n, err := a.q.StopDebate(r.Context(), store.StopDebateParams{ID: id, UserID: userOf(r)})
	if n > 0 {
		a.Engine.Cancel(id)
	}
	return a.stateChange(w, r, n, err, "Münazara zaten bitmiş")
}

func (a *api) stopAtRoundEnd(on bool) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		n, err := a.q.SetStopRequested(r.Context(), store.SetStopRequestedParams{ID: chi.URLParam(r, "id"), UserID: userOf(r), StopRequested: on})
		return a.stateChange(w, r, n, err, "Bu turun kararı veriliyor; istek artık değiştirilemez")
	}
}

func (a *api) retryDebate(w http.ResponseWriter, r *http.Request) error {
	n, err := a.q.RetryDebate(r.Context(), store.RetryDebateParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	a.Engine.Wake()
	return a.stateChange(w, r, n, err, "Yalnızca hata veren münazara yeniden denenebilir")
}

// ---- Yorumlar

func commentBody(r *http.Request) (string, error) {
	in, err := read[struct {
		Body string `json:"body"`
	}](r)
	if err != nil {
		return "", err
	}
	body := strings.TrimSpace(in.Body)
	if n := len([]rune(body)); n == 0 || n > 4000 {
		return "", badRequest("Yorum 1 ile 4000 karakter arasında olmalı")
	}
	return body, nil
}

func (a *api) addComment(w http.ResponseWriter, r *http.Request) error {
	body, err := commentBody(r)
	if err != nil {
		return err
	}
	c, err := a.q.AddComment(r.Context(), store.AddCommentParams{Body: body, DebateID: chi.URLParam(r, "id"), UserID: userOf(r)})
	if errors.Is(err, pgx.ErrNoRows) {
		return conflict("Sonraki tur olmayacağı için yorum gönderilemez")
	}
	a.Hub.Notify(chi.URLParam(r, "id"))
	return respond(w, c, err)
}

func (a *api) updateComment(w http.ResponseWriter, r *http.Request) error {
	body, err := commentBody(r)
	if err != nil {
		return err
	}
	c, err := a.q.UpdateComment(r.Context(), store.UpdateCommentParams{Body: body, ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	if errors.Is(err, pgx.ErrNoRows) {
		return conflict("Yorum takımlara iletildiği için artık değiştirilemez")
	}
	return respond(w, c, err)
}

func (a *api) deleteComment(w http.ResponseWriter, r *http.Request) error {
	n, err := a.q.DeleteComment(r.Context(), store.DeleteCommentParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	if err == nil && n == 0 {
		return conflict("Yorum takımlara iletildiği için artık silinemez")
	}
	return done(w, n, err)
}

// ---- Canlı akış

// events münazara değiştikçe "changed" gönderir. İstemci güncel durumu kendisi yeniden okur.
func (a *api) events(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	if _, err := a.q.GetDebate(r.Context(), store.GetDebateParams{ID: id, UserID: userOf(r)}); err != nil {
		return err
	}
	changed, unsubscribe := a.Hub.Subscribe(id)
	defer unsubscribe()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	stream := http.NewResponseController(w)
	send := func(text string) bool {
		_, err := fmt.Fprint(w, text)
		return err == nil && stream.Flush() == nil
	}
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()

	ok := send("retry: 2000\ndata: changed\n\n")
	for ok {
		select {
		case <-r.Context().Done():
			return nil
		case <-a.Closing:
			return nil
		case <-heartbeat.C:
			ok = send(": bağlantı açık\n\n")
		case <-changed:
			ok = send("data: changed\n\n")
			// Arka arkaya gelen değişiklikler tek bildirimde toplanır.
			select {
			case <-r.Context().Done():
			case <-time.After(400 * time.Millisecond):
			}
		}
	}
	return nil
}
