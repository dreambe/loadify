package apisrv

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/dreambe/loadify/internal/auth"
	"github.com/dreambe/loadify/internal/targetmetrics"
)

// settingPrometheusURL is the app_settings key holding the operator's
// Prometheus URL for target-service monitoring.
const settingPrometheusURL = "prometheus_url"

// effectivePromURL resolves the Prometheus URL currently in effect and where it
// comes from:
//   - "db":   an admin set it in the settings store (an empty value means the
//     admin deliberately turned the feature off — we do NOT fall back to env).
//   - "env":  never set in the store, so the LOADIFY_PROMETHEUS_URL default wins
//     (keeps existing env-only deployments working unchanged).
//   - "none": nothing configured anywhere — the feature is off.
func (s *Server) effectivePromURL(ctx context.Context) (promURL, source string) {
	if v, ok, err := s.pg.GetSetting(ctx, settingPrometheusURL); err == nil && ok {
		return strings.TrimSpace(v), "db"
	}
	if s.defaultPromURL != "" {
		return s.defaultPromURL, "env"
	}
	return "", "none"
}

// promClient returns a Prometheus client for the currently-effective URL,
// rebuilding the cached client only when that URL changes. It returns nil when
// no URL is configured, so callers gate the feature on a nil check exactly as
// before.
func (s *Server) promClient(ctx context.Context) *targetmetrics.Client {
	promURL, _ := s.effectivePromURL(ctx)
	s.promMu.Lock()
	defer s.promMu.Unlock()
	if promURL == "" {
		s.prom, s.promURL = nil, ""
		return nil
	}
	if s.prom == nil || s.promURL != promURL {
		s.prom = targetmetrics.New(promURL)
		s.promURL = promURL
	}
	return s.prom
}

// invalidatePromClient drops the cached client so the next query rebuilds it
// from the freshly-saved URL.
func (s *Server) invalidatePromClient() {
	s.promMu.Lock()
	s.prom, s.promURL = nil, ""
	s.promMu.Unlock()
}

// handleGetSettings returns the platform settings an admin can edit — currently
// just the Prometheus URL for target-service monitoring, plus where the value
// comes from ("db"/"env"/"none") so the UI can show "using .env default".
func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := withTimeout(r.Context())
	defer cancel()
	promURL, source := s.effectivePromURL(ctx)
	writeJSON(w, http.StatusOK, map[string]any{
		"prometheus_url":    promURL,
		"prometheus_source": source,
	})
}

// handleUpdateSettings persists platform settings. An empty prometheus_url
// turns target-service monitoring off and is remembered as an explicit choice
// (not a fall-back to the env default). The change takes effect immediately.
func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := withTimeout(r.Context())
	defer cancel()
	var body struct {
		PrometheusURL string `json:"prometheus_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	promURL := strings.TrimSpace(body.PrometheusURL)
	if promURL != "" && !validPromURL(promURL) {
		writeErr(w, http.StatusBadRequest, "prometheus_url must be an http(s):// URL")
		return
	}
	uid := ""
	if c, ok := auth.FromContext(r.Context()); ok {
		uid = c.Subject
	}
	if err := s.pg.SetSetting(ctx, settingPrometheusURL, promURL, uid); err != nil {
		writeErr(w, http.StatusInternalServerError, "save failed")
		return
	}
	s.invalidatePromClient()
	eff, source := s.effectivePromURL(ctx)
	writeJSON(w, http.StatusOK, map[string]any{
		"prometheus_url":    eff,
		"prometheus_source": source,
	})
}

// handleTestPrometheus probes a candidate Prometheus URL WITHOUT saving it, so
// the admin gets immediate reachable/not feedback in the settings form.
func (s *Server) handleTestPrometheus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := withTimeout(r.Context())
	defer cancel()
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	u := strings.TrimSpace(body.URL)
	if !validPromURL(u) {
		writeErr(w, http.StatusBadRequest, "url must be an http(s):// URL")
		return
	}
	if err := targetmetrics.New(u).Ping(ctx); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// validPromURL accepts only absolute http(s) URLs with a host.
func validPromURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
