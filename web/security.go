package web

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	"github.com/jordanbrauer/hex/errors"
)

const (
	// DefaultHSTSMaxAge is the default Strict-Transport-Security max age
	// (one year).
	DefaultHSTSMaxAge = 8760 * time.Hour

	// DefaultContentTypeOptions is the default X-Content-Type-Options value.
	DefaultContentTypeOptions = "nosniff"

	// DefaultReferrerPolicy is the default Referrer-Policy value.
	DefaultReferrerPolicy = "strict-origin-when-cross-origin"

	// DefaultFrameOptions is the default X-Frame-Options value.
	DefaultFrameOptions = "DENY"
)

// SecurityHeaders configures the baseline HTTP security headers middleware.
// Empty string values select the secure defaults; "-" omits that header.
// HSTS is emitted only for HTTPS requests (or trusted-proxy HTTPS requests)
// and is enabled by default for HTTPS.
type SecurityHeaders struct {
	// HSTSMaxAge is the Strict-Transport-Security max-age. Zero uses
	// DefaultHSTSMaxAge; negative disables HSTS.
	HSTSMaxAge time.Duration

	// HSTSIncludeSubDomains adds includeSubDomains to HSTS.
	HSTSIncludeSubDomains bool

	// HSTSPreload adds preload to HSTS.
	HSTSPreload bool

	// DisableHSTS turns off Strict-Transport-Security even on HTTPS.
	DisableHSTS bool

	// TrustProxy trusts X-Forwarded-Proto: https from a TLS-terminating proxy
	// when deciding whether to emit HSTS. Leave false when the app is not
	// behind a trusted proxy that overwrites that header.
	TrustProxy bool

	// ContentTypeOptions sets X-Content-Type-Options. Empty uses "nosniff";
	// "-" omits it.
	ContentTypeOptions string

	// ReferrerPolicy sets Referrer-Policy. Empty uses
	// "strict-origin-when-cross-origin"; "-" omits it.
	ReferrerPolicy string

	// FrameOptions sets X-Frame-Options. Empty uses "DENY"; "-" omits it.
	FrameOptions string

	// ContentSecurityPolicy sets Content-Security-Policy when non-empty.
	ContentSecurityPolicy string
}

// DefaultSecurityHeaders returns the baseline security header configuration:
// X-Content-Type-Options nosniff, Referrer-Policy
// strict-origin-when-cross-origin, X-Frame-Options DENY, and HSTS for HTTPS
// with a one-year max age.
func DefaultSecurityHeaders() SecurityHeaders {
	return SecurityHeaders{
		HSTSMaxAge:         DefaultHSTSMaxAge,
		ContentTypeOptions: DefaultContentTypeOptions,
		ReferrerPolicy:     DefaultReferrerPolicy,
		FrameOptions:       DefaultFrameOptions,
	}
}

func normalizeSecurityHeaders(headers *SecurityHeaders) SecurityHeaders {
	normalized := DefaultSecurityHeaders()
	if headers == nil {
		return normalized
	}

	normalized.HSTSIncludeSubDomains = headers.HSTSIncludeSubDomains
	normalized.HSTSPreload = headers.HSTSPreload
	normalized.DisableHSTS = headers.DisableHSTS
	normalized.TrustProxy = headers.TrustProxy

	if headers.HSTSMaxAge > 0 {
		normalized.HSTSMaxAge = headers.HSTSMaxAge
	} else if headers.HSTSMaxAge < 0 {
		normalized.DisableHSTS = true
	}

	normalized.ContentTypeOptions = securityHeaderValue(headers.ContentTypeOptions, DefaultContentTypeOptions)
	normalized.ReferrerPolicy = securityHeaderValue(headers.ReferrerPolicy, DefaultReferrerPolicy)
	normalized.FrameOptions = securityHeaderValue(headers.FrameOptions, DefaultFrameOptions)
	normalized.ContentSecurityPolicy = securityHeaderValue(headers.ContentSecurityPolicy, "")

	return normalized
}

func securityHeaderValue(value, fallback string) string {
	if value == "" {
		return fallback
	}

	if value == "-" {
		return ""
	}

	return value
}

func securityHeaders(headers *SecurityHeaders) echo.MiddlewareFunc {
	cfg := normalizeSecurityHeaders(headers)

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			applySecurityHeaders(c.Response().Header(), c.Request(), cfg)

			return next(c)
		}
	}
}

func applySecurityHeaders(header http.Header, req *http.Request, cfg SecurityHeaders) {
	if cfg.ContentTypeOptions != "" {
		header.Set("X-Content-Type-Options", cfg.ContentTypeOptions)
	}

	if cfg.ReferrerPolicy != "" {
		header.Set("Referrer-Policy", cfg.ReferrerPolicy)
	}

	if cfg.FrameOptions != "" {
		header.Set("X-Frame-Options", cfg.FrameOptions)
	}

	if cfg.ContentSecurityPolicy != "" {
		header.Set("Content-Security-Policy", cfg.ContentSecurityPolicy)
	}

	if cfg.DisableHSTS || !requestIsHTTPS(req, cfg.TrustProxy) {
		return
	}

	maxAge := int64(cfg.HSTSMaxAge / time.Second)
	if maxAge < 0 {
		maxAge = 0
	}

	value := "max-age=" + strconv.FormatInt(maxAge, 10)
	if cfg.HSTSIncludeSubDomains {
		value += "; includeSubDomains"
	}

	if cfg.HSTSPreload {
		value += "; preload"
	}

	header.Set("Strict-Transport-Security", value)
}

func requestIsHTTPS(req *http.Request, trustProxy bool) bool {
	if req == nil {
		return false
	}

	if req.TLS != nil || strings.EqualFold(req.URL.Scheme, "https") {
		return true
	}

	if !trustProxy {
		return false
	}

	forwarded := req.Header.Get("X-Forwarded-Proto")
	proto, _, _ := strings.Cut(forwarded, ",")

	return strings.EqualFold(strings.TrimSpace(proto), "https")
}

// ValidateCORSConfig checks that a CORS configuration is explicit-origin and
// credentials-safe. Wildcard origins combined with credentials or explicit
// origins are rejected, as are malformed origins. Errors use the canonical
// web.invalid_cors code.
func ValidateCORSConfig(config echomw.CORSConfig) error {
	normalized := normalizeCORSConfig(config)

	if normalized.UnsafeAllowOriginFunc == nil {
		wildcard := false
		explicit := 0

		for _, origin := range normalized.AllowOrigins {
			if origin == "*" {
				wildcard = true
			} else {
				explicit++
			}
		}

		if wildcard && normalized.AllowCredentials {
			return errors.Invalid("web.invalid_cors", "wildcard CORS origin cannot be combined with credentials")
		}

		if wildcard && explicit > 0 {
			return errors.Invalid("web.invalid_cors", "wildcard CORS origin cannot be combined with explicit origins")
		}
	}

	if _, err := normalized.ToMiddleware(); err != nil {
		return errors.Invalid("web.invalid_cors", "invalid CORS configuration").Wrap(err)
	}

	return nil
}

func normalizeCORSConfig(config echomw.CORSConfig) echomw.CORSConfig {
	if len(config.AllowOrigins) == 0 && config.UnsafeAllowOriginFunc == nil {
		config.AllowOrigins = []string{"*"}
	}

	return config
}
