package chromedp

import (
	"os"
	"time"

	"github.com/jordanbrauer/hex/webtest/browser"
)

// Options configures the chromedp adapter. It embeds browser.Options for the
// driver-agnostic settings and adds the local executable and remote-debug
// attach options.
type Options struct {
	browser.Options

	// ExecutablePath is an explicit Chrome/Chromium/Edge/Brave binary. Empty
	// discovers an installed browser on the host.
	ExecutablePath string

	// RemoteURL attaches to an already-running browser launched with remote
	// debugging (for example http://127.0.0.1:9222). When set, no local
	// executable is launched or required.
	RemoteURL string
}

// DefaultOptions returns the adapter defaults: headless, a 30-second
// per-action timeout, and no explicit executable or remote URL. Setting
// HEX_BROWSER_HEADED=1 flips the default to a visible window for local
// watching; an explicit WithHeadless overrides the environment.
func DefaultOptions() Options {
	opts := browser.DefaultOptions()
	if os.Getenv("HEX_BROWSER_HEADED") == "1" {
		opts.Headless = false
	}

	return Options{Options: opts}
}

// Option configures a chromedp Driver.
type Option func(*Options)

// WithBaseURL sets the root URL relative Visit paths resolve against.
func WithBaseURL(baseURL string) Option {
	return func(o *Options) { o.BaseURL = baseURL }
}

// WithHeadless selects headless (true) or a visible browser window (false).
// It overrides the HEX_BROWSER_HEADED default.
func WithHeadless(headless bool) Option {
	return func(o *Options) { o.Headless = headless }
}

// WithExecutablePath sets an explicit browser binary to launch.
func WithExecutablePath(path string) Option {
	return func(o *Options) { o.ExecutablePath = path }
}

// WithRemoteURL attaches to an already-running browser over CDP instead of
// launching a local one.
func WithRemoteURL(remoteURL string) Option {
	return func(o *Options) { o.RemoteURL = remoteURL }
}

// WithTimeout sets the timeout for one browser action.
func WithTimeout(timeout time.Duration) Option {
	return func(o *Options) { o.Timeout = timeout }
}

// WithDebug enables adapter browser debug logging through the test logger.
func WithDebug(debug bool) Option {
	return func(o *Options) { o.Debug = debug }
}
