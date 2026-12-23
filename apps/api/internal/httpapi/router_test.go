package httpapi

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func TestRoutes(t *testing.T) {
	tests := []struct {
		name, path string
		dbErr      error
		status     int
		body       string
	}{
		{"sağlıklı", "/api/health", nil, 200, `"database":"ok"`},
		{"veritabanı yok", "/api/health", errors.New("kapalı"), 503, `"unreachable"`},
		{"olmayan adres", "/api/yok", nil, 404, `"error"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			New(Deps{DB: fakeDB{tt.dbErr}}).ServeHTTP(rec, httptest.NewRequest("GET", tt.path, nil))
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.body) {
				t.Fatalf("%s: %d %q", tt.path, rec.Code, rec.Body)
			}
		})
	}
}
