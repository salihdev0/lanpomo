package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/salihdev0/lanpomo/internal/app"
)

func TestStatusEmpty(t *testing.T) {
	srv := New(app.Config{Addr: ":8080", LANHost: "192.168.1.10"}, slog.Default())
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	srv.HTTP.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d", rec.Code, http.StatusOK)
	}
	var status Status
	if err := json.NewDecoder(rec.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if !status.Running {
		t.Fatal("expected running status")
	}
	if status.SessionCount != 0 {
		t.Fatalf("session count = %d, want 0", status.SessionCount)
	}
}

func TestStatusIncludesSessionSummary(t *testing.T) {
	srv := New(app.Config{Addr: ":8080", LANHost: "192.168.1.10"}, slog.Default())
	create := httptest.NewRequest(http.MethodPost, "/sessions", strings.NewReader("name=Deep+Work&focus=25&break=5&rounds=4"))
	create.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	srv.HTTP.Handler.ServeHTTP(rec, create)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create status code = %d, want %d", rec.Code, http.StatusSeeOther)
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	srv.HTTP.Handler.ServeHTTP(rec, req)
	var status Status
	if err := json.NewDecoder(rec.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if status.SessionCount != 1 {
		t.Fatalf("session count = %d, want 1", status.SessionCount)
	}
	got := status.Sessions[0]
	if got.Name != "Deep Work" || got.Remaining != "25:00" || got.ParticipantCount != 1 {
		t.Fatalf("unexpected summary: %+v", got)
	}
}
