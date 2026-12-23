package httpapi

import (
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"golang.org/x/net/http/httpguts"

	"kolegyum/internal/mcp"
	"kolegyum/internal/model"
	"kolegyum/internal/store"
)

func (a *api) listMCP(w http.ResponseWriter, r *http.Request) error {
	list, err := a.q.ListMCPServers(r.Context(), userOf(r))
	return respond(w, list, err)
}

type mcpInput struct {
	Name     string  `json:"name"`
	URL      string  `json:"url"`
	Auth     string  `json:"auth"`
	Header   string  `json:"header"`
	ClientID string  `json:"client_id"`
	Secret   *string `json:"secret"` // token veya OAuth istemci parolası; null: kayıtlı olan korunur
}

// validate alanları düzeltir ve saklanacak gizli değeri belirler. saved yeni kayıtta nil'dir.
func (a *api) validateMCP(in *mcpInput, saved *store.McpServer) (sealed []byte, hint string, err error) {
	var p problems
	in.Name, in.URL = strings.TrimSpace(in.Name), strings.TrimSpace(in.URL)
	in.Header, in.ClientID = strings.TrimSpace(in.Header), strings.TrimSpace(in.ClientID)
	if in.Name == "" {
		p.add("name", "Ad gerekli")
	}
	if u, err := url.Parse(in.URL); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		p.add("url", "http:// veya https:// ile başlayan bir adres gir")
	}
	if in.Auth != mcp.AuthToken || in.Header == "" {
		in.Header = "Authorization"
	}
	if !httpguts.ValidHeaderFieldName(in.Header) {
		p.add("header", "Geçerli bir başlık adı gir")
	}
	if in.Auth != mcp.AuthOAuth {
		in.ClientID = ""
	}
	switch in.Auth {
	case mcp.AuthNone:
		return nil, "", p.err()
	case mcp.AuthToken, mcp.AuthOAuth:
	default:
		p.add("auth", "Yöntem seç")
		return nil, "", p.err()
	}
	if !a.Box.Ready() {
		p.add("auth", "Sunucuda ENCRYPTION_KEY tanımlı değil; giriş bilgisi kaydedilemez")
	}

	secret := ""
	if in.Secret != nil {
		secret = strings.TrimSpace(*in.Secret)
	}
	keep := in.Secret == nil && saved != nil && saved.Auth == in.Auth && len(saved.SecretEnc) > 0
	switch {
	case keep && (host(in.URL) != host(saved.URL) || in.Header != saved.Header):
		// Kayıtlı gizli değer başka bir sunucuya veya başka bir başlıkla gönderilmez.
		p.add("secret", "Adres veya başlık değiştiği için yeniden gir")
	case in.Auth == mcp.AuthToken && secret == "" && !keep:
		p.add("secret", "Token gerekli")
	case !httpguts.ValidHeaderFieldValue(secret):
		p.add("secret", "Geçersiz karakter içeriyor")
	case in.Auth == mcp.AuthOAuth && (secret != "" || keep) && in.ClientID == "":
		p.add("client_id", "Parola için istemci kimliği de gerekli")
	}
	if err := p.err(); err != nil {
		return nil, "", err
	}
	if keep {
		return saved.SecretEnc, saved.SecretHint, nil
	}
	return a.seal(secret)
}

func (a *api) mcpServer(r *http.Request) (store.McpServer, error) {
	return a.q.GetMCPServer(r.Context(), store.GetMCPServerParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
}

func (a *api) createMCP(w http.ResponseWriter, r *http.Request) error {
	in, err := read[mcpInput](r)
	if err != nil {
		return err
	}
	sealed, hint, err := a.validateMCP(&in, nil)
	if err != nil {
		return err
	}
	s, err := a.q.CreateMCPServer(r.Context(), store.CreateMCPServerParams{UserID: userOf(r), Name: in.Name, URL: in.URL, Auth: in.Auth, Header: in.Header,
		ClientID: in.ClientID, SecretEnc: sealed, SecretHint: hint})
	if err != nil {
		return err
	}
	s, err = a.MCP.Refresh(r.Context(), s)
	return respond(w, s, err)
}

func (a *api) updateMCP(w http.ResponseWriter, r *http.Request) error {
	in, err := read[mcpInput](r)
	if err != nil {
		return err
	}
	saved, err := a.mcpServer(r)
	if err != nil {
		return err
	}
	sealed, hint, err := a.validateMCP(&in, &saved)
	if err != nil {
		return err
	}
	grant, tools := saved.GrantEnc, saved.Tools
	if in.Auth != mcp.AuthOAuth || in.URL != saved.URL || in.ClientID != saved.ClientID || in.Secret != nil {
		grant = nil // izin yalnızca alındığı sunucu ve istemci için geçerlidir
	}
	if in.URL != saved.URL {
		tools = []model.MCPTool{} // başka bir sunucunun aynı adlı araçları kendiliğinden açılmaz
	}
	s, err := a.q.UpdateMCPServer(r.Context(), store.UpdateMCPServerParams{ID: saved.ID, UserID: saved.UserID, Name: in.Name, URL: in.URL, Auth: in.Auth, Header: in.Header,
		ClientID: in.ClientID, SecretEnc: sealed, SecretHint: hint, GrantEnc: grant, Tools: tools})
	if err != nil {
		return err
	}
	s, err = a.MCP.Refresh(r.Context(), s)
	return respond(w, s, err)
}

func (a *api) refreshMCP(w http.ResponseWriter, r *http.Request) error {
	s, err := a.mcpServer(r)
	if err != nil {
		return err
	}
	s, err = a.MCP.Refresh(r.Context(), s)
	return respond(w, s, err)
}

func (a *api) deleteMCP(w http.ResponseWriter, r *http.Request) error {
	n, err := a.q.DeleteMCPServer(r.Context(), store.DeleteMCPServerParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	return done(w, n, err)
}

func (a *api) saveMCPTools(w http.ResponseWriter, r *http.Request) error {
	in, err := read[struct{ Enabled []string }](r)
	if err != nil {
		return err
	}
	if in.Enabled == nil {
		in.Enabled = []string{}
	}
	s, err := a.q.EnableMCPTools(r.Context(), store.EnableMCPToolsParams{ID: chi.URLParam(r, "id"), UserID: userOf(r), Enabled: in.Enabled})
	return respond(w, s, err)
}

// loginMCP OAuth girişini başlatır; arayüz dönen adresi açar.
func (a *api) loginMCP(w http.ResponseWriter, r *http.Request) error {
	s, err := a.mcpServer(r)
	if err != nil {
		return err
	}
	if s.Auth != mcp.AuthOAuth {
		return conflict("Bu sunucu OAuth ile giriş kullanmıyor")
	}
	// Dönüş adresi uygulamanın tarayıcıdaki adresidir. Başka bir siteden gelen istekler
	// CrossOriginProtection'da elendiği için Origin başlığına güvenilir.
	origin, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || origin.Host == "" || origin.Scheme != "http" && origin.Scheme != "https" {
		return badRequest("Uygulamanın adresi anlaşılamadı")
	}
	address, err := a.MCP.Login(r.Context(), s, origin.Scheme+"://"+origin.Host+"/api/mcp/callback")
	if err != nil {
		if r.Context().Err() != nil {
			return r.Context().Err()
		}
		return &httpError{Status: http.StatusBadGateway, Message: "Giriş başlatılamadı: " + err.Error()}
	}
	if address == "" { // sunucu giriş istemedi
		if _, err := a.MCP.Refresh(r.Context(), s); err != nil {
			return err
		}
	}
	return respond(w, map[string]string{"url": address}, nil)
}

// mcpCallback giriş sayfasının tarayıcıyı geri gönderdiği adrestir.
func (a *api) mcpCallback(w http.ResponseWriter, r *http.Request) error {
	id, err := a.MCP.Callback(r.Context(), r.URL.Query())
	back := url.Values{}
	if err != nil {
		back.Set("hata", err.Error())
	} else {
		back.Set("baglandi", id)
		s, err := a.q.GetMCPServer(r.Context(), store.GetMCPServerParams{ID: id, UserID: userOf(r)})
		if err == nil {
			_, err = a.MCP.Refresh(r.Context(), s)
		}
		if err != nil {
			slog.Error("MCP araçları alınamadı", "server", id, "error", err)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, "/mcp?"+back.Encode(), http.StatusSeeOther)
	return nil
}

// mcpUsage sunucuyu kullanan agent'ları listeler; silme onayında gösterilir.
func (a *api) mcpUsage(w http.ResponseWriter, r *http.Request) error {
	id := chi.URLParam(r, "id")
	places, err := a.agentUsage(r, func(agent model.Agent) bool {
		return slices.ContainsFunc(agent.MCP, func(ref model.MCPRef) bool { return ref.ID == id })
	})
	return respond(w, places, err)
}

// agentUsage koşula uyan agent'ların bulunduğu şablonları ve süren münazaraları listeler.
func (a *api) agentUsage(r *http.Request, uses func(model.Agent) bool) ([]string, error) {
	places := []string{}
	templates, err := a.q.ListTeamTemplates(r.Context(), userOf(r))
	if err != nil {
		return nil, err
	}
	for _, t := range templates {
		for _, agent := range append([]model.Agent{t.Leader}, t.Agents...) {
			if uses(agent) {
				places = append(places, t.Name+": "+agent.Name)
			}
		}
	}
	running, err := a.q.ListRunningDebates(r.Context())
	if err != nil {
		return nil, err
	}
	for _, d := range running {
		if d.UserID == userOf(r) && slices.ContainsFunc(d.Setup.Teams, func(t model.TeamSetup) bool {
			return t.Leader != nil && uses(*t.Leader) || slices.ContainsFunc(t.Agents, uses)
		}) {
			places = append(places, "Süren münazara: "+d.Topic)
		}
	}
	return places, nil
}

func (a *api) getToolCall(w http.ResponseWriter, r *http.Request) error {
	c, err := a.q.GetToolCall(r.Context(), store.GetToolCallParams{DebateID: chi.URLParam(r, "id"), ID: chi.URLParam(r, "call"), UserID: userOf(r)})
	return respond(w, c, err)
}
