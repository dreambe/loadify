package apisrv

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dreambe/loadify/internal/auth"
)

// TestSettingsPrometheusURL covers the admin-editable Prometheus URL: RBAC, the
// db/env/none source resolution, save-takes-effect, validation, and that an
// empty value is an explicit "off" (not a fall-back to the env default).
func TestSettingsPrometheusURL(t *testing.T) {
	meta := newFakeMeta()
	srv := New(Config{
		Postgres: meta, ClickHouse: fakeMetrics{}, Coordinator: &fakeCoord{},
		JWTSecret: "test-secret", PrometheusURL: "http://env-default:9090",
	})
	h := srv.Handler()

	do := func(method, path, tok, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		var m map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &m)
		return rr.Code, m
	}

	admin := token(t, auth.RoleAdmin)
	op := token(t, auth.RoleOperator)

	// RBAC: only admins reach settings.
	if c, _ := do("GET", "/api/v1/settings", op, ""); c != http.StatusForbidden {
		t.Fatalf("operator GET settings: got %d want 403", c)
	}

	// Nothing set in the store yet → falls back to the env default.
	if c, m := do("GET", "/api/v1/settings", admin, ""); c != http.StatusOK ||
		m["prometheus_source"] != "env" || m["prometheus_url"] != "http://env-default:9090" {
		t.Fatalf("env default: got %d %v", c, m)
	}

	// Save a URL → takes effect immediately, source becomes db.
	if c, m := do("PUT", "/api/v1/settings", admin, `{"prometheus_url":"http://set-in-ui:9090"}`); c != http.StatusOK ||
		m["prometheus_source"] != "db" || m["prometheus_url"] != "http://set-in-ui:9090" {
		t.Fatalf("save: got %d %v", c, m)
	}
	if c, m := do("GET", "/api/v1/settings", admin, ""); m["prometheus_url"] != "http://set-in-ui:9090" || m["prometheus_source"] != "db" {
		t.Fatalf("get after save: got %d %v", c, m)
	}

	// A non-URL is rejected.
	if c, _ := do("PUT", "/api/v1/settings", admin, `{"prometheus_url":"not-a-url"}`); c != http.StatusBadRequest {
		t.Fatalf("invalid url: got %d want 400", c)
	}

	// Empty value = feature off, remembered explicitly (source db, empty url) —
	// NOT a fall-back to the env default.
	if c, m := do("PUT", "/api/v1/settings", admin, `{"prometheus_url":""}`); c != http.StatusOK ||
		m["prometheus_source"] != "db" || m["prometheus_url"] != "" {
		t.Fatalf("disable: got %d %v", c, m)
	}
}
