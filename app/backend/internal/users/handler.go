package users

import (
	"net/http"

	"assessmentlab/internal/platform/httpapi"
	"assessmentlab/internal/platform/httpx"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/rbac"
	"assessmentlab/internal/platform/validate"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register wires the users-management routes.
func (h *Handler) Register(rg *httpapi.Registrar) {
	rg.Handle(http.MethodGet, "/api/v1/users", h.list, httpapi.Permit(rbac.PermUsersManage), httpapi.Options{Name: "users.list"})
	rg.Handle(http.MethodPost, "/api/v1/users/invitations", h.invite, httpapi.Permit(rbac.PermUsersManage), httpapi.Options{Name: "users.invite"})
	rg.Handle(http.MethodPatch, "/api/v1/users/{user_id}", h.update, httpapi.Permit(rbac.PermUsersManage), httpapi.Options{Name: "users.update"})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, errs := validate.ParsePagination(q.Get("page"), q.Get("page_size"), q.Get("q"))
	if e := validate.OneOf("role", q.Get("role"), "SUPER_ADMIN", "ADMIN", "VIEWER"); e != nil {
		errs = append(errs, *e)
	}
	if e := validate.OneOf("status", q.Get("status"), "INVITED", "ACTIVE", "DISABLED"); e != nil {
		errs = append(errs, *e)
	}
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	rows, total, err := h.svc.List(r.Context(), ListFilter{
		Q: page.Q, Role: q.Get("role"), Status: q.Get("status"), Page: page.Page, PageSize: page.PageSize,
	})
	if err != nil {
		problem.Write(w, r, problem.AsError(err))
		return
	}
	dtos := make([]DTO, 0, len(rows))
	for _, u := range rows {
		dtos = append(dtos, u.DTO())
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.List[DTO]{Data: dtos, Meta: httpx.Meta(page.Page, page.PageSize, total)})
}

type inviteRequest struct {
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
}

func (req *inviteRequest) Validate() []problem.FieldError {
	var errs []problem.FieldError
	email, e := validate.Email("email", req.Email)
	if e != nil {
		errs = append(errs, *e)
	} else {
		req.Email = email
	}
	name, e := validate.RequiredText("full_name", req.FullName, 1, 150)
	if e != nil {
		errs = append(errs, *e)
	} else {
		req.FullName = name
	}
	if e := validate.RequiredOneOf("role", req.Role, "SUPER_ADMIN", "ADMIN", "VIEWER"); e != nil {
		errs = append(errs, *e)
	}
	return errs
}

func (h *Handler) invite(w http.ResponseWriter, r *http.Request) {
	var req inviteRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	if errs := req.Validate(); len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	actor, ok := ActorFrom(r.Context())
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	u, perr := h.svc.Invite(r.Context(), CreateInput{Email: req.Email, FullName: req.FullName, Role: req.Role}, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, u.DTO())
}

type updateRequest struct {
	FullName *string `json:"full_name"`
	Role     *string `json:"role"`
	Status   *string `json:"status"`
}

func (req *updateRequest) Validate() []problem.FieldError {
	var errs []problem.FieldError
	if req.FullName == nil && req.Role == nil && req.Status == nil {
		errs = append(errs, validate.Err("body", "REQUIRED", "at least one of full_name, role, or status is required"))
	}
	if req.FullName != nil {
		v, e := validate.RequiredText("full_name", *req.FullName, 1, 150)
		if e != nil {
			errs = append(errs, *e)
		} else {
			*req.FullName = v
		}
	}
	if req.Role != nil {
		if e := validate.RequiredOneOf("role", *req.Role, "SUPER_ADMIN", "ADMIN", "VIEWER"); e != nil {
			errs = append(errs, *e)
		}
	}
	if req.Status != nil {
		if e := validate.RequiredOneOf("status", *req.Status, "ACTIVE", "DISABLED"); e != nil {
			errs = append(errs, *e)
		}
	}
	return errs
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "user_id")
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
	actor, ok := ActorFrom(r.Context())
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	u, perr := h.svc.Update(r.Context(), id, UpdateInput(req), actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, u.DTO())
}
