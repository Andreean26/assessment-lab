package divisions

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
	rg.Handle(http.MethodGet, "/api/v1/divisions", h.list, httpapi.Permit(rbac.PermDivisionsRead), httpapi.Options{Name: "divisions.list"})
	rg.Handle(http.MethodPost, "/api/v1/divisions", h.create, httpapi.Permit(rbac.PermDivisionsManage), httpapi.Options{Name: "divisions.create"})
	rg.Handle(http.MethodPatch, "/api/v1/divisions/{division_id}", h.update, httpapi.Permit(rbac.PermDivisionsManage), httpapi.Options{Name: "divisions.update"})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if e := validate.OneOf("status", status, "ACTIVE", "INACTIVE"); e != nil {
		problem.Write(w, r, httpx.ValidationError(*e))
		return
	}
	rows, err := h.svc.List(r.Context(), status)
	if err != nil {
		problem.Write(w, r, problem.AsError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": rows})
}

type createRequest struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

func (req *createRequest) Validate() []problem.FieldError {
	var errs []problem.FieldError
	code, e := validate.DivisionCode("code", req.Code)
	if e != nil {
		errs = append(errs, *e)
	} else {
		req.Code = code
	}
	name, e := validate.RequiredText("name", req.Name, 2, 100)
	if e != nil {
		errs = append(errs, *e)
	} else {
		req.Name = name
	}
	return errs
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	if errs := req.Validate(); len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	actor, ok := actorFrom(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	d, perr := h.svc.Create(r.Context(), req.Code, req.Name, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, d)
}

type updateRequest struct {
	Name   *string `json:"name"`
	Status *string `json:"status"`
}

func (req *updateRequest) Validate() []problem.FieldError {
	var errs []problem.FieldError
	if req.Name == nil && req.Status == nil {
		errs = append(errs, validate.Err("body", "REQUIRED", "at least one of name or status is required"))
	}
	if req.Name != nil {
		v, e := validate.RequiredText("name", *req.Name, 2, 100)
		if e != nil {
			errs = append(errs, *e)
		} else {
			*req.Name = v
		}
	}
	if req.Status != nil {
		if e := validate.RequiredOneOf("status", *req.Status, "ACTIVE", "INACTIVE"); e != nil {
			errs = append(errs, *e)
		}
	}
	return errs
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "division_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req updateRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	if errs := req.Validate(); len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	actor, ok := actorFrom(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	d, perr := h.svc.Update(r.Context(), id, req.Name, req.Status, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d)
}

func actorFrom(r *http.Request) (uuid.UUID, bool) {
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
