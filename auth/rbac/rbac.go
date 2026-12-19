// Package rbac provides an optional, transport-free RBAC service over
// hex/policy and Casbin.
//
// The service manages role assignments (Casbin g rows) and permission grants
// (Casbin p rows) using resource/action pairs, explicit allow/deny effects,
// wildcard resource/action rules, and Casbin-supported role hierarchy. It is
// backed by the existing hex/policy Enforcer wrapper; there is no second
// policy engine, wrapper, DSL, or HRN registry, and the package imports only
// the standard library plus hex/auth, hex/errors, and hex/policy.
//
// Option A enforcement is deliberate: typed auth.Authorizer abilities remain
// the single authorization spine. RBAC answers permission-grant questions
// inside collection, resource, and named ability callbacks through Allow,
// Collection, Resource, Named, Authorize, and Require. Ownership and domain
// checks stay in Go, and RBAC never replaces or bypasses auth.Authorizer.
// Missing or denied checks return canonical unauthorized/forbidden errors with
// only safe action/resource attributes — never roles, subjects, effects, or
// policy rows.
//
// Enable RBAC by constructing an Enforcer with NewEnforcer over any
// hex/policy Adapter (for example hex/policy/sql), wrapping it with New, and
// installing the Service in request context with WithService. When enabled,
// RBAC is the single authoritative role source: use Enricher to replace
// Principal.Roles with RBAC roles. Applications that do not enable RBAC keep
// provider/IdP role claims in Principal.Roles unchanged.
package rbac

import (
	"context"
	"embed"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/jordanbrauer/hex/auth"
	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/policy"
)

//go:embed model.conf
var modelFS embed.FS

const modelFile = "model.conf"

// Effect is the explicit outcome of a permission grant.
type Effect string

const (
	// EffectAllow permits a matching request unless a deny rule also matches.
	EffectAllow Effect = "allow"
	// EffectDeny denies a matching request and takes precedence over allow.
	EffectDeny Effect = "deny"
)

// AttrResource names the requested permission resource on safe denial errors.
const AttrResource = "resource"

// Canonical RBAC errors. Messages are generic and safe to surface; no error
// carries role, subject, resource policy rows, or backend details in public
// attributes.
var (
	// ErrInvalid means an RBAC request, argument, effect, model, or enforcer
	// was malformed.
	ErrInvalid = errors.Invalid("auth.rbac.invalid_request", "invalid RBAC request")

	// ErrPolicy means the underlying policy enforcer failed to evaluate or
	// mutate rules. Public metadata stays generic.
	ErrPolicy = errors.Internal("auth.rbac.policy_failed", "RBAC policy operation failed")
)

// Permission is one effective resource/action grant for a subject or role,
// including explicit wildcard resources/actions and allow/deny effect.
type Permission struct {
	Resource string
	Action   string
	Effect   Effect
}

// Service is a concurrency-safe RBAC facade over a hex/policy Enforcer. Build
// it once with New (or NewEnforcer for the default model) and reuse it across
// requests. Mutations and reads are serialized with the service lock in
// addition to Casbin's synced enforcer guarantees.
type Service struct {
	mu       sync.RWMutex
	enforcer *policy.Enforcer
}

// NewEnforcer builds the default hex RBAC model (role hierarchy, resource and
// action wildcards, explicit allow/deny effects with deny precedence) over
// adapter using hex/policy. It does not wrap or replace hex/policy; callers
// that need a custom model can construct a policy.Enforcer themselves and pass
// it to New.
func NewEnforcer(adapter policy.Adapter) (*policy.Enforcer, error) {
	if adapter == nil {
		return nil, ErrInvalid.With("field", "adapter")
	}

	enforcer, err := policy.NewFromFS(modelFS, modelFile, adapter)
	if err != nil {
		return nil, ErrPolicy.Wrap(err)
	}

	return enforcer, nil
}

// New wraps an existing hex/policy Enforcer. The enforcer model must define a
// four-token p assertion (subject, object, action, effect) and a two-token g
// role assertion; other shapes return ErrInvalid instead of failing later on
// ambiguous grants. The Service shares the enforcer and reloads/rules are
// visible immediately through the underlying SyncedEnforcer.
func New(enforcer *policy.Enforcer) (*Service, error) {
	if enforcer == nil {
		return nil, ErrInvalid.With("field", "enforcer")
	}

	model := enforcer.GetModel()
	if model == nil {
		return nil, ErrInvalid.With("field", "model")
	}

	pAssertion, err := model.GetAssertion("p", "p")
	if err != nil || pAssertion == nil || len(pAssertion.Tokens) != 4 {
		return nil, ErrInvalid.With("field", "model.policy")
	}

	gAssertion, err := model.GetAssertion("g", "g")
	if err != nil || gAssertion == nil || len(gAssertion.Tokens) != 2 {
		return nil, ErrInvalid.With("field", "model.role")
	}

	return &Service{enforcer: enforcer}, nil
}

// AssignRole assigns role to subject (a principal ID or another role for role
// hierarchy). Assignments are idempotent; self-assignments and cycles return
// ErrInvalid. Roles are stored as Casbin grouping rules (g rows).
func (s *Service) AssignRole(ctx context.Context, subject, role string) error {
	if err := s.ready(); err != nil {
		return err
	}

	if err := validateName("subject", subject, false); err != nil {
		return err
	}

	if err := validateName("role", role, false); err != nil {
		return err
	}

	if subject == role {
		return ErrInvalid.With("field", "role")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	inherited, err := s.enforcer.GetImplicitRolesForUser(role)
	if err != nil {
		return ErrPolicy.Wrap(err)
	}

	if contains(inherited, subject) {
		return ErrInvalid.With("field", "role")
	}

	if _, err := s.enforcer.AddGroupingPolicy(subject, role); err != nil {
		return ErrPolicy.Wrap(err)
	}

	return nil
}

// RemoveRole removes the direct role assignment from subject to role. Removing
// an absent assignment is a no-op.
func (s *Service) RemoveRole(ctx context.Context, subject, role string) error {
	if err := s.ready(); err != nil {
		return err
	}

	if err := validateName("subject", subject, false); err != nil {
		return err
	}

	if err := validateName("role", role, false); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.enforcer.RemoveGroupingPolicy(subject, role); err != nil {
		return ErrPolicy.Wrap(err)
	}

	return nil
}

// Grant grants effect on resource/action to subject (a role or principal ID).
// Resource and action accept the exact wildcard "*". Exact duplicate grants
// are idempotent; a different effect for the same triple adds a deny/allow rule
// and deny takes precedence.
func (s *Service) Grant(ctx context.Context, subject, resource, action string, effect Effect) error {
	if err := s.ready(); err != nil {
		return err
	}

	if err := validateName("subject", subject, false); err != nil {
		return err
	}

	if err := validateName("resource", resource, true); err != nil {
		return err
	}

	if err := validateName("action", action, true); err != nil {
		return err
	}

	if !validEffect(effect) {
		return ErrInvalid.With("field", "effect")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.enforcer.AddPolicy(subject, resource, action, string(effect)); err != nil {
		return ErrPolicy.Wrap(err)
	}

	return nil
}

// Revoke removes permission grants for subject and resource/action. With no
// effect argument it removes every effect for the triple; with one effect it
// removes only that exact grant. Removing absent grants is a no-op.
func (s *Service) Revoke(ctx context.Context, subject, resource, action string, effects ...Effect) error {
	if err := s.ready(); err != nil {
		return err
	}

	if err := validateName("subject", subject, false); err != nil {
		return err
	}

	if err := validateName("resource", resource, true); err != nil {
		return err
	}

	if err := validateName("action", action, true); err != nil {
		return err
	}

	if len(effects) > 1 {
		return ErrInvalid.With("field", "effect")
	}

	var effect Effect
	if len(effects) == 1 {
		effect = effects[0]
		if !validEffect(effect) {
			return ErrInvalid.With("field", "effect")
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var err error
	if len(effects) == 1 {
		_, err = s.enforcer.RemovePolicy(subject, resource, action, string(effect))
	} else {
		_, err = s.enforcer.RemoveFilteredPolicy(0, subject, resource, action)
	}

	if err != nil {
		return ErrPolicy.Wrap(err)
	}

	return nil
}

// Roles returns the subject's effective roles (direct and inherited through
// role hierarchy) in deterministic sorted order. Unknown subjects return an
// empty slice and nil error.
func (s *Service) Roles(ctx context.Context, subject string) ([]string, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}

	if err := validateName("subject", subject, false); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	roles, err := s.enforcer.GetImplicitRolesForUser(subject)
	if err != nil {
		return nil, ErrPolicy.Wrap(err)
	}

	return sortedUnique(roles), nil
}

// Permissions returns the subject's effective permissions (direct and
// inherited through role hierarchy) in deterministic sorted order. Each entry
// carries resource, action, and explicit allow/deny effect. Unknown subjects
// return an empty slice and nil error.
func (s *Service) Permissions(ctx context.Context, subject string) ([]Permission, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}

	if err := validateName("subject", subject, false); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	rules, err := s.enforcer.GetImplicitPermissionsForUser(subject)
	if err != nil {
		return nil, ErrPolicy.Wrap(err)
	}

	seen := make(map[Permission]struct{}, len(rules))

	permissions := make([]Permission, 0, len(rules))

	for _, rule := range rules {
		if len(rule) < 3 {
			continue
		}

		effect := EffectAllow
		if len(rule) >= 4 && rule[3] != "" {
			effect = Effect(rule[3])
		}

		permission := Permission{
			Resource: rule[1],
			Action:   rule[2],
			Effect:   effect,
		}

		if _, ok := seen[permission]; ok {
			continue
		}

		seen[permission] = struct{}{}
		permissions = append(permissions, permission)
	}

	sort.Slice(permissions, func(i, j int) bool {
		if permissions[i].Resource != permissions[j].Resource {
			return permissions[i].Resource < permissions[j].Resource
		}

		if permissions[i].Action != permissions[j].Action {
			return permissions[i].Action < permissions[j].Action
		}

		return permissions[i].Effect < permissions[j].Effect
	})

	return permissions, nil
}

// Allows reports whether the authenticated principal's ID is granted
// resource/action by the RBAC policy. Unauthenticated principals always yield
// false without error. Deny rules take precedence over allow rules and role
// hierarchy is evaluated by Casbin.
func (s *Service) Allows(ctx context.Context, principal auth.Principal, resource, action string) (bool, error) {
	if err := s.ready(); err != nil {
		return false, err
	}

	if err := validateName("resource", resource, true); err != nil {
		return false, err
	}

	if err := validateName("action", action, true); err != nil {
		return false, err
	}

	if !principal.IsAuthenticated() {
		return false, nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	allowed, err := s.enforcer.Enforce(principal.ID, resource, action)
	if err != nil {
		return false, ErrPolicy.Wrap(err)
	}

	return allowed, nil
}

// Authorize enforces an RBAC permission for principal and returns nil when
// allowed, canonical unauthorized when the principal is unauthenticated, and
// canonical forbidden with safe action/resource attributes when denied.
func (s *Service) Authorize(ctx context.Context, principal auth.Principal, resource, action string) error {
	if !principal.IsAuthenticated() {
		return auth.ErrUnauthorized
	}

	allowed, err := s.Allows(ctx, principal, resource, action)
	if err != nil {
		return err
	}

	if !allowed {
		return deny(action, resource)
	}

	return nil
}

// Enrich replaces principal.Roles with the RBAC roles for the authenticated
// principal's ID (sorted, including inherited roles). When RBAC is enabled it
// is the single authoritative role source; anonymous/unauthenticated
// principals receive no roles. Attributes, ID, and kind are preserved via
// Principal.Clone. Applications that do not enable RBAC keep custom claims in
// Principal.Roles instead of calling Enricher.
func (s *Service) Enrich(ctx context.Context, principal auth.Principal) (auth.Principal, error) {
	if err := s.ready(); err != nil {
		return auth.Principal{}, err
	}

	enriched := principal.Clone()
	if !principal.IsAuthenticated() {
		enriched.Roles = nil
		return enriched, nil
	}

	roles, err := s.Roles(ctx, principal.ID)
	if err != nil {
		return auth.Principal{}, err
	}

	enriched.Roles = roles

	return enriched, nil
}

// Enricher is the role-enrichment helper that populates Principal.Roles from
// an RBAC Service. Providers use it when RBAC is enabled so RBAC is the single
// role source; non-RBAC apps continue to map custom claims directly.
type Enricher struct {
	service *Service
}

// NewEnricher builds an Enricher over service. A nil service returns
// ErrInvalid.
func NewEnricher(service *Service) (*Enricher, error) {
	if service == nil {
		return nil, ErrInvalid.With("field", "service")
	}

	return &Enricher{service: service}, nil
}

// Enrich populates principal.Roles from RBAC, replacing any existing claims
// for authenticated principals. It is safe for concurrent use.
func (e *Enricher) Enrich(ctx context.Context, principal auth.Principal) (auth.Principal, error) {
	if e == nil || e.service == nil {
		return auth.Principal{}, ErrInvalid.With("field", "service")
	}

	return e.service.Enrich(ctx, principal)
}

// Context installs the Enricher's RBAC Service in ctx so rbac ability helpers
// such as Authorize, Require, and the Allow/Collection/Resource/Named policy
// helpers work inside authenticated request flows. Guards wrap their
// handler chain with this when the enricher is enabled.
func (e *Enricher) Context(ctx context.Context) context.Context {
	if e == nil || e.service == nil {
		return ctx
	}

	return WithService(ctx, e.service)
}

func (s *Service) ready() error {
	if s == nil || s.enforcer == nil {
		return ErrInvalid.With("field", "service")
	}

	return nil
}

func validateName(field, value string, allowWildcard bool) error {
	if value == "" || strings.TrimSpace(value) != value {
		return ErrInvalid.With("field", field)
	}

	if strings.Contains(value, "*") {
		if !allowWildcard || value != "*" {
			return ErrInvalid.With("field", field)
		}
	}

	for _, r := range value {
		if r == ',' || unicode.IsSpace(r) || unicode.IsControl(r) {
			return ErrInvalid.With("field", field)
		}
	}

	return nil
}

func validEffect(effect Effect) bool {
	return effect == EffectAllow || effect == EffectDeny
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}

	return false
}

func sortedUnique(values []string) []string {
	if len(values) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))

	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}

		seen[value] = struct{}{}
		out = append(out, value)
	}

	sort.Strings(out)

	return out
}

func deny(action, resource string) *errors.Error {
	return auth.ErrForbidden.With(auth.AttrAction, action, AttrResource, resource)
}
