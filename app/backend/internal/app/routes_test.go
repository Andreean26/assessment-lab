package app

import (
	"net/http"
	"testing"

	"github.com/gorilla/mux"

	"assessmentlab/internal/analytics"
	"assessmentlab/internal/attempts"
	"assessmentlab/internal/audit"
	"assessmentlab/internal/auth"
	"assessmentlab/internal/candidates"
	"assessmentlab/internal/categories"
	"assessmentlab/internal/divisions"
	"assessmentlab/internal/groups"
	"assessmentlab/internal/media"
	"assessmentlab/internal/platform/httpapi"
	"assessmentlab/internal/platform/rbac"
	"assessmentlab/internal/portal"
	"assessmentlab/internal/questions"
	"assessmentlab/internal/users"
)

func passThrough(next http.Handler) http.Handler { return next }

func stubMiddlewares() httpapi.Middlewares {
	return httpapi.Middlewares{
		Authenticate: passThrough,
		Require: func(rbac.Permission) func(http.Handler) http.Handler {
			return passThrough
		},
		RateLimit:  passThrough,
		SameOrigin: passThrough,
		Candidate:  passThrough,
	}
}

func TestRouteInventoryHasPolicyForEveryRoute(t *testing.T) {
	cases := []struct {
		name      string
		withMedia bool
		want      int
	}{
		{"without media routes", false, 76},
		{"with media routes", true, 78},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := mux.NewRouter()
			rg := httpapi.New(router, stubMiddlewares())
			handlers := routeHandlers{
				auth:       auth.NewHandler(nil),
				users:      users.NewHandler(nil),
				divisions:  divisions.NewHandler(nil),
				candidates: candidates.NewHandler(nil),
				questions:  questions.NewHandler(nil),
				groups:     groups.NewHandler(nil),
				audit:      audit.NewHandler(nil),
				categories: categories.NewHandler(nil),
				portal:     portal.NewHandler(nil),
				attempts:   attempts.NewHandler(nil),
				analytics:  analytics.NewHandler(nil),
			}
			if tc.withMedia {
				handlers.media = media.NewHandler(nil, 0)
			}
			registerModuleRoutes(rg, handlers)
			registerProbes(rg, func(http.ResponseWriter, *http.Request) {}, func(http.ResponseWriter, *http.Request) {})

			if err := rg.Validate(); err != nil {
				t.Fatal(err)
			}
			if got := len(rg.Routes()); got != tc.want+2 {
				t.Fatalf("registered %d routes, want %d", got, tc.want+2)
			} else {
				t.Logf("registered %d routes, all with an explicit access policy", got)
			}
			for _, route := range rg.Routes() {
				switch route.Access.Kind {
				case httpapi.Public, httpapi.Authenticated, httpapi.RefreshCookie, httpapi.CandidateSession:
				case httpapi.Permission:
					if !rbac.KnownPermission(route.Access.Permission) {
						t.Errorf("%s %s uses unknown permission %q", route.Method, route.Path, route.Access.Permission)
					}
				default:
					t.Errorf("%s %s has unknown access kind", route.Method, route.Path)
				}
			}
		})
	}
}

func TestRouteInventoryFailsClosedWithoutPolicy(t *testing.T) {
	router := mux.NewRouter()
	rg := httpapi.New(router, stubMiddlewares())
	router.Handle("/api/v1/forgotten", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).Methods(http.MethodGet)
	if err := rg.Validate(); err == nil {
		t.Fatal("expected validation failure for an ungoverned route")
	}
}
