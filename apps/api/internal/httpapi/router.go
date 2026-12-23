// Package httpapi arayüzün kullandığı JSON API'yi sunar.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"kolegyum/internal/engine"
	"kolegyum/internal/mcp"
	"kolegyum/internal/secret"
	"kolegyum/internal/store"
	"kolegyum/internal/tools"
)

// Pinger veritabanının ayakta olup olmadığını söyler.
type Pinger interface {
	Ping(ctx context.Context) error
}

type Deps struct {
	DB      Pinger
	Pool    *pgxpool.Pool
	Box     secret.Box
	Engine  *engine.Engine
	Tools   tools.Set
	MCP     *mcp.Manager
	Hub     *engine.Hub
	Closing <-chan struct{} // sunucu kapanırken canlı bağlantılar beklenmeden kesilir
}

type api struct {
	Deps
	q *store.Queries
}

// Giriş ekranı yok; tüm veriler migration'ın oluşturduğu tek kullanıcıya aittir. Kullanıcı
// yönetimi eklendiğinde yalnızca bu fonksiyon değişir.
const staticUser = "00000000-0000-0000-0000-000000000001"

func userOf(*http.Request) string { return staticUser }

func New(d Deps) http.Handler {
	a := &api{Deps: d, q: store.New(d.Pool)}
	r := chi.NewRouter()
	root := r
	r.Use(middleware.Recoverer, http.NewCrossOriginProtection().Handler)
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) { writeError(w, notFound) })
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) { writeError(w, notFound) })

	r.Get("/api/health", healthHandler(d.DB))
	r.Route("/api", func(r chi.Router) {
		get := func(path string, h handler) { r.Get(path, h.serve) }
		post := func(path string, h handler) { r.Post(path, h.serve) }
		put := func(path string, h handler) { r.Put(path, h.serve) }
		del := func(path string, h handler) { r.Delete(path, h.serve) }

		get("/meta", a.meta)

		get("/providers", a.listProviders)
		post("/providers", a.createProvider)
		put("/providers/{id}", a.updateProvider)
		del("/providers/{id}", a.deleteProvider)
		post("/providers/test", a.testProvider)
		post("/providers/{id}/refresh", a.refreshProvider)
		get("/providers/{id}/usage", a.providerUsage)
		post("/providers/{id}/models", a.addModel)
		del("/providers/{id}/models", a.deleteModel)
		get("/models", a.listModels)

		get("/mcp", a.listMCP)
		post("/mcp", a.createMCP)
		put("/mcp/{id}", a.updateMCP)
		del("/mcp/{id}", a.deleteMCP)
		post("/mcp/{id}/refresh", a.refreshMCP)
		post("/mcp/{id}/login", a.loginMCP)
		put("/mcp/{id}/tools", a.saveMCPTools)
		get("/mcp/{id}/usage", a.mcpUsage)
		get("/mcp/callback", a.mcpCallback)

		get("/tools", a.listTools)
		put("/tools/{id}", a.saveTool)
		del("/tools/{id}", a.resetTool)
		post("/tools/{id}/test", a.testTool)
		get("/tools/{id}/usage", a.toolUsage)

		r.Handle("/mcp-server", a.mcpEndpoint(root))
		get("/access-keys", a.listAccessKeys)
		post("/access-keys", a.createAccessKey)
		del("/access-keys/{id}", a.deleteAccessKey)

		get("/team-templates", a.listTeamTemplates)
		post("/team-templates", a.createTeamTemplate)
		post("/team-templates/restore", a.restoreTeamTemplates)
		get("/team-templates/{id}", a.getTeamTemplate)
		put("/team-templates/{id}", a.updateTeamTemplate)
		del("/team-templates/{id}", a.deleteTeamTemplate)

		get("/debate-templates", a.listDebateTemplates)
		post("/debate-templates", a.createDebateTemplate)
		put("/debate-templates/{id}", a.updateDebateTemplate)
		del("/debate-templates/{id}", a.deleteDebateTemplate)

		get("/jury", a.getJury)
		put("/jury", a.saveJury)
		get("/settings", a.getSettings)
		put("/settings", a.saveSettings)

		get("/debates", a.listDebates)
		post("/debates", a.createDebate)
		get("/debates/stats", a.stats)
		post("/debates/suggest", a.suggest)
		get("/debates/{id}", a.getDebate)
		del("/debates/{id}", a.deleteDebate)
		get("/debates/{id}/events", a.events)
		post("/debates/{id}/stop", a.stopDebate)
		put("/debates/{id}/stop-at-round-end", a.stopAtRoundEnd(true))
		del("/debates/{id}/stop-at-round-end", a.stopAtRoundEnd(false))
		post("/debates/{id}/retry", a.retryDebate)
		post("/debates/{id}/comments", a.addComment)
		put("/comments/{id}", a.updateComment)
		del("/comments/{id}", a.deleteComment)
		get("/reports/{id}", a.getReport)
		get("/debates/{id}/tool-calls/{call}", a.getToolCall)
	})
	return r
}

func healthHandler(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			slog.Error("veritabanına ulaşılamıyor", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error", "database": "unreachable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "database": "ok"})
	}
}

// ---- Ortak yardımcılar

type fieldError struct {
	Field   string `json:"field"` // ör. "teams.1.side"
	Message string `json:"message"`
}

type httpError struct {
	Status  int          `json:"-"`
	Message string       `json:"error"`
	Fields  []fieldError `json:"fields,omitempty"`
}

func (e *httpError) Error() string { return e.Message }

var notFound = &httpError{Status: http.StatusNotFound, Message: "Bulunamadı"}

func badRequest(message string) error {
	return &httpError{Status: http.StatusBadRequest, Message: message}
}

func conflict(message string) error {
	return &httpError{Status: http.StatusConflict, Message: message}
}

// problems form doğrulamasında bulunan hataları toplar.
type problems []fieldError

func (p *problems) add(field, message string) { *p = append(*p, fieldError{field, message}) }

func (p problems) err() error {
	if len(p) == 0 {
		return nil
	}
	return &httpError{Status: http.StatusUnprocessableEntity, Message: "Bazı alanlar eksik veya hatalı", Fields: p}
}

type handler func(w http.ResponseWriter, r *http.Request) error

func (h handler) serve(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := h(w, r); err != nil {
		writeError(w, err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	var he *httpError
	var pe *pgconn.PgError
	switch {
	case errors.As(err, &he):
	case errors.Is(err, context.Canceled):
		return // istemci ayrıldı
	case errors.Is(err, pgx.ErrNoRows), errors.As(err, &pe) && pe.Code == "22P02": // geçersiz uuid
		he = notFound
	default:
		slog.Error("istek başarısız", "error", err)
		he = &httpError{Status: http.StatusInternalServerError, Message: "Beklenmeyen bir hata oluştu"}
	}
	writeJSON(w, he.Status, he)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func respond(w http.ResponseWriter, body any, err error) error {
	if err == nil {
		writeJSON(w, http.StatusOK, body)
	}
	return err
}

// done etkilenen satır yoksa 404, varsa 204 döndürür.
func done(w http.ResponseWriter, rows int64, err error) error {
	if err != nil {
		return err
	}
	if rows == 0 {
		return notFound
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func read[T any](r *http.Request) (T, error) {
	var body T
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return body, badRequest("İstek okunamadı")
	}
	return body, nil
}
