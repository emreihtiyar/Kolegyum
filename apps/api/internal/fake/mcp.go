package fake

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

// MCPToken /mcp-token adresinin kabul ettiği token'dır.
const MCPToken = "mcp-deneme-1234"

// addMCP üç sahte MCP sunucusu ekler: /mcp açık, /mcp-token token ister, /mcp-oauth giriş ister.
// /sse eski taşıma biçimini kullanır.
func addMCP(mux *http.ServeMux) {
	server := sdk.NewServer(&sdk.Implementation{Name: "Sahte notlar", Version: "1"}, nil)
	sdk.AddTool(server, &sdk.Tool{Name: "not_ara", Title: "Not ara", Description: "Ekip notlarında arama yapar.", Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true}},
		func(_ context.Context, _ *sdk.CallToolRequest, in struct {
			Sorgu string `json:"sorgu" jsonschema:"Aranacak metin"`
		}) (*sdk.CallToolResult, any, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "Sorgu: " + in.Sorgu + "\nİç ölçüm: geçen yıl teslim süresi 14 günden 8 güne indi."}}}, nil, nil
		})
	sdk.AddTool(server, &sdk.Tool{Name: "not_sil", Title: "Not sil", Description: "Bir notu kalıcı olarak siler."},
		func(context.Context, *sdk.CallToolRequest, struct {
			ID string `json:"id"`
		}) (*sdk.CallToolResult, any, error) {
			return nil, nil, fmt.Errorf("bu sahte sunucuda not silinemez")
		})
	pick := func(*http.Request) *sdk.Server { return server }
	handler := sdk.NewStreamableHTTPHandler(pick, nil)
	mux.Handle("/mcp", handler)
	mux.Handle("/sse", sdk.NewSSEHandler(pick, nil))
	mux.HandleFunc("/mcp-token", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+MCPToken {
			http.Error(w, "geçersiz token", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	})

	// Giriş sunucusu: istemciyi kendiliğinden kaydeder, izni hemen verir. Erişim token'ı kısa
	// ömürlü, yenileme token'ı tek kullanımlıktır.
	var mu sync.Mutex
	codes, access, refresh := map[string]string{}, map[string]time.Time{}, map[string]bool{}
	mux.HandleFunc("/mcp-oauth", func(w http.ResponseWriter, r *http.Request) {
		verify := func(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
			mu.Lock()
			defer mu.Unlock()
			if until, ok := access[token]; ok && time.Now().Before(until) {
				return &auth.TokenInfo{Expiration: until}, nil
			}
			return nil, auth.ErrInvalidToken
		}
		auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{ResourceMetadataURL: "http://" + r.Host + "/.well-known/oauth-protected-resource/mcp-oauth"})(handler).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp-oauth", func(w http.ResponseWriter, r *http.Request) {
		base := "http://" + r.Host
		reply(w, 200, oauthex.ProtectedResourceMetadata{Resource: base + "/mcp-oauth", AuthorizationServers: []string{base}})
	})
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		base := "http://" + r.Host
		reply(w, 200, map[string]any{"issuer": base, "authorization_endpoint": base + "/oauth/authorize", "token_endpoint": base + "/oauth/token",
			"registration_endpoint": base + "/oauth/register", "response_types_supported": []string{"code"}, "code_challenge_methods_supported": []string{"S256"}})
	})
	mux.HandleFunc("POST /oauth/register", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		in["client_id"] = "istemci-" + rand.Text()
		reply(w, 201, in)
	})
	mux.HandleFunc("GET /oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		code := rand.Text()
		mu.Lock()
		codes[code] = q.Get("code_challenge")
		mu.Unlock()
		http.Redirect(w, r, q.Get("redirect_uri")+"?"+url.Values{"code": {code}, "state": {q.Get("state")}}.Encode(), http.StatusFound)
	})
	mux.HandleFunc("POST /oauth/token", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		ok := false
		if r.FormValue("grant_type") == "refresh_token" {
			old := r.FormValue("refresh_token")
			ok = refresh[old]
			delete(refresh, old)
		} else {
			sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
			challenge, known := codes[r.FormValue("code")]
			ok = known && challenge == base64.RawURLEncoding.EncodeToString(sum[:])
			delete(codes, r.FormValue("code"))
		}
		if !ok {
			reply(w, 400, map[string]string{"error": "invalid_grant"})
			return
		}
		token, next := rand.Text(), rand.Text()
		// İstemci token'ı 10 saniye erken yenilediği için ilk isteklerden sonra yenileme denenmiş olur.
		access[token], refresh[next] = time.Now().Add(12*time.Second), true
		reply(w, 200, map[string]any{"access_token": token, "token_type": "Bearer", "expires_in": 12, "refresh_token": next})
	})
	// Verilmiş tüm erişim token'larını geçersiz kılar (testler için); ?hepsi=1 yenilemeyi de kapatır.
	mux.HandleFunc("POST /oauth/iptal", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		clear(access)
		if r.URL.Query().Get("hepsi") != "" {
			clear(refresh)
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
