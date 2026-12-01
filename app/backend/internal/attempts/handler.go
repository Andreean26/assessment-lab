package attempts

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
	rg.Handle(http.MethodPost, "/api/v1/portal/sections/{section_id}/attempts", h.start,
		httpapi.CandidateAccess(), httpapi.Options{SameOrigin: true, Name: "portal.attempts.start"})
	rg.Handle(http.MethodGet, "/api/v1/portal/attempts/{attempt_id}/questions", h.questions,
		httpapi.CandidateAccess(), httpapi.Options{Name: "portal.attempts.questions"})
	rg.Handle(http.MethodPut, "/api/v1/portal/attempts/{attempt_id}/answers/{question_id}", h.saveAnswer,
		httpapi.CandidateAccess(), httpapi.Options{SameOrigin: true, Name: "portal.attempts.answer"})
	rg.Handle(http.MethodPost, "/api/v1/portal/attempts/{attempt_id}/submit", h.submit,
		httpapi.CandidateAccess(), httpapi.Options{SameOrigin: true, Name: "portal.attempts.submit"})
	rg.Handle(http.MethodPut, "/api/v1/portal/attempts/{attempt_id}/heartbeat", h.heartbeat,
		httpapi.CandidateAccess(), httpapi.Options{SameOrigin: true, Name: "portal.attempts.heartbeat"})
	rg.Handle(http.MethodPost, "/api/v1/portal/attempts/{attempt_id}/proctoring-events", h.proctoring,
		httpapi.CandidateAccess(), httpapi.Options{SameOrigin: true, Name: "portal.attempts.proctoring"})
	rg.Handle(http.MethodPost, "/api/v1/portal/attempts/{attempt_id}/questions/{question_id}/code-runs", h.createCodeRun,
		httpapi.CandidateAccess(), httpapi.Options{SameOrigin: true, Name: "portal.code_runs.create"})
	rg.Handle(http.MethodGet, "/api/v1/portal/attempts/{attempt_id}/questions/{question_id}/code-runs", h.listCodeRuns,
		httpapi.CandidateAccess(), httpapi.Options{Name: "portal.code_runs.list"})

	rg.Handle(http.MethodGet, "/api/v1/groups/{group_id}/attempts", h.adminList,
		httpapi.Permit(rbac.PermAttemptsRead), httpapi.Options{Name: "attempts.list"})
	rg.Handle(http.MethodGet, "/api/v1/attempts/{attempt_id}", h.adminDetail,
		httpapi.Permit(rbac.PermAttemptsRead), httpapi.Options{Name: "attempts.detail"})
	rg.Handle(http.MethodPut, "/api/v1/attempts/{attempt_id}/answers/{question_id}/score", h.score,
		httpapi.Permit(rbac.PermAttemptsGrade), httpapi.Options{Name: "attempts.score"})
	rg.Handle(http.MethodGet, "/api/v1/attempts/{attempt_id}/proctoring-events", h.adminProctoring,
		httpapi.Permit(rbac.PermAttemptsRead), httpapi.Options{Name: "attempts.proctoring"})
	rg.Handle(http.MethodGet, "/api/v1/attempts/{attempt_id}/flags", h.adminFlags,
		httpapi.Permit(rbac.PermAttemptsRead), httpapi.Options{Name: "attempts.flags.list"})
	rg.Handle(http.MethodPost, "/api/v1/attempts/{attempt_id}/flags", h.addFlag,
		httpapi.Permit(rbac.PermAttemptsManage), httpapi.Options{Name: "attempts.flags.create"})
	rg.Handle(http.MethodPost, "/api/v1/attempts/{attempt_id}/time-extensions", h.extendAttempt,
		httpapi.Permit(rbac.PermAttemptsManage), httpapi.Options{Name: "attempts.extend"})
	rg.Handle(http.MethodPost, "/api/v1/groups/{group_id}/time-extensions", h.extendGroup,
		httpapi.Permit(rbac.PermAttemptsManage), httpapi.Options{Name: "groups.extend"})
	rg.Handle(http.MethodGet, "/api/v1/groups/{group_id}/monitor", h.monitor,
		httpapi.Permit(rbac.PermAttemptsRead), httpapi.Options{Name: "groups.monitor"})
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Sec-CH-UA-Mobile") == "?1" {
		problem.Write(w, r, problem.New(problem.CodeExamDeviceUnsupported, "use a laptop or desktop computer"))
		return
	}
	candidate, session, ok := portalIdentity(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeExamSessionInvalid, "portal session is missing"))
		return
	}
	sectionID, perr := httpx.PathUUID(r, "section_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	resp, created, perr := h.svc.Start(r.Context(), candidate, sectionID, session, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, resp)
}

func (h *Handler) questions(w http.ResponseWriter, r *http.Request) {
	candidate, _, ok := portalIdentity(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeExamSessionInvalid, "portal session is missing"))
		return
	}
	attemptID, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	resp, perr := h.svc.Questions(r.Context(), candidate, attemptID)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) saveAnswer(w http.ResponseWriter, r *http.Request) {
	candidate, session, ok := portalIdentity(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeExamSessionInvalid, "portal session is missing"))
		return
	}
	attemptID, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	questionID, perr := httpx.PathUUID(r, "question_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var in SaveAnswerInput
	if perr := httpx.DecodeJSON(r, &in); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	resp, perr := h.svc.SaveAnswer(r.Context(), candidate, attemptID, questionID, session, in, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) submit(w http.ResponseWriter, r *http.Request) {
	candidate, session, ok := portalIdentity(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeExamSessionInvalid, "portal session is missing"))
		return
	}
	attemptID, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	resp, perr := h.svc.Submit(r.Context(), candidate, attemptID, session, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) heartbeat(w http.ResponseWriter, r *http.Request) {
	candidate, session, ok := portalIdentity(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeExamSessionInvalid, "portal session is missing"))
		return
	}
	attemptID, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	resp, perr := h.svc.Heartbeat(r.Context(), candidate, attemptID, session, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

type proctoringRequest struct {
	Events []ProctoringEventInput `json:"events"`
}

func (h *Handler) proctoring(w http.ResponseWriter, r *http.Request) {
	candidate, session, ok := portalIdentity(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeExamSessionInvalid, "portal session is missing"))
		return
	}
	attemptID, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req proctoringRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	resp, perr := h.svc.RecordProctoring(r.Context(), candidate, attemptID, session, req.Events, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, resp)
}

type codeRunRequest struct {
	SourceCode string `json:"source_code"`
}

func (h *Handler) createCodeRun(w http.ResponseWriter, r *http.Request) {
	candidate, session, ok := portalIdentity(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeExamSessionInvalid, "portal session is missing"))
		return
	}
	attemptID, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	questionID, perr := httpx.PathUUID(r, "question_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req codeRunRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	resp, perr := h.svc.CreateCodeRun(r.Context(), candidate, attemptID, questionID, session, req.SourceCode, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, resp)
}

func (h *Handler) listCodeRuns(w http.ResponseWriter, r *http.Request) {
	candidate, _, ok := portalIdentity(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeExamSessionInvalid, "portal session is missing"))
		return
	}
	attemptID, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	questionID, perr := httpx.PathUUID(r, "question_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	items, perr := h.svc.CodeRuns(r.Context(), candidate, attemptID, questionID)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *Handler) adminList(w http.ResponseWriter, r *http.Request) {
	groupID, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	page, errs := validate.ParsePagination(r.URL.Query().Get("page"), r.URL.Query().Get("page_size"), "")
	status := r.URL.Query().Get("status")
	if e := validate.OneOf("status", status, "IN_PROGRESS", "SUBMITTED", "AUTO_SUBMITTED", "GRADED"); e != nil {
		errs = append(errs, *e)
	}
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	items, total, perr := h.svc.AdminAttempts(r.Context(), groupID, status, page.Page, page.PageSize, canPII(r))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.List[CandidateAttemptSummary]{Data: items, Meta: httpx.Meta(page.Page, page.PageSize, total)})
}

func (h *Handler) adminDetail(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	detail, perr := h.svc.AdminDetail(r.Context(), id, canPII(r), canAnswerKey(r))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, detail)
}

type scoreRequest struct {
	Version       int     `json:"version"`
	PointsAwarded int     `json:"points_awarded"`
	Feedback      *string `json:"feedback"`
}

func (h *Handler) score(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	attemptID, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	questionID, perr := httpx.PathUUID(r, "question_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req scoreRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	if e := validate.IntRange("version", req.Version, 1, 1<<30); e != nil {
		problem.Write(w, r, httpx.ValidationError(*e))
		return
	}
	resp, perr := h.svc.ScoreAnswer(r.Context(), actor, attemptID, questionID, req.Version, req.PointsAwarded, req.Feedback, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) adminProctoring(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	page, errs := validate.ParsePagination(r.URL.Query().Get("page"), r.URL.Query().Get("page_size"), "")
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	events, total, perr := h.svc.AdminProctoring(r.Context(), id, page.Page, page.PageSize)
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.List[ProctoringEvent]{Data: events, Meta: httpx.Meta(page.Page, page.PageSize, total)})
}

func (h *Handler) adminFlags(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	flags, err := h.svc.repo.Flags(r.Context(), h.svc.pool, id)
	if err != nil {
		problem.Write(w, r, problem.AsError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": flags})
}

type flagRequest struct {
	Reason string `json:"reason"`
}

func (h *Handler) addFlag(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	id, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req flagRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	flag, perr := h.svc.AddFlag(r.Context(), actor, id, req.Reason, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, flag)
}

type extensionRequest struct {
	Minutes int    `json:"minutes"`
	Reason  string `json:"reason"`
}

func (h *Handler) extendAttempt(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	id, perr := httpx.PathUUID(r, "attempt_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req extensionRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	updated, perr := h.svc.ExtendAttempt(r.Context(), actor, id, req.Minutes, req.Reason, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, updated)
}

type groupExtensionRequest struct {
	Minutes   int     `json:"minutes"`
	Reason    string  `json:"reason"`
	SectionID *string `json:"section_id"`
}

func (h *Handler) extendGroup(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	groupID, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var req groupExtensionRequest
	if perr := httpx.DecodeJSON(r, &req); perr != nil {
		problem.Write(w, r, perr)
		return
	}
	var sectionID *uuid.UUID
	if req.SectionID != nil {
		id, err := uuid.Parse(*req.SectionID)
		if err != nil {
			problem.Write(w, r, httpx.ValidationError(validate.Err("section_id", "INVALID_UUID", "section_id must be a valid UUID")))
			return
		}
		sectionID = &id
	}
	res, perr := h.svc.ExtendGroup(r.Context(), actor, groupID, req.Minutes, req.Reason, sectionID, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) monitor(w http.ResponseWriter, r *http.Request) {
	groupID, perr := httpx.PathUUID(r, "group_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	page, errs := validate.ParsePagination(r.URL.Query().Get("page"), r.URL.Query().Get("page_size"), "")
	if len(errs) > 0 {
		problem.Write(w, r, httpx.ValidationError(errs...))
		return
	}
	resp, perr := h.svc.Monitor(r.Context(), groupID, page.Page, page.PageSize, canPII(r))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func portalIdentity(r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	c, ok := reqctx.CandidateFrom(r.Context())
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	candidate, err1 := uuid.Parse(c.CandidateID)
	session, err2 := uuid.Parse(c.SessionID)
	if err1 != nil || err2 != nil {
		return uuid.Nil, uuid.Nil, false
	}
	return candidate, session, true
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

func canPII(r *http.Request) bool {
	p, ok := reqctx.PrincipalFrom(r.Context())
	return ok && rbac.Has(p.Role, rbac.PermCandidatesReadPII)
}

func canAnswerKey(r *http.Request) bool {
	p, ok := reqctx.PrincipalFrom(r.Context())
	return ok && rbac.Has(p.Role, rbac.PermQuestionsAnswerKey)
}
