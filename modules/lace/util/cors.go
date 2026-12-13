package util

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// CORSAnyOrigin is the AllowedOrigins entry that allows every origin. It is
// answered with a literal "*", which browsers never combine with cookies, so
// it cannot be used together with AllowCredentials.
const CORSAnyOrigin = "*"

// DefaultCORSAllowedMethods is used when CORSConfig.AllowedMethods is empty.
var DefaultCORSAllowedMethods = []string{
	http.MethodPost, http.MethodOptions, http.MethodGet, http.MethodPut, http.MethodDelete,
}

// DefaultCORSAllowedHeaders is used when CORSConfig.AllowedHeaders is empty.
// It is the header list the middleware has always sent, kept so existing
// front-ends keep working when they move to an explicit origin list.
var DefaultCORSAllowedHeaders = []string{
	"Content-Type", "Content-Length", "Accept-Encoding", "X-CSRF-Token", "Authorization",
	"accept", "origin", "Cache-Control", "X-Requested-With", "x-captcha-res",
	"X-CAPTCHA-BYPASS", "x-auth-token", "token", "Website", "x-app",
	"openai-organization", "x-workspace-id", "x-internal-key", "x-aiuser-token", "x-guest-id",
}

// CORSConfig says which other origins may call the API from a browser.
//
// The zero value allows no cross-origin calls: a request whose Origin is not
// listed gets no CORS headers, so the browser keeps the response from the
// calling page. Same-origin requests and non-browser clients are unaffected,
// because CORS only governs what a browser lets another origin's script read.
type CORSConfig struct {
	// AllowedOrigins lists the origins that may call the API, each written
	// as scheme://host[:port] (for example "https://app.example.com" or
	// "http://localhost:5173"). Matching is exact on scheme, host and port;
	// a default port (:80 for http, :443 for https) may be written or left
	// out. CORSAnyOrigin ("*") allows every origin, without credentials.
	AllowedOrigins []string

	// AllowCredentials lets a listed origin send cookies and HTTP auth with
	// its requests (Access-Control-Allow-Credentials: true). It applies only
	// to origins in AllowedOrigins and is refused together with "*".
	AllowCredentials bool

	// AllowedMethods answers a preflight; empty means DefaultCORSAllowedMethods.
	AllowedMethods []string

	// AllowedHeaders answers a preflight; empty means DefaultCORSAllowedHeaders.
	AllowedHeaders []string
}

// Validate reports every malformed origin and the "*" plus credentials
// combination, so a configuration can be checked before the server starts.
func (cfg CORSConfig) Validate() error {
	_, err := cfg.compile()
	return err
}

// corsPolicy is a validated CORSConfig, ready to answer requests.
type corsPolicy struct {
	any         bool
	origins     map[string]bool // normalised origins
	credentials bool
	methods     string
	headers     string
}

func (cfg CORSConfig) compile() (*corsPolicy, error) {
	p := &corsPolicy{
		origins:     make(map[string]bool, len(cfg.AllowedOrigins)),
		credentials: cfg.AllowCredentials,
		methods:     strings.Join(orDefault(cfg.AllowedMethods, DefaultCORSAllowedMethods), ", "),
		headers:     strings.Join(orDefault(cfg.AllowedHeaders, DefaultCORSAllowedHeaders), ", "),
	}

	var errs []error
	for _, o := range cfg.AllowedOrigins {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		if o == CORSAnyOrigin {
			p.any = true
			continue
		}
		n, err := normaliseOrigin(o)
		if err != nil {
			errs = append(errs, fmt.Errorf("cors: allowed origin %q: %w", o, err))
			continue
		}
		p.origins[n] = true
	}
	if p.any && p.credentials {
		errs = append(errs, errors.New(`cors: allowed origin "*" cannot be combined with AllowCredentials; list the origins instead`))
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return p, nil
}

// allow returns the Access-Control-Allow-Origin value for a request origin,
// or "" when the origin is not allowed.
func (p *corsPolicy) allow(origin string) string {
	if origin == "" {
		return ""
	}
	if n, err := normaliseOrigin(origin); err == nil && p.origins[n] {
		return origin
	}
	if p.any {
		return CORSAnyOrigin
	}
	return ""
}

// normaliseOrigin reduces scheme://host[:port] to a comparable form: lower
// case, trailing slash dropped, default port dropped. Anything that is not a
// bare origin (a path, query, fragment, user info or wildcard) is an error.
func normaliseOrigin(s string) (string, error) {
	u, err := url.Parse(strings.TrimSuffix(s, "/"))
	if err != nil {
		return "", err
	}
	switch {
	case u.Scheme == "" || u.Host == "":
		return "", errors.New("want scheme://host[:port]")
	case u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.Opaque != "":
		return "", errors.New("an origin has no path, query, fragment or user info")
	case strings.Contains(u.Host, "*"):
		return "", errors.New(`partial wildcards are not supported; list each origin, or use "*" alone`)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if strings.Contains(host, ":") { // IPv6 literal
		host = "[" + host + "]"
	}
	if port != "" {
		host += ":" + port
	}
	return scheme + "://" + host, nil
}

func orDefault(v, def []string) []string {
	if len(v) == 0 {
		return def
	}
	return v
}

// CORSMiddleware answers CORS for the origins in cfg.
//
// A listed origin gets Access-Control-Allow-Origin set to that origin, plus
// Access-Control-Allow-Credentials when cfg.AllowCredentials is set; any other
// origin gets no CORS headers. Every response carries Vary: Origin, because
// its headers depend on the request's Origin and a shared cache must not hand
// one origin's answer to another. OPTIONS requests end here with 204.
//
// It panics when cfg is invalid (see Validate), so a bad origin list stops the
// process at start-up rather than silently allowing nothing.
func CORSMiddleware(cfg CORSConfig) gin.HandlerFunc {
	p, err := cfg.compile()
	if err != nil {
		panic(err)
	}
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Add("Vary", "Origin")

		origin := c.Request.Header.Get("Origin")
		preflight := c.Request.Method == http.MethodOptions &&
			c.Request.Header.Get("Access-Control-Request-Method") != ""
		if preflight {
			h.Add("Vary", "Access-Control-Request-Method")
			h.Add("Vary", "Access-Control-Request-Headers")
		}

		if allowed := p.allow(origin); allowed != "" {
			h.Set("Access-Control-Allow-Origin", allowed)
			if p.credentials && allowed != CORSAnyOrigin {
				h.Set("Access-Control-Allow-Credentials", "true")
			}
			if preflight {
				h.Set("Access-Control-Allow-Methods", p.methods)
				h.Set("Access-Control-Allow-Headers", p.headers)
			}
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
