package categories

import (
	"net/http"

	"github.com/google/uuid"

	"assessmentlab/internal/platform/httpapi"
	"assessmentlab/internal/platform/httpx"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/rbac"
	"assessmentlab/internal/platform/reqctx"
	"assessmentlab/internal/platform/validate"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Register(rg *httpapi.Registrar) {
	rg.Handle(http.MethodGet, "/api/v1/categories", h.list, httpapi.Permit(rbac.PermGroupsRead), httpapi.Options{Name: "categories.list"})
	rg.Handle(http.MethodPost, "/api/v1/categories", h.create, httpapi.Permit(rbac.PermCategoriesManage), httpapi.Options{Name: "categories.create"})
	rg.Handle(http.MethodPatch, "/api/v1/categories/{category_id}", h.update, httpapi.Permit(rbac.PermCategoriesManage), httpapi.Options{Name: "categories.update"})
}

type listResponse struct {
	Data []DTO `json:"data"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if e := validate.OneOf("status", status, "ACTIVE", "INACTIVE"); e != nil {
		problem.Write(w, r, httpx.ValidationError(*e))
		return
	}
	items, perr := h.svc.List(r.Context(), status)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, listResponse{Data: items})
}

type createRequest struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	dto, perr := h.svc.Create(r.Context(), req.Code, req.Name, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto)
}

type updateRequest struct {
	Name   *string `json:"name"`
	Status *string `json:"status"`
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "category_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req updateRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	dto, perr := h.svc.Update(r.Context(), id, UpdateInput{Name: req.Name, Status: req.Status}, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto)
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
