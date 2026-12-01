package auth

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

// Register wires the auth, session, and profile routes.
func (h *Handler) Register(rg *httpapi.Registrar) {
	rg.Handle(http.MethodGet, "/api/v1/auth/google/login", h.login,
		httpapi.PublicAccess(), httpapi.Options{RateLimit: true, Name: "auth.google.login"})
	rg.Handle(http.MethodGet, "/api/v1/auth/google/callback", h.callback,
		httpapi.PublicAccess(), httpapi.Options{RateLimit: true, Name: "auth.google.callback"})
	rg.Handle(http.MethodPost, "/api/v1/auth/refresh", h.refresh,
		httpapi.RefreshAccess(), httpapi.Options{RateLimit: true, SameOrigin: true, Name: "auth.refresh"})
	rg.Handle(http.MethodPost, "/api/v1/auth/logout", h.logout,
		httpapi.RefreshAccess(), httpapi.Options{RateLimit: true, SameOrigin: true, Name: "auth.logout"})
	rg.Handle(http.MethodGet, "/api/v1/me", h.me,
		httpapi.AuthenticatedAccess(), httpapi.Options{Name: "auth.me"})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	url, cookie, perr := h.svc.LoginURL(r.URL.Query().Get("return_to"))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	http.SetCookie(w, cookie)
	http.Redirect(w, r, url, http.StatusFound)
}

func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	cookieName, _ := CookieNames(h.svc.opts.SecureCookies)
	cookieRaw := ""
	if c, err := r.Cookie(cookieName); err == nil {
		cookieRaw = c.Value
	}
	result, perr := h.svc.Callback(r.Context(), q.Get("code"), q.Get("state"), cookieRaw, h.meta(r))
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

type sessionResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	User        any    `json:"user"`
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	raw := h.refreshCookie(r)
	result, perr := h.svc.Refresh(r.Context(), raw, h.meta(r))
	if perr != nil {
		if perr.Code == problem.CodeRefreshInvalid || perr.Code == problem.CodeRefreshReuseDetected || perr.Code == problem.CodeUserDisabled {
			http.SetCookie(w, ClearRefreshCookie(h.svc.opts.SecureCookies))
		}
		problem.Write(w, r, perr)
		return
	}
	http.SetCookie(w, RefreshCookie(h.svc.opts.SecureCookies, result.RefreshRaw, result.MaxAge))
	httpx.WriteJSON(w, http.StatusOK, sessionResponse{
		AccessToken: result.AccessToken,
		TokenType:   "Bearer",
		ExpiresIn:   result.ExpiresIn,
		User:        result.User.DTO(),
	})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	raw := h.refreshCookie(r)
	if perr := h.svc.Logout(r.Context(), raw, h.meta(r)); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	http.SetCookie(w, ClearRefreshCookie(h.svc.opts.SecureCookies))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p, ok := reqctx.PrincipalFrom(r.Context())
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	id, err := uuid.Parse(p.UserID)
	if err != nil {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	u, perr := h.svc.Profile(r.Context(), id)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	dto := u.DTO()
	httpx.WriteJSON(w, http.StatusOK, dto)
}

func (h *Handler) refreshCookie(r *http.Request) string {
	_, name := CookieNames(h.svc.opts.SecureCookies)
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

func (h *Handler) meta(r *http.Request) Meta {
	return Meta{RequestID: reqctx.RequestID(r.Context()), IP: reqctx.ClientIP(r.Context()), UserAgent: reqctx.UserAgent(r.Context())}
}
