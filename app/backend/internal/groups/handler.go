package groups

import (
	"net/http"
	"time"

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
	rg.Handle(http.MethodGet, "/api/v1/groups", h.list, httpapi.Permit(rbac.PermGroupsRead), httpapi.Options{Name: "groups.list"})
	rg.Handle(http.MethodPost, "/api/v1/groups", h.create, httpapi.Permit(rbac.PermGroupsWrite), httpapi.Options{Name: "groups.create"})
	rg.Handle(http.MethodGet, "/api/v1/groups/{group_id}", h.get, httpapi.Permit(rbac.PermGroupsRead), httpapi.Options{Name: "groups.get"})
	rg.Handle(http.MethodPatch, "/api/v1/groups/{group_id}", h.update, httpapi.Permit(rbac.PermGroupsWrite), httpapi.Options{Name: "groups.update"})
	rg.Handle(http.MethodDelete, "/api/v1/groups/{group_id}", h.delete, httpapi.Permit(rbac.PermGroupsWrite), httpapi.Options{Name: "groups.delete"})
	rg.Handle(http.MethodPost, "/api/v1/groups/{group_id}/publish", h.publish, httpapi.Permit(rbac.PermGroupsPublish), httpapi.Options{Name: "groups.publish"})
	rg.Handle(http.MethodPost, "/api/v1/groups/{group_id}/unpublish", h.unpublish, httpapi.Permit(rbac.PermGroupsPublish), httpapi.Options{Name: "groups.unpublish"})
	rg.Handle(http.MethodPost, "/api/v1/groups/{group_id}/close", h.close, httpapi.Permit(rbac.PermGroupsPublish), httpapi.Options{Name: "groups.close"})
	rg.Handle(http.MethodPost, "/api/v1/groups/{group_id}/archive", h.archive, httpapi.Permit(rbac.PermGroupsPublish), httpapi.Options{Name: "groups.archive"})
	rg.Handle(http.MethodGet, "/api/v1/groups/{group_id}/candidates", h.listCandidates, httpapi.Permit(rbac.PermGroupsRead), httpapi.Options{Name: "groups.candidates.list"})
	rg.Handle(http.MethodPost, "/api/v1/groups/{group_id}/candidates", h.addCandidates, httpapi.Permit(rbac.PermGroupsWrite), httpapi.Options{Name: "groups.candidates.add"})
	rg.Handle(http.MethodDelete, "/api/v1/groups/{group_id}/candidates/{candidate_id}", h.removeCandidate, httpapi.Permit(rbac.PermGroupsWrite), httpapi.Options{Name: "groups.candidates.remove"})
	rg.Handle(http.MethodGet, "/api/v1/groups/{group_id}/questions", h.listQuestions, httpapi.Permit(rbac.PermGroupsRead), httpapi.Options{Name: "groups.questions.list"})
	rg.Handle(http.MethodPost, "/api/v1/groups/{group_id}/questions", h.addQuestions, httpapi.Permit(rbac.PermGroupsWrite), httpapi.Options{Name: "groups.questions.add"})
	rg.Handle(http.MethodPut, "/api/v1/groups/{group_id}/questions/order", h.reorder, httpapi.Permit(rbac.PermGroupsWrite), httpapi.Options{Name: "groups.questions.reorder"})
	rg.Handle(http.MethodDelete, "/api/v1/groups/{group_id}/questions/{question_id}", h.removeQuestion, httpapi.Permit(rbac.PermGroupsWrite), httpapi.Options{Name: "groups.questions.remove"})
	rg.Handle(http.MethodGet, "/api/v1/groups/{group_id}/sections", h.listSections, httpapi.Permit(rbac.PermGroupsRead), httpapi.Options{Name: "groups.sections.list"})
	rg.Handle(http.MethodPut, "/api/v1/groups/{group_id}/sections", h.replaceSections, httpapi.Permit(rbac.PermGroupsWrite), httpapi.Options{Name: "groups.sections.replace"})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, errs := validate.ParsePagination(q.Get("page"), q.Get("page_size"), q.Get("q"))
	if e := validate.OneOf("status", q.Get("status"), "DRAFT", "PUBLISHED", "ARCHIVED"); e != nil {
		errs = append(errs, *e)
	}
	if e := validate.OneOf("phase", q.Get("phase"), "UPCOMING", "ONGOING", "ENDED"); e != nil {
		errs = append(errs, *e)
	}
	var divisionID *uuid.UUID
	if raw := q.Get("division_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			errs = append(errs, validate.Err("division_id", "INVALID_UUID", "division_id must be a valid UUID"))
		} else {
			divisionID = &id
		}
	}
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	items, total, err := h.svc.List(r.Context(), ListFilter{
		Q: page.Q, DivisionID: divisionID, Status: q.Get("status"), Phase: q.Get("phase"),
		Page: page.Page, PageSize: page.PageSize,
	})
	if err != nil {
		problem.Write(w, r, problem.AsError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.List[DTO]{Data: items, Meta: httpx.Meta(page.Page, page.PageSize, total)})
}

type createRequest struct {
	DivisionID  string  `json:"division_id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	StartAt     string  `json:"start_at"`
	EndAt       string  `json:"end_at"`
}

func (req *createRequest) validate() (CreateInput, []problem.FieldError) {
	var in CreateInput
	var errs []problem.FieldError
	id, err := uuid.Parse(req.DivisionID)
	if err != nil {
		errs = append(errs, validate.Err("division_id", "INVALID_UUID", "division_id must be a valid UUID"))
	} else {
		in.DivisionID = id
	}
	name, e := validate.RequiredText("name", req.Name, 3, 150)
	if e != nil {
		errs = append(errs, *e)
	} else {
		in.Name = name
	}
	if req.Description != nil {
		if e := validate.OptionalText("description", *req.Description, 2000); e != nil {
			errs = append(errs, *e)
		} else {
			in.Description = req.Description
		}
	}
	start, e := validate.Time("start_at", req.StartAt)
	if e != nil {
		errs = append(errs, *e)
	} else {
		in.StartAt = start
	}
	end, e := validate.Time("end_at", req.EndAt)
	if e != nil {
		errs = append(errs, *e)
	} else {
		in.EndAt = end
	}
	if in.StartAt != nil && in.EndAt != nil && !in.EndAt.After(*in.StartAt) {
		errs = append(errs, validate.Err("end_at", "INVALID_RANGE", "end_at must be after start_at"))
	}
	return in, errs
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	in, errs := req.validate()
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	dto, perr := h.svc.Create(r.Context(), in, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	dto, perr := h.svc.Get(r.Context(), id)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto)
}

type updateRequest struct {
	Version     int     `json:"version"`
	Name        *string `json:"name"`
	Description *string `json:"description"`
	DivisionID  *string `json:"division_id"`
	StartAt     *string `json:"start_at"`
	EndAt       *string `json:"end_at"`

	DurationMinutes      Optional[int]       `json:"duration_minutes"`
	PassThresholdPercent Optional[int]       `json:"pass_threshold_percent"`
	ScoreVisibility      Optional[string]    `json:"score_visibility"`
	LatestStartAt        Optional[time.Time] `json:"latest_start_at"`
	ProctoringLevel      Optional[string]    `json:"proctoring_level"`
	ViolationThreshold   Optional[int]       `json:"violation_threshold"`
	ViolationAction      Optional[string]    `json:"violation_action"`
}

func (req *updateRequest) validate() (UpdateInput, []problem.FieldError) {
	var in UpdateInput
	var errs []problem.FieldError
	if e := validate.IntRange("version", req.Version, 1, 1<<30); e != nil {
		errs = append(errs, *e)
	}
	in.Version = req.Version
	if req.Name == nil && req.Description == nil && req.DivisionID == nil && req.StartAt == nil && req.EndAt == nil &&
		!req.DurationMinutes.Set && !req.PassThresholdPercent.Set && !req.ScoreVisibility.Set &&
		!req.LatestStartAt.Set && !req.ProctoringLevel.Set && !req.ViolationThreshold.Set && !req.ViolationAction.Set {
		errs = append(errs, validate.Err("body", "REQUIRED", "at least one field must be provided"))
	}
	if req.Name != nil {
		v, e := validate.RequiredText("name", *req.Name, 3, 150)
		if e != nil {
			errs = append(errs, *e)
		} else {
			req.Name = &v
		}
		in.Name = req.Name
	}
	if req.Description != nil {
		if e := validate.OptionalText("description", *req.Description, 2000); e != nil {
			errs = append(errs, *e)
		}
		in.Description = req.Description
	}
	if req.DivisionID != nil {
		id, err := uuid.Parse(*req.DivisionID)
		if err != nil {
			errs = append(errs, validate.Err("division_id", "INVALID_UUID", "division_id must be a valid UUID"))
		} else {
			in.DivisionID = &id
		}
	}
	if req.StartAt != nil {
		t, e := validate.Time("start_at", *req.StartAt)
		if e != nil {
			errs = append(errs, *e)
		} else {
			in.StartAt = t
		}
	}
	if req.EndAt != nil {
		t, e := validate.Time("end_at", *req.EndAt)
		if e != nil {
			errs = append(errs, *e)
		} else {
			in.EndAt = t
		}
	}
	in.DurationMinutes = req.DurationMinutes
	in.PassThresholdPercent = req.PassThresholdPercent
	in.ScoreVisibility = req.ScoreVisibility
	in.LatestStartAt = req.LatestStartAt
	in.ProctoringLevel = req.ProctoringLevel
	in.ViolationThreshold = req.ViolationThreshold
	in.ViolationAction = req.ViolationAction
	return in, errs
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req updateRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	in, errs := req.validate()
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	dto, perr := h.svc.Update(r.Context(), id, in, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto)
}

type versionRequest struct {
	Version int `json:"version"`
}

type closeRequest struct {
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}

func (h *Handler) publish(w http.ResponseWriter, r *http.Request) {
	h.versioned(w, r, func(id uuid.UUID, version int, actor uuid.UUID) (DTO, *problem.Error) {
		return h.svc.Publish(r.Context(), id, version, actor, MetaFrom(r.Context()))
	})
}

func (h *Handler) unpublish(w http.ResponseWriter, r *http.Request) {
	h.versioned(w, r, func(id uuid.UUID, version int, actor uuid.UUID) (DTO, *problem.Error) {
		return h.svc.Unpublish(r.Context(), id, version, actor, MetaFrom(r.Context()))
	})
}

func (h *Handler) archive(w http.ResponseWriter, r *http.Request) {
	h.versioned(w, r, func(id uuid.UUID, version int, actor uuid.UUID) (DTO, *problem.Error) {
		return h.svc.Archive(r.Context(), id, version, actor, MetaFrom(r.Context()))
	})
}

func (h *Handler) versioned(w http.ResponseWriter, r *http.Request, fn func(uuid.UUID, int, uuid.UUID) (DTO, *problem.Error)) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req versionRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	if e := validate.IntRange("version", req.Version, 1, 1<<30); e != nil {
		problem.Write(w, r, httpx.ValidationError(*e))
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	dto, perr := fn(id, req.Version, actor)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto)
}

func (h *Handler) close(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req closeRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var errs []problem.FieldError
	if e := validate.IntRange("version", req.Version, 1, 1<<30); e != nil {
		errs = append(errs, *e)
	}
	reason, e := validate.RequiredText("reason", req.Reason, 5, 500)
	if e != nil {
		errs = append(errs, *e)
	}
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	dto, perr := h.svc.Close(r.Context(), id, req.Version, reason, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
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
	if perr := h.svc.SoftDelete(r.Context(), id, actor, MetaFrom(r.Context())); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listCandidates(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	items, perr := h.svc.ListCandidates(r.Context(), id, canReadPII(r))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": items})
}

type candidateBulkRequest struct {
	CandidateIDs []string `json:"candidate_ids"`
}

func (h *Handler) addCandidates(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req candidateBulkRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	ids, errs := parseIDs("candidate_ids", req.CandidateIDs)
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	res, perr := h.svc.AddCandidates(r.Context(), id, ids, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) removeCandidate(w http.ResponseWriter, r *http.Request) {
	groupID, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	candidateID, perr := httpx.PathUUID(r, "candidate_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	if perr := h.svc.RemoveCandidate(r.Context(), groupID, candidateID, actor, MetaFrom(r.Context())); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listQuestions(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	items, perr := h.svc.ListQuestions(r.Context(), id, canReadAnswerKey(r))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": items})
}

type questionBulkRequest struct {
	QuestionIDs []string `json:"question_ids"`
	Points      int      `json:"points"`
}

func (h *Handler) addQuestions(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req questionBulkRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	if req.Points == 0 {
		req.Points = 1
	}
	var errs []problem.FieldError
	ids, idErrs := parseIDs("question_ids", req.QuestionIDs)
	errs = append(errs, idErrs...)
	if e := validate.IntRange("points", req.Points, 1, 100); e != nil {
		errs = append(errs, *e)
	}
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	res, perr := h.svc.AddQuestions(r.Context(), id, ids, req.Points, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

type orderRequest struct {
	QuestionIDs []string `json:"question_ids"`
}

func (h *Handler) reorder(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req orderRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	ids, errs := parseIDs("question_ids", req.QuestionIDs)
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	if perr := h.svc.ReorderQuestions(r.Context(), id, ids, actor, MetaFrom(r.Context())); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "questions reordered successfully"})
}

func (h *Handler) listSections(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	items, perr := h.svc.GetSections(r.Context(), id)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": items})
}

type sectionRequest struct {
	ID              *string  `json:"id"`
	Title           string   `json:"title"`
	CategoryID      *string  `json:"category_id"`
	DurationMinutes *int     `json:"duration_minutes"`
	IsShuffled      bool     `json:"is_shuffled"`
	QuestionIDs     []string `json:"question_ids"`
}

type sectionsRequest struct {
	Version  int              `json:"version"`
	Sections []sectionRequest `json:"sections"`
}

func (h *Handler) replaceSections(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req sectionsRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var errs []problem.FieldError
	if e := validate.IntRange("version", req.Version, 1, 1<<30); e != nil {
		errs = append(errs, *e)
	}
	if len(req.Sections) < 1 || len(req.Sections) > 10 {
		errs = append(errs, validate.Err("sections", "INVALID_LENGTH", "sections must contain between 1 and 10 entries"))
	}
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	inputs := make([]SectionInput, 0, len(req.Sections))
	for _, sec := range req.Sections {
		in := SectionInput{Title: sec.Title, DurationMinutes: sec.DurationMinutes, IsShuffled: sec.IsShuffled}
		if sec.ID != nil {
			parsed, err := uuid.Parse(*sec.ID)
			if err != nil {
				problem.Write(w, r, httpx.ValidationError(validate.Err("sections.id", "INVALID_UUID", "section id must be a valid UUID")))
				return
			}
			in.ID = &parsed
		}
		if sec.CategoryID != nil {
			parsed, err := uuid.Parse(*sec.CategoryID)
			if err != nil {
				problem.Write(w, r, httpx.ValidationError(validate.Err("sections.category_id", "INVALID_UUID", "category_id must be a valid UUID")))
				return
			}
			in.CategoryID = &parsed
		}
		for _, raw := range sec.QuestionIDs {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				problem.Write(w, r, httpx.ValidationError(validate.Err("sections.question_ids", "INVALID_UUID", "question_ids must be valid UUIDs")))
				return
			}
			in.QuestionIDs = append(in.QuestionIDs, parsed)
		}
		inputs = append(inputs, in)
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	items, perr := h.svc.ReplaceSections(r.Context(), id, req.Version, inputs, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *Handler) removeQuestion(w http.ResponseWriter, r *http.Request) {
	groupID, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	questionID, perr := httpx.PathUUID(r, "question_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	if perr := h.svc.RemoveQuestion(r.Context(), groupID, questionID, actor, MetaFrom(r.Context())); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseIDs(field string, raws []string) ([]uuid.UUID, []problem.FieldError) {
	var errs []problem.FieldError
	if len(raws) < 1 || len(raws) > 100 {
		errs = append(errs, validate.Err(field, "INVALID_COUNT", field+" must contain between 1 and 100 identifiers"))
	}
	out := make([]uuid.UUID, 0, len(raws))
	for _, raw := range raws {
		id, err := uuid.Parse(raw)
		if err != nil {
			errs = append(errs, validate.Err(field, "INVALID_UUID", field+" must contain valid UUIDs"))
			continue
		}
		out = append(out, id)
	}
	return out, errs
}

func canReadPII(r *http.Request) bool {
	p, ok := reqctx.PrincipalFrom(r.Context())
	if !ok {
		return false
	}
	return rbac.Has(p.Role, rbac.PermCandidatesReadPII)
}

func canReadAnswerKey(r *http.Request) bool {
	p, ok := reqctx.PrincipalFrom(r.Context())
	if !ok {
		return false
	}
	return rbac.Has(p.Role, rbac.PermQuestionsAnswerKey)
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
