package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"

	"kolegyum/internal/store"
)

const loginTimeout = 10 * time.Minute

// grant bir OAuth girişinin sonucudur. Şifreli saklanır; token yenilemek için gereken her şeyi taşır.
type grant struct {
	Config oauth2.Config `json:"config"`
	Token  *oauth2.Token `json:"token"`
}

// login tarayıcıda tamamlanmayı bekleyen bir giriştir.
type login struct {
	server string
	answer chan *auth.AuthorizationResult
	done   chan error // tek değerlik; giriş bitince yazılır
}

// Login OAuth girişini başlatır ve kullanıcının açması gereken adresi döndürür. Sunucu giriş
// istemiyorsa adres boştur. Giriş, tarayıcı Callback adresine dönene kadar arka planda bekler;
// sunucu bu arada yeniden başlarsa giriş baştan yapılır.
func (m *Manager) Login(ctx context.Context, s store.McpServer, redirect string) (string, error) {
	if !m.box.Ready() {
		_, err := m.box.Seal("")
		return "", err
	}
	clientSecret, err := m.box.Open(s.SecretEnc)
	if err != nil {
		return "", err
	}
	l := &login{server: s.ID, answer: make(chan *auth.AuthorizationResult, 1), done: make(chan error, 1)}
	address := make(chan string, 1)
	var result *grant

	cfg := &auth.AuthorizationCodeHandlerConfig{
		RedirectURL:           redirect,
		RequestRefreshToken:   true,
		AcceptUnadvertisedIss: true,
		Client:                &http.Client{Timeout: 25 * time.Second, Transport: m.discovery(s.URL)},
		AuthorizationCodeFetcher: func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			u, err := url.Parse(args.URL)
			if err != nil || u.Scheme != "https" && u.Scheme != "http" {
				return nil, errors.New("sunucu geçersiz bir giriş adresi verdi")
			}
			state := u.Query().Get("state")
			m.mu.Lock()
			m.logins[state] = l
			m.mu.Unlock()
			defer func() {
				m.mu.Lock()
				delete(m.logins, state)
				m.mu.Unlock()
			}()
			address <- args.URL
			select {
			case res := <-l.answer:
				return res, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
		NewTokenSource: func(_ context.Context, cfg *oauth2.Config, token *oauth2.Token) (oauth2.TokenSource, error) {
			result = &grant{*cfg, token}
			return oauth2.StaticTokenSource(token), nil
		},
	}
	if s.ClientID != "" {
		cfg.PreregisteredClient = &oauthex.ClientCredentials{ClientID: s.ClientID}
		if clientSecret != "" {
			cfg.PreregisteredClient.ClientSecretAuth = &oauthex.ClientSecretAuth{ClientSecret: clientSecret}
		}
	} else {
		cfg.DynamicClientRegistrationConfig = &auth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{
			ClientName: "Kolegyum", RedirectURIs: []string{redirect}, TokenEndpointAuthMethod: "none",
			GrantTypes: []string{"authorization_code", "refresh_token"}, ResponseTypes: []string{"code"}}}
	}
	handler, err := auth.NewAuthorizationCodeHandler(cfg)
	if err != nil {
		return "", err
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), loginTimeout)
		defer cancel()
		cs, err := newClient().Connect(ctx, &sdk.StreamableClientTransport{Endpoint: s.URL, HTTPClient: &http.Client{}, DisableStandaloneSSE: true, OAuthHandler: handler}, nil)
		if err == nil {
			_ = cs.Close()
		}
		// İzin alındıysa bağlantının sonucu önemsizdir; asıl bağlantıyı Refresh kurar.
		if result != nil {
			err = m.saveGrant(ctx, m.q, s.ID, *result)
		}
		if err != nil {
			slog.Warn("MCP girişi tamamlanamadı", "server", s.ID, "error", err)
		}
		l.done <- err
	}()

	select {
	case u := <-address:
		return u, nil
	case err := <-l.done:
		if err != nil {
			err = (&authorizer{server: s}).explain(err)
		}
		return "", err
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(connectTimeout):
		return "", errors.New("giriş sunucusu zamanında cevap vermedi")
	}
}

// discovery MCP sunucusunun kendi adresine doğrudan, onun bildirdiği başka adreslere korumalı
// istemciyle gider.
func (m *Manager) discovery(server string) http.RoundTripper {
	u, _ := url.Parse(server)
	return roundTripper(func(req *http.Request) (*http.Response, error) {
		if u != nil && req.URL.Host == u.Host {
			return http.DefaultTransport.RoundTrip(req)
		}
		return m.guarded.Transport.RoundTrip(req)
	})
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// Callback giriş sayfasından dönen cevabı bekleyen girişe iletir ve bitmesini bekler.
func (m *Manager) Callback(ctx context.Context, query url.Values) (serverID string, err error) {
	state := query.Get("state")
	m.mu.Lock()
	l := m.logins[state]
	delete(m.logins, state)
	m.mu.Unlock()
	if l == nil {
		return "", errors.New("giriş isteğinin süresi dolmuş; yeniden dene")
	}
	if code := query.Get("error"); code != "" {
		// Eşleşmeyen state bekleyen girişi kapatır.
		l.answer <- &auth.AuthorizationResult{State: "iptal"}
		if code == "access_denied" {
			return l.server, errors.New("giriş izni verilmedi")
		}
		return l.server, fmt.Errorf("giriş sunucusu hata döndürdü: %s", code)
	}
	l.answer <- &auth.AuthorizationResult{Code: query.Get("code"), State: state, Iss: query.Get("iss")}
	select {
	case err := <-l.done:
		if err != nil {
			return l.server, errors.New("giriş tamamlanamadı; yeniden dene")
		}
		return l.server, nil
	case <-ctx.Done():
		return l.server, ctx.Err()
	}
}

func (m *Manager) saveGrant(ctx context.Context, q *store.Queries, id string, g grant) error {
	b, err := json.Marshal(g)
	if err != nil {
		return err
	}
	sealed, err := m.box.Seal(string(b))
	if err != nil {
		return err
	}
	return q.SetMCPGrant(ctx, store.SetMCPGrantParams{ID: id, GrantEnc: sealed})
}

// accessToken geçerli erişim token'ını döndürür, gerekiyorsa yeniler. rejected, sunucunun kabul
// etmediği token'dır. Yenileme token'ı tek kullanımlık olabildiği için yenileme satır kilidiyle yapılır.
func (m *Manager) accessToken(ctx context.Context, id, rejected string) (token string, err error) {
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		q := m.q.WithTx(tx)
		s, err := q.LockMCPServer(ctx, id)
		if err != nil {
			return err
		}
		text, err := m.box.Open(s.GrantEnc)
		if err != nil {
			return err
		}
		if text == "" {
			return ErrLogin
		}
		var g grant
		if err := json.Unmarshal([]byte(text), &g); err != nil {
			return err
		}
		if g.Token.Valid() && g.Token.AccessToken != rejected {
			token = g.Token.AccessToken
			return nil
		}
		if g.Token.RefreshToken == "" {
			return ErrLogin
		}
		expired := *g.Token
		expired.Expiry = time.Unix(1, 0)
		client := &http.Client{Timeout: 25 * time.Second, Transport: m.discovery(s.URL), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		fresh, err := g.Config.TokenSource(context.WithValue(ctx, oauth2.HTTPClient, client), &expired).Token()
		var refused *oauth2.RetrieveError
		if errors.As(err, &refused) && refused.Response != nil && refused.Response.StatusCode < 500 {
			return ErrLogin
		}
		if err != nil {
			return err
		}
		g.Token, token = fresh, fresh.AccessToken
		return m.saveGrant(ctx, q, id, g)
	})
	return token, err
}
