package audit

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"assessmentlab/internal/platform/httpapi"
	"assessmentlab/internal/platform/httpx"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/rbac"
	"assessmentlab/internal/platform/validate"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register wires GET /api/v1/audit-logs (audit.read, SUPER_ADMIN only).
func (h *Handler) Register(rg *httpapi.Registrar) {
	rg.Handle(http.MethodGet, "/api/v1/audit-logs", h.list, httpapi.Permit(rbac.PermAuditRead), httpapi.Options{Name: "audit.list"})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, errs := validate.ParsePagination(q.Get("page"), q.Get("page_size"), "")
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	f := Filter{
		Action:     strings.TrimSpace(q.Get("action")),
		EntityType: strings.TrimSpace(q.Get("entity_type")),
		EntityID:   strings.TrimSpace(q.Get("entity_id")),
		Actor:      strings.TrimSpace(q.Get("actor")),
		Page:       page.Page,
		PageSize:   page.PageSize,
	}
	if v := strings.TrimSpace(q.Get("actor_user_id")); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			problem.Write(w, r, httpx.ValidationError(validate.Err("actor_user_id", "INVALID_UUID", "actor_user_id must be a valid UUID")))
			return
		}
		f.ActorUserID = &id
	}
	fromRaw := firstNonEmpty(q.Get("start_at"), q.Get("from"))
	toRaw := firstNonEmpty(q.Get("end_at"), q.Get("to"))
	from, verr := validate.Time("start_at", fromRaw)
	if verr != nil {
		problem.Write(w, r, httpx.ValidationError(*verr))
		return
	}
	to, verr := validate.Time("end_at", toRaw)
	if verr != nil {
		problem.Write(w, r, httpx.ValidationError(*verr))
		return
	}
	f.From, f.To = from, to
	if f.From != nil && f.To != nil && !f.To.After(*f.From) {
		problem.Write(w, r, httpx.ValidationError(validate.Err("end_at", "INVALID_RANGE", "end_at must be after start_at")))
		return
	}

	items, total, err := h.svc.List(r.Context(), f)
	if err != nil {
		problem.Write(w, r, problem.AsError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.List[Item]{Data: items, Meta: httpx.Meta(page.Page, page.PageSize, total)})
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
