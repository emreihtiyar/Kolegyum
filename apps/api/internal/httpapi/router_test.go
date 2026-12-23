package httpapi

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func TestRoutes(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"index.html": "INDEX", "assets/app.js": "JS"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name, path string
		dbErr      error
		status     int
		body       string
	}{
		{"sağlıklı", "/health", nil, 200, `"database":"ok"`},
		{"veritabanı yok", "/api/health", errors.New("kapalı"), 503, `"unreachable"`},
		{"ana sayfa", "/", nil, 200, "INDEX"},
		{"arayüz adresi", "/munazaralar/1", nil, 200, "INDEX"},
		{"dosya", "/assets/app.js", nil, 200, "JS"},
		{"olmayan dosya", "/assets/eski.js", nil, 404, ""},
		{"olmayan api", "/api/yok", nil, 404, `"error"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			New(fakeDB{tt.dbErr}, dir).ServeHTTP(rec, httptest.NewRequest("GET", tt.path, nil))
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.body) {
				t.Fatalf("%s: %d %q", tt.path, rec.Code, rec.Body)
			}
		})
	}
}
