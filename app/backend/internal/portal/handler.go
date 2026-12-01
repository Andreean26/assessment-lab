package portal

import (
	"net/http"

	"github.com/google/uuid"

	"assessmentlab/internal/platform/httpapi"
	"assessmentlab/internal/platform/httpx"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/reqctx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Authenticate is the candidate_session middleware.
func (s *Service) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, _ := CookieNames(s.opts.SecureCookies)
		raw := ""
		if c, err := r.Cookie(name); err == nil {
			raw = c.Value
		}
		candidate, perr := s.VerifyCookie(r.Context(), raw)
		if perr != nil {
			problem.Write(w, r, perr)
			return
		}
		next.ServeHTTP(w, r.WithContext(reqctx.WithCandidate(r.Context(), candidate)))
	})
}

func (h *Handler) Register(rg *httpapi.Registrar) {
	rg.Handle(http.MethodGet, "/api/v1/portal/auth/google/login", h.login,
		httpapi.PublicAccess(), httpapi.Options{RateLimit: true, Name: "portal.auth.login"})
	rg.Handle(http.MethodGet, "/api/v1/portal/auth/google/callback", h.callback,
		httpapi.PublicAccess(), httpapi.Options{RateLimit: true, Name: "portal.auth.callback"})
	rg.Handle(http.MethodPost, "/api/v1/portal/auth/logout", h.logout,
		httpapi.CandidateAccess(), httpapi.Options{SameOrigin: true, Name: "portal.auth.logout"})
	rg.Handle(http.MethodGet, "/api/v1/portal/me", h.me,
		httpapi.CandidateAccess(), httpapi.Options{Name: "portal.me"})
	rg.Handle(http.MethodGet, "/api/v1/portal/exams", h.exams,
		httpapi.CandidateAccess(), httpapi.Options{Name: "portal.exams"})
	rg.Handle(http.MethodGet, "/api/v1/portal/groups/{group_id}/agreement", h.agreement,
		httpapi.CandidateAccess(), httpapi.Options{Name: "portal.agreement.get"})
	rg.Handle(http.MethodPost, "/api/v1/portal/groups/{group_id}/agreement", h.acceptAgreement,
		httpapi.CandidateAccess(), httpapi.Options{SameOrigin: true, Name: "portal.agreement.accept"})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	url, cookie, perr := h.svc.LoginURL()
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	http.SetCookie(w, cookie)
	http.Redirect(w, r, url, http.StatusFound)
}

func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	_, oauthName := CookieNames(h.svc.opts.SecureCookies)
	raw := ""
	if c, err := r.Cookie(oauthName); err == nil {
		raw = c.Value
	}
	q := r.URL.Query()
	result, perr := h.svc.Callback(r.Context(), q.Get("code"), q.Get("state"), raw, MetaFrom(r.Context()))
	if perr != nil {
		http.SetCookie(w, ClearOAuthCookie(h.svc.opts.SecureCookies))
		problem.Write(w, r, perr)
		return
	}
	for _, c := range result.Cookies {
		http.SetCookie(w, c)
	}
	http.Redirect(w, r, result.Redirect, http.StatusFound)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if id, ok := candidateID(r); ok {
		h.svc.Logout(r.Context(), id, MetaFrom(r.Context()))
	}
	http.SetCookie(w, ClearSessionCookie(h.svc.opts.SecureCookies))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	id, ok := candidateID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeExamSessionInvalid, "portal session is missing"))
		return
	}
	c, _ := reqctx.CandidateFrom(r.Context())
	out, perr := h.svc.Me(r.Context(), id, c.ExpiresAt)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) exams(w http.ResponseWriter, r *http.Request) {
	id, ok := candidateID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeExamSessionInvalid, "portal session is missing"))
		return
	}
	out, perr := h.svc.Exams(r.Context(), id)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) agreement(w http.ResponseWriter, r *http.Request) {
	candidate, ok := candidateID(r)
	groupID, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeExamSessionInvalid, "portal session is missing"))
		return
	}
	out, perr := h.svc.Agreement(r.Context(), candidate, groupID)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type acceptRequest struct {
	RulesVersionHash string `json:"rules_version_hash"`
	IsUnderstood     bool   `json:"is_understood"`
}

func (h *Handler) acceptAgreement(w http.ResponseWriter, r *http.Request) {
	candidate, ok := candidateID(r)
	groupID, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeExamSessionInvalid, "portal session is missing"))
		return
	}
	var req acceptRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	out, created, perr := h.svc.AcceptAgreement(r.Context(), candidate, groupID, req.RulesVersionHash, req.IsUnderstood, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, out)
}

func candidateID(r *http.Request) (uuid.UUID, bool) {
	return CandidateIDFrom(r.Context())
}
