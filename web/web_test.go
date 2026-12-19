package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestWeb_ServesEmbeddedSPAAndConfig(t *testing.T) {
	gwURL, _ := url.Parse("http://127.0.0.1:8081")
	h, err := New(Config{
		Gateway:   gwURL,
		LogoutURL: "",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	t.Run("root serves HTML", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if body := rec.Body.String(); !strings.Contains(body, "<div id=\"root\">") {
			t.Errorf("unexpected root HTML: %q", body)
		}
	})

	t.Run("config returns empty logoutURL", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/config", nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		var cfg struct {
			LogoutURL string `json:"logoutURL"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &cfg); err != nil {
			t.Fatalf("decode /config: %v", err)
		}
		if cfg.LogoutURL != "" {
			t.Errorf("logoutURL = %q, want empty", cfg.LogoutURL)
		}
	})
}

func TestWeb_ProxiesAPIWithExtraHeaders(t *testing.T) {
	var gotAuth, gotPath string
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"userId":"dev-user"}`))
	}))
	defer gw.Close()

	gwURL, _ := url.Parse(gw.URL)
	h, err := New(Config{
		Gateway: gwURL,
		ExtraHeaders: http.Header{
			"Authorization": {"Bearer dev-secret"},
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if gotPath != "/me" {
		t.Errorf("proxied path = %q, want /me", gotPath)
	}
	if gotAuth != "Bearer dev-secret" {
		t.Errorf("proxied Authorization = %q, want %q", gotAuth, "Bearer dev-secret")
	}
}
