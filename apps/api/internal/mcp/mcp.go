// Package mcp uzak MCP sunucularına bağlanır: araçlarını listeler, çağırır ve girişlerini yönetir.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"kolegyum/internal/model"
	"kolegyum/internal/secret"
	"kolegyum/internal/store"
)

// Sunucunun kimlik doğrulama yöntemleri.
const (
	AuthNone  = "none"
	AuthToken = "token"
	AuthOAuth = "oauth"
)

const (
	connectTimeout = 30 * time.Second
	callTimeout    = 90 * time.Second
	maxTools       = 200
)

// ErrLogin sunucuya (yeniden) giriş yapılması gerektiğini bildirir.
var ErrLogin = errors.New("sunucuya giriş yapılması gerekiyor")

type Manager struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	box     secret.Box
	guarded *http.Client // giriş sunucusu adresleri uzak sunucudan geldiği için iç ağa kapalı istemci

	mu     sync.Mutex
	logins map[string]*login // state -> dönüşü beklenen giriş
}

func New(pool *pgxpool.Pool, box secret.Box, guarded *http.Client) *Manager {
	return &Manager{pool: pool, q: store.New(pool), box: box, guarded: guarded, logins: map[string]*login{}}
}

// Session bir sunucuyla açık bağlantıdır.
type Session struct {
	cs   *sdk.ClientSession
	auth *authorizer
}

// Open kayıtlı bir sunucuya bağlanır. Önce güncel taşıma biçimi (Streamable HTTP), sunucu
// tanımazsa eskisi (SSE) denenir.
func (m *Manager) Open(ctx context.Context, s store.McpServer) (*Session, error) {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	auth := &authorizer{m: m, server: s}
	if s.Auth == AuthToken {
		token, err := m.box.Open(s.SecretEnc)
		if err != nil {
			return nil, err
		}
		auth.header, auth.value = s.Header, token
		if strings.EqualFold(s.Header, "Authorization") && !strings.Contains(token, " ") {
			auth.value = "Bearer " + token
		}
	}
	client := &http.Client{Transport: auth}
	cs, err := newClient().Connect(ctx, &sdk.StreamableClientTransport{Endpoint: s.URL, HTTPClient: client, DisableStandaloneSSE: true}, nil)
	if err != nil {
		switch auth.status.Load() {
		case http.StatusBadRequest, http.StatusNotFound, http.StatusMethodNotAllowed:
			status := auth.status.Load()
			old, oldErr := newClient().Connect(ctx, &sdk.SSEClientTransport{Endpoint: s.URL, HTTPClient: client}, nil)
			if oldErr == nil {
				return &Session{old, auth}, nil
			}
			auth.status.Store(status)
		}
		return nil, auth.explain(err)
	}
	return &Session{cs, auth}, nil
}

func newClient() *sdk.Client {
	return sdk.NewClient(&sdk.Implementation{Name: "Kolegyum", Version: "1.0.0"}, nil)
}

// Close beklemeden kapatır; yanıt vermeyen sunucu çağıranı tutmaz.
func (s *Session) Close() { go func() { _ = s.cs.Close() }() }

func (s *Session) tools(ctx context.Context) ([]model.MCPTool, error) {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	out := []model.MCPTool{}
	for t, err := range s.cs.Tools(ctx, nil) {
		if err != nil {
			return nil, s.auth.explain(err)
		}
		tool := model.MCPTool{Name: t.Name, Title: t.Title, Description: t.Description, Schema: t.InputSchema}
		if a := t.Annotations; a != nil {
			tool.ReadOnly = a.ReadOnlyHint
			if tool.Title == "" {
				tool.Title = a.Title
			}
		}
		if out = append(out, tool); len(out) == maxTools {
			break
		}
	}
	return out, nil
}

// Call aracı çalıştırır ve sonucunu metin olarak döndürür. failed, aracın kendi bildirdiği hatadır.
func (s *Session) Call(ctx context.Context, tool string, args map[string]any) (text string, failed bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	res, err := s.cs.CallTool(ctx, &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return "", true, s.auth.explain(err)
	}
	return resultText(res), res.IsError, nil
}

func resultText(res *sdk.CallToolResult) string {
	var out []string
	for _, c := range res.Content {
		switch c := c.(type) {
		case *sdk.TextContent:
			out = append(out, c.Text)
		case *sdk.ResourceLink:
			out = append(out, strings.TrimSpace(c.Name+"\n"+c.URI+"\n"+c.Description))
		case *sdk.EmbeddedResource:
			if c.Resource != nil && c.Resource.Text != "" {
				out = append(out, c.Resource.URI+"\n"+c.Resource.Text)
			}
		default:
			out = append(out, "[metin olmayan içerik atlandı]")
		}
	}
	if len(res.Content) == 0 && res.StructuredContent != nil {
		if b, err := json.Marshal(res.StructuredContent); err == nil {
			out = append(out, string(b))
		}
	}
	// Postgres metin alanları sıfır baytını ve bozuk UTF-8'i kabul etmez.
	return strings.ReplaceAll(strings.ToValidUTF8(strings.Join(out, "\n\n"), "\uFFFD"), "\x00", "")
}

// Refresh sunucuya bağlanıp araç listesini günceller. Bağlanılamaması hata değildir; durum olarak
// kaydedilir ve eski liste korunur.
func (m *Manager) Refresh(ctx context.Context, s store.McpServer) (store.McpServer, error) {
	var tools []model.MCPTool
	session, err := m.Open(ctx, s)
	if err == nil {
		defer session.Close()
		tools, err = session.tools(ctx)
	}
	if ctx.Err() != nil {
		return s, ctx.Err()
	}
	if err != nil {
		status, message := diagnose(s, err)
		return m.q.SetMCPStatus(ctx, store.SetMCPStatusParams{ID: s.ID, Status: status, StatusMessage: message})
	}
	return m.q.SetMCPTools(ctx, store.SetMCPToolsParams{ID: s.ID, Tools: keepEnabled(s.Tools, tools)})
}

// keepEnabled kullanıcının açtığı araçları korur. Salt okunur olmaktan çıkan araç yeniden onay ister.
func keepEnabled(old, fresh []model.MCPTool) []model.MCPTool {
	before := map[string]model.MCPTool{}
	for _, t := range old {
		before[t.Name] = t
	}
	for i := range fresh {
		t := before[fresh[i].Name]
		fresh[i].Enabled = t.Enabled && (fresh[i].ReadOnly || !t.ReadOnly)
	}
	return fresh
}

// Error sunucudan dönen HTTP durumunu taşır; metni kullanıcıya ve modele gösterilebilir.
type Error struct {
	Status  int
	message string
}

func (e *Error) Error() string { return e.message }

// authorizer her isteğe kimlik bilgisini ekler ve başarısız son HTTP durumunu hatırlar.
type authorizer struct {
	m             *Manager
	server        store.McpServer
	header, value string
	status        atomic.Int32
}

func (a *authorizer) RoundTrip(req *http.Request) (*http.Response, error) {
	// Yönlendirme veya SSE'nin bildirdiği adres kimlik bilgisini başka bir sunucuya taşıyamaz.
	if u, err := url.Parse(a.server.URL); err != nil || req.URL.Host != u.Host || req.URL.Scheme != u.Scheme && req.URL.Scheme != "https" {
		return nil, fmt.Errorf("sunucu başka bir adrese yönlendiriyor (%s); doğrudan o adresi kullan", req.URL.Host)
	}
	send := func(header, value string) (*http.Response, error) {
		out := req.Clone(req.Context())
		if req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, err
			}
			out.Body = body
		}
		if value != "" {
			out.Header.Set(header, value)
		}
		res, err := http.DefaultTransport.RoundTrip(out)
		if err == nil && res.StatusCode >= 400 {
			a.status.Store(int32(res.StatusCode))
		}
		return res, err
	}
	if a.server.Auth != AuthOAuth {
		return send(a.header, a.value)
	}
	token, err := a.m.accessToken(req.Context(), a.server.ID, "")
	if err != nil {
		return nil, err
	}
	res, err := send("Authorization", "Bearer "+token)
	if err != nil || res.StatusCode != http.StatusUnauthorized || req.Body != nil && req.GetBody == nil {
		return res, err
	}
	// Süresi dolmamış görünen token reddedildi; bir kez yenilenip tekrar denenir.
	_ = res.Body.Close()
	if token, err = a.m.accessToken(req.Context(), a.server.ID, token); err != nil {
		return nil, err
	}
	return send("Authorization", "Bearer "+token)
}

// explain hatayı, adresteki gizli olabilecek sorgu bölümünü içermeyen kısa bir metne çevirir.
func (a *authorizer) explain(err error) error {
	if errors.Is(err, ErrLogin) || errors.Is(err, secret.ErrNoKey) || errors.Is(err, context.Canceled) {
		return err
	}
	status := int(a.status.Load())
	message := ""
	var ue *url.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		message = "Sunucu zamanında cevap vermedi"
	case status == http.StatusUnauthorized && a.server.Auth == AuthNone:
		message = "Sunucu kimlik doğrulama istiyor"
	case status == http.StatusUnauthorized, status == http.StatusForbidden:
		message = "Sunucu erişimi reddetti"
	case errors.As(err, &ue):
		message = "Sunucuya bağlanılamadı: " + ue.Err.Error()
	default:
		message = err.Error()
	}
	if u, parseErr := url.Parse(a.server.URL); parseErr == nil && u.RawQuery != "" {
		message = strings.ReplaceAll(message, u.RawQuery, "…")
	}
	if r := []rune(message); len(r) > 300 {
		message = string(r[:300]) + "…"
	}
	return &Error{status, message}
}

// diagnose hatayı sunucu kartında gösterilen duruma çevirir.
func diagnose(s store.McpServer, err error) (status, message string) {
	var e *Error
	if errors.Is(err, ErrLogin) {
		return "needs_login", ""
	}
	if !errors.As(err, &e) {
		return "error", err.Error()
	}
	if e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden {
		switch {
		case s.Auth == AuthNone:
			return "needs_auth", e.message
		case s.Auth == AuthToken:
			return "bad_token", e.message
		case e.Status == http.StatusUnauthorized:
			return "needs_login", ""
		}
	}
	return "error", e.message
}
