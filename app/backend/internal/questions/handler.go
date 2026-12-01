package questions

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
	rg.Handle(http.MethodGet, "/api/v1/questions", h.list, httpapi.Permit(rbac.PermQuestionsRead), httpapi.Options{Name: "questions.list"})
	rg.Handle(http.MethodPost, "/api/v1/questions", h.create, httpapi.Permit(rbac.PermQuestionsWrite), httpapi.Options{Name: "questions.create"})
	rg.Handle(http.MethodGet, "/api/v1/questions/{question_id}", h.get, httpapi.Permit(rbac.PermQuestionsRead), httpapi.Options{Name: "questions.get"})
	rg.Handle(http.MethodPut, "/api/v1/questions/{question_id}", h.update, httpapi.Permit(rbac.PermQuestionsWrite), httpapi.Options{Name: "questions.update"})
	rg.Handle(http.MethodPost, "/api/v1/questions/{question_id}/deactivate", h.deactivate, httpapi.Permit(rbac.PermQuestionsWrite), httpapi.Options{Name: "questions.deactivate"})
	rg.Handle(http.MethodPost, "/api/v1/questions/{question_id}/activate", h.activate, httpapi.Permit(rbac.PermQuestionsWrite), httpapi.Options{Name: "questions.activate"})
	rg.Handle(http.MethodDelete, "/api/v1/questions/{question_id}", h.delete, httpapi.Permit(rbac.PermQuestionsWrite), httpapi.Options{Name: "questions.delete"})
	rg.Handle(http.MethodGet, "/api/v1/questions/{question_id}/test-cases", h.getTestCases, httpapi.Permit(rbac.PermQuestionsAnswerKey), httpapi.Options{Name: "questions.test_cases.get"})
	rg.Handle(http.MethodPut, "/api/v1/questions/{question_id}/test-cases", h.putTestCases, httpapi.Permit(rbac.PermQuestionsWrite), httpapi.Options{Name: "questions.test_cases.put"})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, errs := validate.ParsePagination(q.Get("page"), q.Get("page_size"), q.Get("q"))
	if e := validate.OneOf("type", q.Get("type"), TypeMultipleChoice, TypeEssay, TypeWeightedChoice, TypeCoding); e != nil {
		errs = append(errs, *e)
	}
	if e := validate.OneOf("difficulty", q.Get("difficulty"), "EASY", "MEDIUM", "HARD"); e != nil {
		errs = append(errs, *e)
	}
	if e := validate.OneOf("status", q.Get("status"), "ACTIVE", "INACTIVE"); e != nil {
		errs = append(errs, *e)
	}
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	items, total, err := h.svc.List(r.Context(), ListFilter{
		Q: page.Q, Type: q.Get("type"), Difficulty: q.Get("difficulty"), Status: q.Get("status"),
		Tag: q.Get("tag"), Page: page.Page, PageSize: page.PageSize,
	}, canReadAnswerKey(r))
	if err != nil {
		problem.Write(w, r, problem.AsError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.List[DTO]{Data: items, Meta: httpx.Meta(page.Page, page.PageSize, total)})
}

type optionRequest struct {
	Position  int    `json:"position"`
	Body      string `json:"body"`
	IsCorrect bool   `json:"is_correct"`
	Weight    *int16 `json:"weight"`
}

type writeRequest struct {
	Version            int             `json:"version"`
	Type               string          `json:"type"`
	Body               string          `json:"body"`
	Difficulty         string          `json:"difficulty"`
	Tags               []string        `json:"tags"`
	AnswerGuideline    *string         `json:"answer_guideline"`
	CodeLanguage       *string         `json:"code_language"`
	StarterCode        *string         `json:"starter_code"`
	Options            []optionRequest `json:"options"`
	AttachmentMediaIDs []string        `json:"attachment_media_ids"`
}

func (req *writeRequest) validate(isUpdate bool) []problem.FieldError {
	var errs []problem.FieldError
	if isUpdate {
		if e := validate.IntRange("version", req.Version, 1, 1<<30); e != nil {
			errs = append(errs, *e)
		}
	}
	if e := validate.RequiredOneOf("type", req.Type, TypeMultipleChoice, TypeEssay, TypeWeightedChoice, TypeCoding); e != nil {
		errs = append(errs, *e)
	}
	body, e := validate.RequiredText("body", req.Body, 10, 5000)
	if e != nil {
		errs = append(errs, *e)
	} else {
		req.Body = body
	}
	if req.Difficulty == "" {
		req.Difficulty = "MEDIUM"
	}
	if e := validate.RequiredOneOf("difficulty", req.Difficulty, "EASY", "MEDIUM", "HARD"); e != nil {
		errs = append(errs, *e)
	}
	tags, e := validate.Tags("tags", req.Tags, 10)
	if e != nil {
		errs = append(errs, *e)
	} else {
		req.Tags = tags
	}
	if req.AnswerGuideline != nil {
		if e := validate.OptionalText("answer_guideline", *req.AnswerGuideline, 5000); e != nil {
			errs = append(errs, *e)
		}
	}
	for i := range req.Options {
		o := &req.Options[i]
		if e := validate.IntRange("options", o.Position, 1, 6); e != nil {
			errs = append(errs, problem.FieldError{Field: "options", Code: "INVALID_POSITION", Message: "option position must be between 1 and 6"})
		}
		b, e := validate.RequiredText("options", o.Body, 1, 1000)
		if e != nil {
			errs = append(errs, problem.FieldError{Field: "options", Code: "INVALID_OPTION_BODY", Message: "option body must be between 1 and 1000 characters"})
		} else {
			o.Body = b
		}
	}
	if len(req.AttachmentMediaIDs) > 3 {
		errs = append(errs, validate.Err("attachment_media_ids", "TOO_MANY", "at most 3 attachments are allowed"))
	}
	seenMedia := make(map[string]struct{}, len(req.AttachmentMediaIDs))
	for _, raw := range req.AttachmentMediaIDs {
		if e := validate.UUID("attachment_media_ids", raw); e != nil {
			errs = append(errs, *e)
			continue
		}
		if _, dup := seenMedia[raw]; dup {
			errs = append(errs, validate.Err("attachment_media_ids", "DUPLICATE", "attachment_media_ids must not contain duplicates"))
			continue
		}
		seenMedia[raw] = struct{}{}
	}
	return errs
}

func (req *writeRequest) options() []OptionInput {
	out := make([]OptionInput, 0, len(req.Options))
	for _, o := range req.Options {
		out = append(out, OptionInput{Position: o.Position, Body: o.Body, IsCorrect: o.IsCorrect, Weight: o.Weight})
	}
	return out
}

func (req *writeRequest) mediaIDs() []uuid.UUID {
	out := make([]uuid.UUID, 0, len(req.AttachmentMediaIDs))
	for _, raw := range req.AttachmentMediaIDs {
		if id, err := uuid.Parse(raw); err == nil {
			out = append(out, id)
		}
	}
	return out
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req writeRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	if errs := req.validate(false); len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	dto, perr := h.svc.Create(r.Context(), CreateInput{
		Type: req.Type, Body: req.Body, Difficulty: req.Difficulty, Tags: req.Tags,
		AnswerGuideline: req.AnswerGuideline, CodeLanguage: req.CodeLanguage, StarterCode: req.StarterCode,
		Options: req.options(), AttachmentMediaIDs: req.mediaIDs(),
	}, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "question_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	dto, perr := h.svc.Get(r.Context(), id, canReadAnswerKey(r))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "question_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req writeRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	if errs := req.validate(true); len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	dto, perr := h.svc.Update(r.Context(), id, UpdateInput{
		Version: req.Version, Type: req.Type, Body: req.Body, Difficulty: req.Difficulty, Tags: req.Tags,
		AnswerGuideline: req.AnswerGuideline, CodeLanguage: req.CodeLanguage, StarterCode: req.StarterCode,
		Options: req.options(), AttachmentMediaIDs: req.mediaIDs(),
	}, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto)
}

func (h *Handler) deactivate(w http.ResponseWriter, r *http.Request) { h.setStatus(w, r, "INACTIVE") }
func (h *Handler) activate(w http.ResponseWriter, r *http.Request)   { h.setStatus(w, r, "ACTIVE") }

func (h *Handler) setStatus(w http.ResponseWriter, r *http.Request, status string) {
	id, perr := httpx.PathUUID(r, "question_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	dto, perr := h.svc.SetStatus(r.Context(), id, status, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "question_id")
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

func (h *Handler) getTestCases(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "question_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	out, perr := h.svc.GetTestCases(r.Context(), id)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type testCaseRequest struct {
	Position       int    `json:"position"`
	Input          string `json:"input"`
	ExpectedOutput string `json:"expected_output"`
	IsHidden       bool   `json:"is_hidden"`
}

type testCasesRequest struct {
	Version   int               `json:"version"`
	TestCases []testCaseRequest `json:"test_cases"`
}

func (h *Handler) putTestCases(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "question_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req testCasesRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var errs []problem.FieldError
	if e := validate.IntRange("version", req.Version, 1, 1<<30); e != nil {
		errs = append(errs, *e)
	}
	if len(req.TestCases) < 1 || len(req.TestCases) > 20 {
		errs = append(errs, validate.Err("test_cases", "INVALID_LENGTH", "test_cases must contain between 1 and 20 entries"))
	}
	for _, tc := range req.TestCases {
		if e := validate.IntRange("position", tc.Position, 1, 20); e != nil {
			errs = append(errs, *e)
		}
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
	cases := make([]TestCaseInput, 0, len(req.TestCases))
	for _, tc := range req.TestCases {
		cases = append(cases, TestCaseInput{Position: tc.Position, Input: tc.Input, ExpectedOutput: tc.ExpectedOutput, IsHidden: tc.IsHidden})
	}
	out, perr := h.svc.ReplaceTestCases(r.Context(), id, req.Version, cases, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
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
