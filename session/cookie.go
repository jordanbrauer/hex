package session

import "strings"

const (
	// DefaultCookieName is the default session cookie name used by the
	// transport adapter.
	DefaultCookieName = "hex_session"

	// DefaultCookiePath is the default session cookie path.
	DefaultCookiePath = "/"

	// SameSiteLax is the default cookie SameSite setting.
	SameSiteLax = "lax"

	// SameSiteStrict restricts the cookie to same-site requests.
	SameSiteStrict = "strict"

	// SameSiteNone allows cross-site cookies and requires Secure.
	SameSiteNone = "none"
)

// CookieConfig carries the transport-neutral cookie settings shared by the
// session provider and the HTTP session adapter. The core package does not
// set cookies; it only validates and carries these defaults so provider
// configuration and middleware cannot drift.
type CookieConfig struct {
	// Name is the cookie name. Defaults to DefaultCookieName.
	Name string

	// Path is the cookie path. Defaults to DefaultCookiePath.
	Path string

	// Domain is the optional cookie domain. Empty means host-only.
	Domain string

	// Secure restricts the cookie to HTTPS. Defaults to true.
	Secure bool

	// HTTPOnly hides the cookie from client-side scripts. Defaults to true.
	HTTPOnly bool

	// SameSite is one of "lax", "strict", or "none". Defaults to "lax".
	SameSite string
}

// DefaultCookieConfig returns the secure session cookie defaults: HttpOnly,
// Secure, SameSite=Lax, path "/", name "hex_session", and no explicit domain.
func DefaultCookieConfig() CookieConfig {
	return CookieConfig{
		Name:     DefaultCookieName,
		Path:     DefaultCookiePath,
		Secure:   true,
		HTTPOnly: true,
		SameSite: SameSiteLax,
	}
}

// Validate checks that the cookie settings are safe and internally
// consistent. Invalid settings return ErrInvalidConfig.
func (c CookieConfig) Validate() error {
	if !validCookieName(c.Name) {
		return ErrInvalidConfig.With("field", "cookie.name")
	}

	if c.Path == "" || !strings.HasPrefix(c.Path, "/") {
		return ErrInvalidConfig.With("field", "cookie.path")
	}

	if hasControlOrSpace(c.Domain) {
		return ErrInvalidConfig.With("field", "cookie.domain")
	}

	switch c.SameSite {
	case SameSiteLax, SameSiteStrict:
	case SameSiteNone:
		if !c.Secure {
			return ErrInvalidConfig.With("field", "cookie.secure")
		}
	default:
		return ErrInvalidConfig.With("field", "cookie.same_site")
	}

	if strings.HasPrefix(c.Name, "__Host-") && (!c.Secure || c.Path != "/" || c.Domain != "") {
		return ErrInvalidConfig.With("field", "cookie.name")
	}

	return nil
}

func validCookieName(name string) bool {
	if name == "" || len(name) > 128 {
		return false
	}

	for i := 0; i < len(name); i++ {
		c := name[i]
		if !isCookieNameChar(c) {
			return false
		}
	}

	return true
}

func isCookieNameChar(c byte) bool {
	if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
		return true
	}

	switch c {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	default:
		return false
	}
}

func hasControlOrSpace(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] <= ' ' || value[i] == 0x7f {
			return true
		}
	}

	return false
}
