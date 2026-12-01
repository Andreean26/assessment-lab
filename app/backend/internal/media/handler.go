package media

import (
	"errors"
	"io"
	"net/http"
	"path/filepath"

	"github.com/google/uuid"

	"assessmentlab/internal/platform/httpapi"
	"assessmentlab/internal/platform/httpx"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/rbac"
	"assessmentlab/internal/platform/reqctx"
)

type Handler struct {
	svc *Service
	max int64
}

func NewHandler(svc *Service, maxBytes int64) *Handler {
	if maxBytes <= 0 {
		maxBytes = MaxFileBytes
	}
	return &Handler{svc: svc, max: maxBytes}
}

// Register is called only when CAP_MEDIA_ENABLED=true. The answer-key image
// routes are otherwise absent from the router, matching the documented deferral.
func (h *Handler) Register(rg *httpapi.Registrar) {
	rg.Handle(http.MethodPost, "/api/v1/media", h.upload, httpapi.Permit(rbac.PermMediaWrite), httpapi.Options{Name: "media.upload"})
	rg.Handle(http.MethodGet, "/api/v1/media/{media_id}", h.get, httpapi.Permit(rbac.PermQuestionsRead), httpapi.Options{Name: "media.get"})
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(h.max + 4096); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			problem.Write(w, r, problem.New(problem.CodeMediaTooLarge, "file exceeds the maximum size"))
			return
		}
		problem.Write(w, r, problem.New(problem.CodeMalformedRequest, "multipart form with a file field is required"))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		problem.Write(w, r, problem.New(problem.CodeMalformedRequest, "multipart form with a file field is required"))
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, h.max+1))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			problem.Write(w, r, problem.New(problem.CodeMediaTooLarge, "file exceeds the maximum size"))
			return
		}
		problem.Write(w, r, problem.New(problem.CodeMalformedRequest, "file could not be read"))
		return
	}
	if int64(len(data)) > h.max {
		problem.Write(w, r, problem.New(problem.CodeMediaTooLarge, "file exceeds the maximum size"))
		return
	}
	actor, ok := actorID(r)
	if !ok {
		problem.Write(w, r, problem.New(problem.CodeUnauthenticated, "authentication required"))
		return
	}
	filename := header.Filename
	if name := filepath.Base(filename); name != "." && name != "/" {
		filename = name
	}
	dto, perr := h.svc.Create(r.Context(), Upload{Data: data, OriginalFilename: filename}, actor, MetaFrom(r.Context()))
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, perr := httpx.PathUUID(r, "media_id")
	if perr != nil {
		problem.Write(w, r, perr)
		return
	}
	dto, perr := h.svc.GetDTO(r.Context(), id)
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
