package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/auth"

	"kolegyum/internal/mcpserver"
	"kolegyum/internal/store"
)

// Kolegyum'un MCP sunucusuna yalnızca burada üretilen anahtarlarla girilir. nginx bu adreste
// site parolasını sormaz, bu yüzden anahtar her durumda zorunludur.

func keyHash(key string) []byte {
	sum := sha256.Sum256([]byte(key))
	return sum[:]
}

func (a *api) mcpEndpoint(router http.Handler) http.Handler {
	verify := func(ctx context.Context, key string, _ *http.Request) (*auth.TokenInfo, error) {
		k, err := a.q.FindAccessKey(ctx, keyHash(key))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("anahtar geçersiz veya silinmiş: %w", auth.ErrInvalidToken)
		}
		if err != nil {
			slog.Error("erişim anahtarı okunamadı", "error", err)
			return nil, errors.New("beklenmeyen bir hata oluştu")
		}
		if err := a.q.TouchAccessKey(ctx, k.ID); err != nil {
			slog.Warn("erişim anahtarının kullanımı kaydedilemedi", "error", err)
		}
		return &auth.TokenInfo{UserID: k.UserID}, nil
	}
	return auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{AllowMissingExpiration: true})(mcpserver.New(router, a.Closing))
}

func (a *api) listAccessKeys(w http.ResponseWriter, r *http.Request) error {
	list, err := a.q.ListAccessKeys(r.Context(), userOf(r))
	return respond(w, list, err)
}

// createAccessKey anahtarı yalnızca bu cevapta gösterir; veritabanında özeti kalır.
func (a *api) createAccessKey(w http.ResponseWriter, r *http.Request) error {
	in, err := read[struct {
		Name string `json:"name"`
	}](r)
	if err != nil {
		return err
	}
	var p problems
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" || len([]rune(in.Name)) > 100 {
		p.add("name", "1 ile 100 karakter arasında bir ad gir")
		return p.err()
	}
	random := make([]byte, 32)
	_, _ = rand.Read(random) // Go'da hata döndürmez
	key := "kolegyum_" + base64.RawURLEncoding.EncodeToString(random)
	k, err := a.q.CreateAccessKey(r.Context(), store.CreateAccessKeyParams{UserID: userOf(r), Name: in.Name, Hash: keyHash(key), Hint: "••••" + key[len(key)-4:]})
	return respond(w, struct {
		store.AccessKey
		Key string `json:"key"`
	}{k, key}, err)
}

func (a *api) deleteAccessKey(w http.ResponseWriter, r *http.Request) error {
	n, err := a.q.DeleteAccessKey(r.Context(), store.DeleteAccessKeyParams{ID: chi.URLParam(r, "id"), UserID: userOf(r)})
	return done(w, n, err)
}
