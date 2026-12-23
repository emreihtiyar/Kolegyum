package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"kolegyum/internal/llm"
	"kolegyum/internal/model"
	"kolegyum/internal/secret"
	"kolegyum/internal/store"
)

func (a *api) meta(w http.ResponseWriter, _ *http.Request) error {
	return respond(w, map[string]any{"encryption_ready": a.Box.Ready()}, nil)
}

func (a *api) listProviders(w http.ResponseWriter, r *http.Request) error {
	list, err := a.q.ListProviders(r.Context(), userOf(r))
	return respond(w, list, err)
}

type providerInput struct {
	ID      string  `json:"id"` // yalnızca testte: kayıtlı token'ı kullanmak için
	Name    string  `json:"name"`
	BaseURL string  `json:"base_url"`
	Kind    string  `json:"kind"`
	Token   *string `json:"token"` // null: kayıtlı token korunur; "": token silinir
}

func (in *providerInput) validate(needName bool) error {
	var p problems
	in.Name = strings.TrimSpace(in.Name)
	in.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	// Dokümanlardan kopyalanan tam uç adresi de kabul edilir.
	for _, path := range []string{"/chat/completions", "/systemone", "/decisions", "/models"} {
		if base, ok := strings.CutSuffix(in.BaseURL, path); ok {
			in.BaseURL = strings.TrimRight(base, "/")
			break
		}
	}
	if in.Token != nil {
		t := strings.TrimSpace(*in.Token)
		in.Token = &t
	}
	if needName && in.Name == "" {
		p.add("name", "Ad gerekli")
	}
	u, err := url.Parse(in.BaseURL)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" {
		p.add("base_url", "http:// veya https:// ile başlayan bir adres gir")
	}
	if in.Kind != model.KindChat && in.Kind != model.KindDecision && in.Kind != model.KindBoth {
		p.add("kind", "Tür seç")
	}
	return p.err()
}

func host(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + strings.ToLower(u.Host)
}

// token girilen veya kayıtlı token'ı döndürür. Kayıtlı token başka bir sunucuya gönderilmez;
// adres değiştiyse yeniden girilmesi gerekir.
func (a *api) token(in providerInput, saved *store.Provider) (string, error) {
	if in.Token != nil {
		return *in.Token, nil
	}
	if saved == nil || len(saved.TokenEnc) == 0 {
		return "", nil
	}
	if host(in.BaseURL) != host(saved.BaseURL) {
		var p problems
		p.add("token", "Adres değiştiği için token'ı yeniden gir")
		return "", p.err()
	}
	token, err := a.Box.Open(saved.TokenEnc)
	if err != nil {
		var p problems
		p.add("token", err.Error())
		return "", p.err()
	}
	return token, nil
}

func (a *api) seal(token string) (sealed []byte, hint string, err error) {
	if token == "" {
		return nil, "", nil
	}
	sealed, err = a.Box.Seal(token)
	if errors.Is(err, secret.ErrNoKey) {
		var p problems
		p.add("token", err.Error())
		return nil, "", p.err()
	}
	if r := []rune(token); len(r) >= 12 {
		hint = string(r[len(r)-4:])
	}
	return sealed, "••••" + hint, err
}

func (a *api) createProvider(w http.ResponseWriter, r *http.Request) error {
	in, err := read[providerInput](r)
	if err != nil {
		return err
	}
	if err := in.validate(true); err != nil {
		return err
	}
	token, err := a.token(in, nil)
	if err != nil {
		return err
	}
	sealed, hint, err := a.seal(token)
	if err != nil {
		return err
	}
	p, err := a.q.CreateProvider(r.Context(), store.CreateProviderParams{UserID: userOf(r), Name: in.Name, BaseURL: in.BaseURL, Kind: in.Kind, TokenEnc: sealed, TokenHint: hint})
	if err != nil {
		return err
	}
	return a.fetchModels(w, r, p, token)
}

func (a *api) updateProvider(w http.ResponseWriter, r *http.Request) error {
	in, err := read[providerInput](r)
	if err != nil {
		return err
	}
	if err := in.validate(true); err != nil {
		return err
	}
	saved, err := a.q.GetProvider(r.Context(), store.GetProviderParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	if err != nil {
		return err
	}
	token, err := a.token(in, &saved)
	if err != nil {
		return err
	}
	sealed, hint := saved.TokenEnc, saved.TokenHint
	if in.Token != nil {
		if sealed, hint, err = a.seal(token); err != nil {
			return err
		}
	}
	p, err := a.q.UpdateProvider(r.Context(), store.UpdateProviderParams{ID: saved.ID, UserID: saved.UserID, Name: in.Name, BaseURL: in.BaseURL, Kind: in.Kind, TokenEnc: sealed, TokenHint: hint})
	if err != nil {
		return err
	}
	return a.fetchModels(w, r, p, token)
}

func (a *api) refreshProvider(w http.ResponseWriter, r *http.Request) error {
	p, err := a.q.GetProvider(r.Context(), store.GetProviderParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	if err != nil {
		return err
	}
	token, err := a.Box.Open(p.TokenEnc)
	if err != nil {
		return conflict(err.Error())
	}
	return a.fetchModels(w, r, p, token)
}

// fetchModels modelleri çekip kaydeder ve sağlayıcının güncel hâlini döndürür. Sağlayıcıya
// ulaşılamaması isteği başarısız yapmaz; durum olarak kaydedilir ve eski liste korunur.
func (a *api) fetchModels(w http.ResponseWriter, r *http.Request, p store.Provider, token string) error {
	models, listErr := llm.ListModels(r.Context(), llm.Endpoint{BaseURL: p.BaseURL, Token: token}, p.Kind)
	if r.Context().Err() != nil {
		return r.Context().Err()
	}
	status, message := llm.Diagnose(listErr)
	err := pgx.BeginFunc(r.Context(), a.Pool, func(tx pgx.Tx) error {
		q := a.q.WithTx(tx)
		if err := q.SetProviderStatus(r.Context(), store.SetProviderStatusParams{ID: p.ID, Status: status, StatusMessage: message}); err != nil || listErr != nil {
			return err
		}
		if err := q.DeleteFetchedModels(r.Context(), p.ID); err != nil {
			return err
		}
		for _, m := range models {
			if err := q.UpsertModel(r.Context(), store.UpsertModelParams{ProviderID: p.ID, ModelID: m.ID, Name: m.Name, Kind: m.Kind, ContextLength: m.Context,
				PriceIn: m.PriceIn, PriceOut: m.PriceOut, SupportsTools: m.Tools, SupportsStructured: m.Structured}); err != nil {
				return err
			}
		}
		return q.MarkModelsRefreshed(r.Context(), p.ID)
	})
	if err != nil {
		return err
	}
	list, err := a.q.ListProviders(r.Context(), userOf(r))
	if err != nil {
		return err
	}
	for _, item := range list {
		if item.ID == p.ID {
			return respond(w, item, nil)
		}
	}
	return notFound
}

func (a *api) testProvider(w http.ResponseWriter, r *http.Request) error {
	in, err := read[providerInput](r)
	if err != nil {
		return err
	}
	if err := in.validate(false); err != nil {
		return err
	}
	var saved *store.Provider
	if in.ID != "" {
		p, err := a.q.GetProvider(r.Context(), store.GetProviderParams{ID: in.ID, UserID: userOf(r)})
		if err != nil {
			return err
		}
		saved = &p
	}
	token, err := a.token(in, saved)
	if err != nil {
		return err
	}
	models, err := llm.ListModels(r.Context(), llm.Endpoint{BaseURL: in.BaseURL, Token: token}, in.Kind)
	status, message := llm.Diagnose(err)
	return respond(w, map[string]any{"status": status, "message": message, "model_count": len(models)}, nil)
}

func (a *api) deleteProvider(w http.ResponseWriter, r *http.Request) error {
	n, err := a.q.DeleteProvider(r.Context(), store.DeleteProviderParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	return done(w, n, err)
}

// providerUsage sağlayıcının nerelerde seçili olduğunu listeler; silme onayında gösterilir.
func (a *api) providerUsage(w http.ResponseWriter, r *http.Request) error {
	places, err := a.usage(r.Context(), userOf(r), chi.URLParam(r, "id"))
	return respond(w, places, err)
}

func (a *api) usage(ctx context.Context, user, provider string) ([]string, error) {
	used := func(refs ...*model.ModelRef) bool {
		for _, ref := range refs {
			if !ref.Empty() && ref.ProviderID == provider {
				return true
			}
		}
		return false
	}
	places := []string{}
	templates, err := a.q.ListTeamTemplates(ctx, user)
	if err != nil {
		return nil, err
	}
	for _, t := range templates {
		refs := []*model.ModelRef{t.Model, t.Leader.Model}
		for _, agent := range t.Agents {
			refs = append(refs, agent.Model)
		}
		if used(refs...) {
			places = append(places, "Takım şablonu: "+t.Name)
		}
	}
	saved, err := a.q.ListDebateTemplates(ctx, user)
	if err != nil {
		return nil, err
	}
	for _, t := range saved {
		if used(setupRefs(t.Setup)...) {
			places = append(places, "Münazara şablonu: "+t.Name)
		}
	}
	s, err := a.q.GetUserSettings(ctx, user)
	if err != nil {
		return nil, err
	}
	for _, j := range s.Jury.Members {
		if used(j.Model) {
			places = append(places, "Jüri üyesi: "+j.Name)
		}
	}
	if used(s.Jury.Auditor.Model) {
		places = append(places, "Denetçi")
	}
	if used(s.Settings.SuggestModel) {
		places = append(places, "Ayarlar: otomatik oluşturma modeli")
	}
	if used(s.Settings.SearchModel) {
		places = append(places, "Ayarlar: web araması modeli")
	}
	running, err := a.q.ListRunningDebates(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range running {
		if d.UserID == user && used(setupRefs(d.Setup)...) {
			places = append(places, "Süren münazara: "+d.Topic)
		}
	}
	return places, nil
}

func setupRefs(s model.Setup) []*model.ModelRef {
	refs := []*model.ModelRef{s.Model, s.Auditor.Model, s.SearchModel}
	for _, j := range s.Jury {
		refs = append(refs, j.Model)
	}
	for _, t := range s.Teams {
		refs = append(refs, t.Model)
		if t.Leader != nil {
			refs = append(refs, t.Leader.Model)
		}
		for _, agent := range t.Agents {
			refs = append(refs, agent.Model)
		}
	}
	return refs
}

func (a *api) listModels(w http.ResponseWriter, r *http.Request) error {
	list, err := a.q.ListModels(r.Context(), userOf(r))
	return respond(w, list, err)
}

func (a *api) addModel(w http.ResponseWriter, r *http.Request) error {
	in, err := read[struct {
		ModelID string `json:"model_id"`
		Kind    string `json:"kind"`
	}](r)
	if err != nil {
		return err
	}
	var p problems
	if in.ModelID = strings.TrimSpace(in.ModelID); in.ModelID == "" {
		p.add("model_id", "Model adını gir")
	}
	if in.Kind != model.KindChat && in.Kind != model.KindDecision {
		p.add("kind", "Tür seç")
	}
	if err := p.err(); err != nil {
		return err
	}
	provider, err := a.q.GetProvider(r.Context(), store.GetProviderParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	if err != nil {
		return err
	}
	if _, err := a.q.GetModel(r.Context(), store.GetModelParams{ProviderID: provider.ID, ModelID: in.ModelID, UserID: userOf(r)}); err == nil {
		return conflict("Bu model zaten listede")
	}
	err = a.q.UpsertModel(r.Context(), store.UpsertModelParams{ProviderID: provider.ID, ModelID: in.ModelID, Name: in.ModelID, Kind: in.Kind, Manual: true})
	return done(w, 1, err)
}

func (a *api) deleteModel(w http.ResponseWriter, r *http.Request) error {
	n, err := a.q.DeleteManualModel(r.Context(), store.DeleteManualModelParams{UserID: userOf(r), ProviderID: chi.URLParam(r, "id"), ModelID: r.URL.Query().Get("model_id")})
	return done(w, n, err)
}
