// Package httpapi registers routes together with their access policy. Startup
// fails if any registered route lacks a policy, so authorization cannot be
// forgotten.
package httpapi

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/gorilla/mux"

	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/rbac"
)

// AccessKind describes how a route is protected.
type AccessKind int

const (
	// Public routes are probes and the OIDC login/callback endpoints.
	Public AccessKind = iota
	// Authenticated requires a valid access token but no specific permission.
	Authenticated
	// RefreshCookie requires the HttpOnly refresh cookie plus same-origin
	// checks instead of a bearer token.
	RefreshCookie
	// Permission requires authentication and a permission from the matrix.
	Permission
	// CandidateSession requires the portal cap_portal cookie. It never accepts
	// a Back Office bearer token (different audience and path).
	CandidateSession
)

// Access is a route's declared policy.
type Access struct {
	Kind       AccessKind
	Permission rbac.Permission
}

func PublicAccess() Access            { return Access{Kind: Public} }
func AuthenticatedAccess() Access     { return Access{Kind: Authenticated} }
func RefreshAccess() Access           { return Access{Kind: RefreshCookie} }
func Permit(p rbac.Permission) Access { return Access{Kind: Permission, Permission: p} }

// CandidateAccess requires a valid portal session and no internal permission.
func CandidateAccess() Access { return Access{Kind: CandidateSession} }

// Options controls per-route middleware.
type Options struct {
	RateLimit  bool
	SameOrigin bool
	Name       string
}

// Middlewares are supplied by the app wiring.
type Middlewares struct {
	Authenticate func(http.Handler) http.Handler
	Require      func(rbac.Permission) func(http.Handler) http.Handler
	RateLimit    func(http.Handler) http.Handler
	SameOrigin   func(http.Handler) http.Handler
	Candidate    func(http.Handler) http.Handler
}

// Route is one registered endpoint.
type Route struct {
	Method string
	Path   string
	Name   string
	Access Access
	regex  *regexp.Regexp
	key    string
}

// Registrar owns the root router and the route policy table.
type Registrar struct {
	router *mux.Router
	mw     Middlewares
	routes []Route
	byKey  map[string]Route
}

func New(router *mux.Router, mw Middlewares) *Registrar {
	return &Registrar{router: router, mw: mw, byKey: make(map[string]Route)}
}

// Handle registers a route with an explicit access policy.
func (rg *Registrar) Handle(method, path string, h http.HandlerFunc, access Access, opts Options) {
	method = strings.ToUpper(method)
	key := method + " " + path

	tmp := mux.NewRouter()
	rexRaw, err := tmp.NewRoute().Path(path).GetPathRegexp()
	if err != nil {
		panic("httpapi: invalid route pattern " + path + ": " + err.Error())
	}
	rex := regexp.MustCompile(rexRaw)

	var handler http.Handler = h
	// Applied in reverse of execution order: permission, auth, same origin,
	// rate limit; the outermost is the rate limiter.
	if access.Kind == Permission {
		handler = rg.mw.Require(access.Permission)(handler)
	}
	if access.Kind == Permission || access.Kind == Authenticated {
		handler = rg.mw.Authenticate(handler)
	}
	if access.Kind == CandidateSession {
		handler = rg.mw.Candidate(handler)
	}
	if opts.SameOrigin {
		handler = rg.mw.SameOrigin(handler)
	}
	if opts.RateLimit {
		handler = rg.mw.RateLimit(handler)
	}

	route := rg.router.Handle(path, handler).Methods(method)
	if opts.Name != "" {
		route.Name(opts.Name)
	}
	rg.routes = append(rg.routes, Route{
		Method: method, Path: path, Name: opts.Name, Access: access, regex: rex, key: key,
	})
	rg.byKey[key] = rg.routes[len(rg.routes)-1]
}

// Routes returns a copy of the policy table.
func (rg *Registrar) Routes() []Route {
	out := make([]Route, len(rg.routes))
	copy(out, rg.routes)
	return out
}

// Validate walks the live router and rejects routes without a policy or
// policies without a route. Call it once after all modules register.
func (rg *Registrar) Validate() error {
	seen := make(map[string]struct{}, len(rg.routes))
	var problems []string
	err := rg.router.Walk(func(route *mux.Route, _ *mux.Router, _ []*mux.Route) error {
		path, err := route.GetPathTemplate()
		if err != nil {
			return nil
		}
		methods, err := route.GetMethods()
		if err != nil || len(methods) == 0 {
			return nil
		}
		for _, method := range methods {
			key := method + " " + path
			if _, ok := rg.byKey[key]; !ok {
				problems = append(problems, fmt.Sprintf("route %s has no access policy", key))
			}
			seen[key] = struct{}{}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("walk router: %w", err)
	}
	for key := range rg.byKey {
		if _, ok := seen[key]; !ok {
			problems = append(problems, fmt.Sprintf("policy %s has no registered route", key))
		}
	}
	for _, r := range rg.routes {
		if r.Access.Kind == Permission && !rbac.KnownPermission(r.Access.Permission) {
			problems = append(problems, fmt.Sprintf("route %s %s uses unknown permission %q", r.Method, r.Path, r.Access.Permission))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("route policy validation failed: %s", strings.Join(problems, "; "))
	}
	return nil
}

// MethodNotAllowed reports 405 with an Allow header computed from registered
// routes for the same path.
func (rg *Registrar) MethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	allowed := make([]string, 0, 4)
	for _, route := range rg.routes {
		if route.regex.MatchString(r.URL.Path) {
			allowed = append(allowed, route.Method)
		}
	}
	if len(allowed) > 0 {
		w.Header().Set("Allow", strings.Join(allowed, ", "))
	}
	problem.WriteStatus(w, r, problem.CodeMethodNotAllowed)
}

// NotFound reports 404 for unknown and non-canonical paths.
func (rg *Registrar) NotFound(w http.ResponseWriter, r *http.Request) {
	problem.WriteStatus(w, r, problem.CodeNotFound)
}
