package site

// APISlug is the route and static-artifact directory the optional API docs
// page is served and exported under.
const APISlug = "/api"

// API configures the optional API docs page fed by an OpenAPI document. The
// zero value disables the page, the static artifact, and the theme's API tab.
type API struct {
	// SpecURL is the URL the browser fetches the OpenAPI document from: the
	// local served/exported artifact path ("/api/openapi.json") or the
	// configured remote http(s) URL.
	SpecURL string

	// Spec holds the local OpenAPI document bytes emitted by static export
	// and served in preview. It is nil for a remote URL source.
	Spec []byte

	// SpecName is the local artifact filename ("openapi.json" or
	// "openapi.yaml"); empty for a remote URL source.
	SpecName string
}

// Enabled reports whether an API docs page is configured.
func (a API) Enabled() bool { return a.SpecURL != "" }
