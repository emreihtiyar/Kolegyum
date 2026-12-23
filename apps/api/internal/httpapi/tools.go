package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"golang.org/x/net/http/httpguts"

	"kolegyum/internal/model"
	"kolegyum/internal/store"
	"kolegyum/internal/tools"
)

// toolItem aracın tanımını kullanıcının ayarlarıyla birlikte verir.
type toolItem struct {
	tools.Spec
	Ready         bool              `json:"ready"` // agent'lar şu an kullanabilir
	Values        map[string]string `json:"values"`
	SecretHint    string            `json:"secret_hint"`
	Status        string            `json:"status"`
	StatusMessage string            `json:"status_message"`
}

func (a *api) toolItems(ctx context.Context, user string) ([]toolItem, error) {
	saved, err := a.q.ListToolSettings(ctx, user)
	if err != nil {
		return nil, err
	}
	us, err := a.q.GetUserSettings(ctx, user)
	if err != nil {
		return nil, err
	}
	out := []toolItem{}
	for _, t := range a.Tools {
		spec := t.Spec()
		if spec.Options == nil {
			spec.Options = []tools.Option{}
		}
		s := store.ToolSetting{Status: tools.StatusUnknown}
		if i := slices.IndexFunc(saved, func(s store.ToolSetting) bool { return s.Tool == spec.ID }); i >= 0 {
			s = saved[i]
		}
		ready := (spec.Key == nil || len(s.SecretEnc) > 0 && s.Status != tools.StatusBadKey && s.Status != tools.StatusNoCredit) &&
			(!spec.SearchModel || !us.Settings.SearchModel.Empty())
		out = append(out, toolItem{Spec: spec, Ready: ready, Values: spec.Values(s.Options), SecretHint: s.SecretHint, Status: s.Status, StatusMessage: s.StatusMessage})
	}
	return out, nil
}

func (a *api) listTools(w http.ResponseWriter, r *http.Request) error {
	list, err := a.toolItems(r.Context(), userOf(r))
	return respond(w, list, err)
}

// tool adresteki aracı ve kayıtlı ayarını döndürür; ayar yoksa boştur.
func (a *api) tool(r *http.Request) (tools.Tool, store.ToolSetting, error) {
	t, ok := a.Tools.Get(chi.URLParam(r, "id"))
	if !ok {
		return nil, store.ToolSetting{}, notFound
	}
	s, err := a.q.GetToolSettings(r.Context(), store.GetToolSettingsParams{UserID: userOf(r), Tool: t.Spec().ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return t, store.ToolSetting{Status: tools.StatusUnknown}, nil
	}
	return t, s, err
}

func (a *api) respondTool(w http.ResponseWriter, r *http.Request, id string) error {
	list, err := a.toolItems(r.Context(), userOf(r))
	if err != nil {
		return err
	}
	for _, item := range list {
		if item.ID == id {
			return respond(w, item, nil)
		}
	}
	return notFound
}

func (a *api) saveTool(w http.ResponseWriter, r *http.Request) error {
	in, err := read[struct {
		Secret *string           `json:"secret"` // null: kayıtlı anahtar korunur
		Values map[string]string `json:"values"`
	}](r)
	if err != nil {
		return err
	}
	t, saved, err := a.tool(r)
	if err != nil {
		return err
	}
	spec := t.Spec()
	if spec.Key == nil && len(spec.Options) == 0 {
		return conflict("Bu aracın ayarı yok")
	}
	var p problems
	for _, o := range spec.Options {
		if v, ok := in.Values[o.ID]; ok && !o.Has(v) {
			p.add("values."+o.ID, "Listeden seç")
		}
	}
	secret := ""
	if in.Secret != nil {
		secret = strings.TrimSpace(*in.Secret)
	}
	if spec.Key != nil && (in.Secret != nil || len(saved.SecretEnc) == 0) {
		switch {
		case !a.Box.Ready():
			p.add("secret", "Sunucuda ENCRYPTION_KEY tanımlı değil; anahtar kaydedilemez")
		case secret == "":
			p.add("secret", "Anahtar gerekli")
		case !httpguts.ValidHeaderFieldValue(secret):
			p.add("secret", "Geçersiz karakter içeriyor")
		}
	}
	if err := p.err(); err != nil {
		return err
	}
	next := store.SaveToolSettingsParams{UserID: userOf(r), Tool: spec.ID, Options: spec.Values(in.Values),
		SecretEnc: saved.SecretEnc, SecretHint: saved.SecretHint, Status: saved.Status, StatusMessage: saved.StatusMessage}
	if spec.Key != nil && in.Secret != nil {
		if next.SecretEnc, next.SecretHint, err = a.seal(secret); err != nil {
			return err
		}
		next.Status, next.StatusMessage = tools.StatusUnknown, ""
	}
	if err := a.q.SaveToolSettings(r.Context(), next); err != nil {
		return err
	}
	return a.respondTool(w, r, spec.ID)
}

// testTool aracı kayıtlı ayarlarla bir kez gerçekten çalıştırır; servisin ücretine tabidir.
func (a *api) testTool(w http.ResponseWriter, r *http.Request) error {
	t, saved, err := a.tool(r)
	if err != nil {
		return err
	}
	spec := t.Spec()
	if spec.Key == nil {
		return conflict("Bu araç denenemez")
	}
	secret, err := a.Box.Open(saved.SecretEnc)
	if err != nil {
		return conflict(err.Error())
	}
	if secret == "" {
		return conflict("Önce anahtarı kaydet")
	}
	_, err = t.Run(r.Context(), tools.Env{Secret: secret, Options: spec.Values(saved.Options)}, map[string]any{spec.Subject: spec.Sample})
	if r.Context().Err() != nil {
		return r.Context().Err()
	}
	status, message := tools.StatusOK, ""
	if err != nil {
		status, message = tools.StatusError, err.Error()
		if e := (*tools.Error)(nil); errors.As(err, &e) {
			status = e.Status
		}
	}
	err = a.q.SetToolStatus(r.Context(), store.SetToolStatusParams{UserID: userOf(r), Tool: spec.ID, Status: status, StatusMessage: message, SecretEnc: saved.SecretEnc})
	if err != nil {
		return err
	}
	return a.respondTool(w, r, spec.ID)
}

// resetTool aracın anahtarını ve ayarlarını siler.
func (a *api) resetTool(w http.ResponseWriter, r *http.Request) error {
	n, err := a.q.DeleteToolSettings(r.Context(), store.DeleteToolSettingsParams{UserID: userOf(r), Tool: chi.URLParam(r, "id")})
	return done(w, n, err)
}

func (a *api) toolUsage(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	places, err := a.agentUsage(r, func(agent model.Agent) bool { return slices.Contains(agent.Tools, id) })
	return respond(w, places, err)
}
