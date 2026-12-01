package candidates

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
	rg.Handle(http.MethodGet, "/api/v1/candidates", h.list, httpapi.Permit(rbac.PermCandidatesRead), httpapi.Options{Name: "candidates.list"})
	rg.Handle(http.MethodPost, "/api/v1/candidates", h.create, httpapi.Permit(rbac.PermCandidatesWrite), httpapi.Options{Name: "candidates.create"})
	rg.Handle(http.MethodGet, "/api/v1/candidates/{candidate_id}", h.get, httpapi.Permit(rbac.PermCandidatesRead), httpapi.Options{Name: "candidates.get"})
	rg.Handle(http.MethodPatch, "/api/v1/candidates/{candidate_id}", h.update, httpapi.Permit(rbac.PermCandidatesWrite), httpapi.Options{Name: "candidates.update"})
	rg.Handle(http.MethodPost, "/api/v1/candidates/{candidate_id}/deactivate", h.deactivate, httpapi.Permit(rbac.PermCandidatesWrite), httpapi.Options{Name: "candidates.deactivate"})
	rg.Handle(http.MethodPost, "/api/v1/candidates/{candidate_id}/activate", h.activate, httpapi.Permit(rbac.PermCandidatesWrite), httpapi.Options{Name: "candidates.activate"})
	rg.Handle(http.MethodPost, "/api/v1/candidates/{candidate_id}/anonymize", h.anonymize, httpapi.Permit(rbac.PermCandidatesAnonymize), httpapi.Options{Name: "candidates.anonymize"})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, errs := validate.ParsePagination(q.Get("page"), q.Get("page_size"), q.Get("q"))
	if e := validate.OneOf("status", q.Get("status"), "ACTIVE", "INACTIVE"); e != nil {
		errs = append(errs, *e)
	}
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	canPII := canReadPII(r)
	rows, total, err := h.svc.List(r.Context(), ListFilter{
		Q: page.Q, Status: q.Get("status"), Page: page.Page, PageSize: page.PageSize, CanPIISearch: canPII,
	})
	if err != nil {
		problem.Write(w, r, problem.AsError(err))
		return
	}
	dtos := make([]DTO, 0, len(rows))
	for _, c := range rows {
		dtos = append(dtos, ToDTO(c, canPII))
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.List[DTO]{Data: dtos, Meta: httpx.Meta(page.Page, page.PageSize, total)})
}

type createRequest struct {
	FullName string  `json:"full_name"`
	Email    string  `json:"email"`
	Phone    *string `json:"phone"`
	Notes    *string `json:"notes"`
}

func (req *createRequest) Validate() []problem.FieldError {
	var errs []problem.FieldError
	name, e := validate.RequiredText("full_name", req.FullName, 2, 150)
	if e != nil {
		errs = append(errs, *e)
	} else {
		req.FullName = name
	}
	email, e := validate.Email("email", req.Email)
	if e != nil {
		errs = append(errs, *e)
	} else {
		req.Email = email
	}
	if req.Phone != nil {
		phone, e := validate.Phone("phone", *req.Phone)
		if e != nil {
			errs = append(errs, *e)
		} else if phone == "" {
			req.Phone = nil
		} else {
			req.Phone = &phone
		}
	}
	if req.Notes != nil {
		if e := validate.OptionalText("notes", *req.Notes, 2000); e != nil {
			errs = append(errs, *e)
		}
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
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	c, perr := h.svc.Create(r.Context(), CreateInput{FullName: req.FullName, Email: req.Email, Phone: req.Phone, Notes: req.Notes}, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, ToDTO(c, canReadPII(r)))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "candidate_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	c, groups, perr := h.svc.Get(r.Context(), id)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, Detail{DTO: ToDTO(c, canReadPII(r)), Groups: groups})
}

type updateRequest struct {
	Version  int     `json:"version"`
	FullName *string `json:"full_name"`
	Email    *string `json:"email"`
	Phone    *string `json:"phone"`
	Notes    *string `json:"notes"`
}

func (req *updateRequest) Validate() []problem.FieldError {
	var errs []problem.FieldError
	if e := validate.IntRange("version", req.Version, 1, 1<<30); e != nil {
		errs = append(errs, *e)
	}
	if req.FullName == nil && req.Email == nil && req.Phone == nil && req.Notes == nil {
		errs = append(errs, validate.Err("body", "REQUIRED", "at least one field must be provided"))
	}
	if req.FullName != nil {
		v, e := validate.RequiredText("full_name", *req.FullName, 2, 150)
		if e != nil {
			errs = append(errs, *e)
		} else {
			*req.FullName = v
		}
	}
	if req.Email != nil {
		v, e := validate.Email("email", *req.Email)
		if e != nil {
			errs = append(errs, *e)
		} else {
			*req.Email = v
		}
	}
	if req.Phone != nil {
		v, e := validate.Phone("phone", *req.Phone)
		if e != nil {
			errs = append(errs, *e)
		} else {
			*req.Phone = v
		}
	}
	if req.Notes != nil {
		if e := validate.OptionalText("notes", *req.Notes, 2000); e != nil {
			errs = append(errs, *e)
		}
	}
	return errs
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "candidate_id")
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
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	c, perr := h.svc.Update(r.Context(), id, UpdateInput(req), actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToDTO(c, canReadPII(r)))
}

func (h *Handler) deactivate(w http.ResponseWriter, r *http.Request) { h.setStatus(w, r, "INACTIVE") }
func (h *Handler) activate(w http.ResponseWriter, r *http.Request)   { h.setStatus(w, r, "ACTIVE") }

func (h *Handler) setStatus(w http.ResponseWriter, r *http.Request, status string) {
	id, perr := httpx.PathUUID(r, "candidate_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	c, perr := h.svc.SetStatus(r.Context(), id, status, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToDTO(c, canReadPII(r)))
}

func (h *Handler) anonymize(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "candidate_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	c, perr := h.svc.Anonymize(r.Context(), id, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToDTO(c, canReadPII(r)))
}

func canReadPII(r *http.Request) bool {
	p, ok := reqctx.PrincipalFrom(r.Context())
	if !ok {
		return false
	}
	return rbac.Has(p.Role, rbac.PermCandidatesReadPII)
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
