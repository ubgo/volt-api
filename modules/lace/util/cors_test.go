package util

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// corsServe runs one request through CORSMiddleware in front of a handler
// that answers 200 "ok".
func corsServe(t *testing.T, cfg CORSConfig, method, origin string, preflight bool) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CORSMiddleware(cfg))
	r.Any("/api", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	req := httptest.NewRequest(method, "/api", nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if preflight {
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
		req.Header.Set("Access-Control-Request-Headers", "content-type")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestCORSMiddleware(t *testing.T) {
	listed := CORSConfig{
		AllowedOrigins:   []string{"https://app.example.com", "http://localhost:5173"},
		AllowCredentials: true,
	}
	noCreds := CORSConfig{AllowedOrigins: []string{"https://app.example.com"}}
	anyOrigin := CORSConfig{AllowedOrigins: []string{CORSAnyOrigin}}

	tests := []struct {
		name      string
		cfg       CORSConfig
		method    string
		origin    string
		preflight bool

		wantStatus  int
		wantOrigin  string // "" = header absent
		wantCreds   bool
		wantMethods bool
	}{
		{name: "listed origin", cfg: listed, method: http.MethodGet, origin: "https://app.example.com",
			wantStatus: 200, wantOrigin: "https://app.example.com", wantCreds: true},
		{name: "listed origin with port", cfg: listed, method: http.MethodPost, origin: "http://localhost:5173",
			wantStatus: 200, wantOrigin: "http://localhost:5173", wantCreds: true},
		{name: "unknown origin", cfg: listed, method: http.MethodGet, origin: "https://other.example.net",
			wantStatus: 200},
		{name: "same host other scheme", cfg: listed, method: http.MethodGet, origin: "http://app.example.com",
			wantStatus: 200},
		{name: "same host other port", cfg: listed, method: http.MethodGet, origin: "https://app.example.com:8443",
			wantStatus: 200},
		{name: "suffix of a listed host", cfg: listed, method: http.MethodGet, origin: "https://app.example.com.example.net",
			wantStatus: 200},
		{name: "null origin", cfg: listed, method: http.MethodGet, origin: "null",
			wantStatus: 200},
		{name: "no origin", cfg: listed, method: http.MethodGet,
			wantStatus: 200},
		{name: "preflight listed", cfg: listed, method: http.MethodOptions, origin: "https://app.example.com", preflight: true,
			wantStatus: 204, wantOrigin: "https://app.example.com", wantCreds: true, wantMethods: true},
		{name: "preflight unknown", cfg: listed, method: http.MethodOptions, origin: "https://other.example.net", preflight: true,
			wantStatus: 204},
		{name: "credentials off", cfg: noCreds, method: http.MethodGet, origin: "https://app.example.com",
			wantStatus: 200, wantOrigin: "https://app.example.com"},
		{name: "default config allows none", cfg: CORSConfig{}, method: http.MethodGet, origin: "https://app.example.com",
			wantStatus: 200},
		{name: "default config preflight", cfg: CORSConfig{}, method: http.MethodOptions, origin: "https://app.example.com", preflight: true,
			wantStatus: 204},
		{name: "any origin has no credentials", cfg: anyOrigin, method: http.MethodGet, origin: "https://other.example.net",
			wantStatus: 200, wantOrigin: "*"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := corsServe(t, tt.cfg, tt.method, tt.origin, tt.preflight)
			h := w.Header()

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			if got := h.Get("Access-Control-Allow-Origin"); got != tt.wantOrigin {
				t.Errorf("Allow-Origin = %q, want %q", got, tt.wantOrigin)
			}
			if got := h.Get("Access-Control-Allow-Credentials") == "true"; got != tt.wantCreds {
				t.Errorf("Allow-Credentials set = %v, want %v", got, tt.wantCreds)
			}
			if got := h.Get("Access-Control-Allow-Methods") != ""; got != tt.wantMethods {
				t.Errorf("Allow-Methods set = %v, want %v", got, tt.wantMethods)
			}
			if !slices.Contains(h.Values("Vary"), "Origin") {
				t.Errorf("Vary = %q, want it to name Origin", h.Values("Vary"))
			}
			if tt.wantOrigin == "" && h.Get("Access-Control-Allow-Headers") != "" {
				t.Error("an origin that is not allowed got Allow-Headers")
			}
		})
	}
}

// TestCORSOriginMatchingIsNormalised pins exact matching on scheme, host and
// port, with case and default ports not mattering.
func TestCORSOriginMatchingIsNormalised(t *testing.T) {
	cfg := CORSConfig{AllowedOrigins: []string{"HTTPS://App.Example.com:443/", "http://[::1]:3000"}}
	for _, origin := range []string{"https://app.example.com", "http://[::1]:3000"} {
		w := corsServe(t, cfg, http.MethodGet, origin, false)
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != origin {
			t.Errorf("%s: Allow-Origin = %q, want the origin echoed", origin, got)
		}
	}
}

func TestCORSConfigValidate(t *testing.T) {
	good := []CORSConfig{
		{},
		{AllowedOrigins: []string{"https://app.example.com", " http://localhost:5173 ", ""}, AllowCredentials: true},
		{AllowedOrigins: []string{CORSAnyOrigin}},
	}
	for _, cfg := range good {
		if err := cfg.Validate(); err != nil {
			t.Errorf("Validate(%v) = %v, want nil", cfg.AllowedOrigins, err)
		}
	}

	bad := map[string]CORSConfig{
		"any with credentials": {AllowedOrigins: []string{CORSAnyOrigin}, AllowCredentials: true},
		"no scheme":            {AllowedOrigins: []string{"app.example.com"}},
		"path":                 {AllowedOrigins: []string{"https://app.example.com/app"}},
		"query":                {AllowedOrigins: []string{"https://app.example.com?x=1"}},
		"partial wildcard":     {AllowedOrigins: []string{"https://*.example.com"}},
		"user info":            {AllowedOrigins: []string{"https://alice@app.example.com"}},
	}
	for name, cfg := range bad {
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s: Validate(%v) = nil, want an error", name, cfg.AllowedOrigins)
		}
	}
}

func TestCORSMiddlewarePanicsOnInvalidConfig(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil || !strings.Contains(r.(error).Error(), "AllowCredentials") {
			t.Errorf("recover() = %v, want the credentials error", r)
		}
	}()
	CORSMiddleware(CORSConfig{AllowedOrigins: []string{CORSAnyOrigin}, AllowCredentials: true})
}
