package analytics

import (
	"net/http"

	"github.com/google/uuid"

	"assessmentlab/internal/platform/httpapi"
	"assessmentlab/internal/platform/httpx"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/rbac"
	"assessmentlab/internal/platform/reqctx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Register(rg *httpapi.Registrar) {
	rg.Handle(http.MethodGet, "/api/v1/groups/{group_id}/analytics", h.analytics,
		httpapi.Permit(rbac.PermAnalyticsRead), httpapi.Options{Name: "analytics.group"})
	rg.Handle(http.MethodGet, "/api/v1/groups/{group_id}/results/export", h.export,
		httpapi.Permit(rbac.PermExportsRun), httpapi.Options{Name: "results.export"})
	rg.Handle(http.MethodPost, "/api/v1/groups/{group_id}/results/webhook", h.webhook,
		httpapi.Permit(rbac.PermExportsRun), httpapi.Options{Name: "results.webhook"})
}

func (h *Handler) analytics(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	out, perr := h.svc.Analytics(r.Context(), id)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	includePII := r.URL.Query().Get("include_pii") == "true"
	canPII := hasPermission(r, rbac.PermCandidatesReadPII)
	if includePII && !canPII {
		problem.Write(w, r, problem.New(problem.CodeForbidden, "candidates.read_pii is required for raw PII"))
		return
	}
	rows, perr := h.svc.Results(r.Context(), id, includePII, canPII)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	if perr := h.svc.AuditExport(r.Context(), actor, id, includePII, MetaFrom(r.Context())); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="group-`+id.String()+`-results.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(CSV(rows)))
}

type webhookRequest struct {
	IncludePII bool `json:"include_pii"`
}

func (h *Handler) webhook(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	var req webhookRequest
	if r.ContentLength != 0 {
		if perr := httpx.DecodeJSON(r, &req); perr != nil {
			problem.Write(w, r, perr)
			return
		}
	}
	canPII := hasPermission(r, rbac.PermCandidatesReadPII)
	if req.IncludePII && !canPII {
		problem.Write(w, r, problem.New(problem.CodeForbidden, "candidates.read_pii is required for raw PII"))
		return
	}
	outboxID, perr := h.svc.QueueWebhook(r.Context(), actor, id, req.IncludePII, canPII, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"id": outboxID, "status": "PENDING"})
}

func actorID(r *http.Request) (uuid.UUID, bool) {
	p, ok := reqctx.PrincipalFrom(r.Context())
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(p.UserID)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func hasPermission(r *http.Request, perm rbac.Permission) bool {
	p, ok := reqctx.PrincipalFrom(r.Context())
	return ok && rbac.Has(p.Role, perm)
}
