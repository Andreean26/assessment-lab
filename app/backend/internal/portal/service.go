package portal

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/audit"
	"assessmentlab/internal/auth"
	"assessmentlab/internal/platform/clock"
	"assessmentlab/internal/platform/ids"
	"assessmentlab/internal/platform/pii"
	"assessmentlab/internal/platform/problem"
	"assessmentlab/internal/platform/reqctx"
)

type Options struct {
	JWTSecret     string
	Issuer        string
	AppOrigin     string
	SecureCookies bool
	ClientID      string
	MinuteSeconds int
}

type Service struct {
	opts     Options
	repo     *Repository
	pool     *pgxpool.Pool
	audit    *audit.Service
	provider auth.Provider
	tokens   *TokenManager
	clock    clock.Clock
}

func NewService(opts Options, repo *Repository, pool *pgxpool.Pool, auditSvc *audit.Service, provider auth.Provider, clk clock.Clock) *Service {
	if clk == nil {
		clk = clock.System{}
	}
	if opts.MinuteSeconds <= 0 {
		opts.MinuteSeconds = 60
	}
	return &Service{
		opts: opts, repo: repo, pool: pool, audit: auditSvc, provider: provider,
		tokens: NewTokenManager(opts.JWTSecret, opts.Issuer), clock: clk,
	}
}

type CallbackResult struct {
	Redirect string
	Cookies  []*http.Cookie
}

// LoginURL starts the portal PKCE flow.
func (s *Service) LoginURL() (string, *http.Cookie, *problem.Error) {
	if s.provider == nil || s.opts.ClientID == "" {
		return "", nil, problem.New(problem.CodeInternal, "Google OIDC is not configured")
	}
	state, err := auth.NewStateCookie("/portal", s.clock.Now())
	if err != nil {
		return "", nil, problem.AsError(err)
	}
	raw, err := auth.EncryptState(auth.StateKey(s.opts.JWTSecret), state)
	if err != nil {
		return "", nil, problem.AsError(err)
	}
	return s.provider.AuthCodeURL(state.State, state.Nonce, state.CodeVerifier), OAuthCookie(s.opts.SecureCookies, raw), nil
}

// Callback applies FC-06 and issues the portal cookie.
func (s *Service) Callback(ctx context.Context, code, state, cookieRaw string, meta Meta) (*CallbackResult, *problem.Error) {
	if code == "" || state == "" || cookieRaw == "" {
		return nil, problem.New(problem.CodeOAuthStateInvalid, "OAuth state cookie is missing or expired")
	}
	cookie, err := auth.DecryptState(auth.StateKey(s.opts.JWTSecret), cookieRaw, s.clock.Now())
	if err != nil || cookie.State != state {
		return nil, problem.New(problem.CodeOAuthStateInvalid, "OAuth state does not match")
	}
	if s.provider == nil {
		return nil, problem.New(problem.CodeInternal, "Google OIDC is not configured")
	}
	identity, err := s.provider.Exchange(ctx, code, cookie.CodeVerifier)
	if err != nil {
		return nil, problem.New(problem.CodeMalformedRequest, "authorization code could not be exchanged")
	}
	if identity.Nonce != "" && identity.Nonce != cookie.Nonce {
		return nil, problem.New(problem.CodeOAuthStateInvalid, "OIDC nonce does not match")
	}
	email := normalizeEmail(identity.Email)
	if !identity.EmailVerified {
		return s.deny(ctx, meta, email, "email_not_verified", nil)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cand, err := s.repo.FindForLogin(ctx, tx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.deny(ctx, meta, email, "not_whitelisted", nil)
	}
	if err != nil {
		return nil, problem.AsError(err)
	}
	if cand.Status != "ACTIVE" || cand.AnonymizedAt != nil {
		_ = tx.Rollback(ctx)
		return s.deny(ctx, meta, email, "inactive_or_anonymized", &cand.ID)
	}
	if cand.GoogleSub != nil && *cand.GoogleSub != identity.Subject {
		_ = tx.Rollback(ctx)
		return s.deny(ctx, meta, email, "sub_mismatch", &cand.ID)
	}
	member, err := s.repo.HasPublishedMembership(ctx, tx, cand.ID)
	if err != nil {
		return nil, problem.AsError(err)
	}
	if !member {
		_ = tx.Rollback(ctx)
		return s.deny(ctx, meta, email, "no_published_group", &cand.ID)
	}
	firstLogin := cand.GoogleSub == nil
	if err := s.repo.BindLogin(ctx, tx, cand.ID, identity.Subject); err != nil {
		return nil, problem.AsError(err)
	}
	if err := s.audit.Record(ctx, tx, audit.Entry{
		EntityType: "candidates", EntityID: cand.ID.String(), Action: "PORTAL_LOGIN_SUCCEEDED",
		Changes:   map[string]any{"first_login": firstLogin},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}); err != nil {
		return nil, problem.AsError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, problem.AsError(err)
	}

	sessionID := ids.New()
	token, exp, err := s.tokens.Sign(cand.ID, sessionID)
	if err != nil {
		return nil, problem.AsError(err)
	}
	maxAge := int(time.Until(exp).Seconds())
	if maxAge > int(SessionTTL.Seconds()) || maxAge <= 0 {
		maxAge = int(SessionTTL.Seconds())
	}
	return &CallbackResult{
		Redirect: s.opts.AppOrigin + "/portal",
		Cookies:  []*http.Cookie{SessionCookie(s.opts.SecureCookies, token, maxAge), ClearOAuthCookie(s.opts.SecureCookies)},
	}, nil
}

// deny records a masked denial and redirects to the fixed denied page.
func (s *Service) deny(ctx context.Context, meta Meta, email, reason string, candidateID *uuid.UUID) (*CallbackResult, *problem.Error) {
	masked := pii.MaskEmail(email)
	if len(masked) > 128 {
		masked = masked[:128]
	}
	entityID := masked
	if candidateID != nil {
		entityID = candidateID.String()
	}
	entry := audit.Entry{
		EntityType: "candidates", EntityID: entityID, Action: "PORTAL_LOGIN_DENIED",
		Changes:   map[string]any{"email": masked, "reason": reason},
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	}
	if s.pool != nil && s.audit != nil {
		if tx, err := s.pool.Begin(ctx); err == nil {
			_ = s.audit.Record(ctx, tx, entry)
			_ = tx.Commit(ctx)
		}
	}
	return &CallbackResult{
		Redirect: s.opts.AppOrigin + "/portal/denied?error=EXAM_NOT_ELIGIBLE",
		Cookies:  []*http.Cookie{ClearOAuthCookie(s.opts.SecureCookies)},
	}, nil
}

// VerifyCookie authenticates the portal cookie and re-reads eligibility.
func (s *Service) VerifyCookie(ctx context.Context, raw string) (reqctx.Candidate, *problem.Error) {
	if strings.TrimSpace(raw) == "" {
		return reqctx.Candidate{}, problem.New(problem.CodeExamSessionInvalid, "portal session is missing")
	}
	session, perr := s.tokens.Parse(raw)
	if perr != nil {
		return reqctx.Candidate{}, perr
	}
	cand, member, err := s.repo.Eligible(ctx, session.CandidateID)
	if err != nil {
		return reqctx.Candidate{}, problem.New(problem.CodeExamSessionInvalid, "candidate is not eligible")
	}
	if cand.Status != "ACTIVE" || cand.AnonymizedAt != nil || !member {
		return reqctx.Candidate{}, problem.New(problem.CodeExamSessionInvalid, "candidate is not eligible")
	}
	return reqctx.Candidate{
		CandidateID: cand.ID.String(), SessionID: session.SessionID.String(), Email: cand.Email,
		ExpiresAt: session.ExpiresAt,
	}, nil
}

// Me returns the signed-in candidate.
func (s *Service) Me(ctx context.Context, candidateID uuid.UUID, expires time.Time) (Me, *problem.Error) {
	cand, member, err := s.repo.Eligible(ctx, candidateID)
	if err != nil || cand.Status != "ACTIVE" || cand.AnonymizedAt != nil || !member {
		return Me{}, problem.New(problem.CodeExamSessionInvalid, "candidate is not eligible")
	}
	return Me{CandidateID: cand.ID, FullName: cand.FullName, Email: cand.Email, SessionExpiresAt: expires}, nil
}

// Exams returns the candidate's PUBLISHED groups with sections and results.
func (s *Service) Exams(ctx context.Context, candidateID uuid.UUID) (ExamsResponse, *problem.Error) {
	groups, err := s.repo.PublishedGroups(ctx, candidateID)
	if err != nil {
		return ExamsResponse{}, problem.AsError(err)
	}
	now := s.dbNow(ctx)
	resp := ExamsResponse{Data: []PortalExam{}, ServerNow: now}
	if len(groups) == 0 {
		return resp, nil
	}
	ids := make([]uuid.UUID, 0, len(groups))
	for _, g := range groups {
		ids = append(ids, g.ID)
	}
	sections, err := s.repo.Sections(ctx, ids)
	if err != nil {
		return ExamsResponse{}, problem.AsError(err)
	}
	attempts, err := s.repo.Attempts(ctx, candidateID, ids)
	if err != nil {
		return ExamsResponse{}, problem.AsError(err)
	}
	agreements, err := s.repo.Agreements(ctx, candidateID, ids)
	if err != nil {
		return ExamsResponse{}, problem.AsError(err)
	}
	sectionsByGroup := make(map[uuid.UUID][]sectionRow, len(groups))
	for _, sec := range sections {
		sectionsByGroup[sec.GroupID] = append(sectionsByGroup[sec.GroupID], sec)
	}
	attemptsBySection := make(map[uuid.UUID]attemptRow, len(attempts))
	attemptsByGroup := make(map[uuid.UUID][]attemptRow, len(groups))
	for _, a := range attempts {
		attemptsBySection[a.SectionID] = a
		attemptsByGroup[a.GroupID] = append(attemptsByGroup[a.GroupID], a)
	}

	for _, g := range groups {
		secs := sectionsByGroup[g.ID]
		rulesSections := make([]rulesSection, 0, len(secs))
		for _, sec := range secs {
			rulesSections = append(rulesSections, rulesSection{Position: sec.Position, DurationMinutes: sec.DurationMinutes})
		}
		hash := RulesVersionHash(g.ProctoringLevel, g.ViolationThreshold, g.ViolationAction, rulesSections)
		state := AgreementState{RulesVersionHash: hash}
		for _, a := range agreements {
			if a.GroupID == g.ID && a.Hash == hash {
				at := a.At
				state.AcceptedAt = &at
				break
			}
		}
		phase := phaseFor(g.StartAt, g.EndAt, now)
		exam := PortalExam{
			GroupID: g.ID, Name: g.Name, DivisionName: g.DivisionName,
			StartAt: g.StartAt, EndAt: g.EndAt, LatestStartAt: g.LatestStartAt,
			Phase: phase, ProctoringLevel: g.ProctoringLevel,
			Agreement: state, Sections: make([]PortalSection, 0, len(secs)),
		}
		byPosition := make(map[int]sectionRow, len(secs))
		for _, sec := range secs {
			byPosition[sec.Position] = sec
		}
		for _, sec := range secs {
			effective := sec.DurationMinutes
			if effective == nil {
				effective = g.DurationMinutes
			}
			item := PortalSection{
				SectionID: sec.ID, Position: sec.Position, Title: sec.Title,
				CategoryCode: sec.CategoryCode, CategoryName: sec.CategoryName,
				QuestionsCount: sec.QuestionsCount, DurationMinutes: sec.DurationMinutes,
			}
			attempt, hasAttempt := attemptsBySection[sec.ID]
			if hasAttempt {
				item.Attempt = &ExamAttempt{
					ID: attempt.ID, SectionID: attempt.SectionID, Status: attempt.Status,
					StartedAt: attempt.StartedAt, DeadlineAt: attempt.DeadlineAt,
					ExtensionMinutes: attempt.ExtensionMinutes, SubmittedAt: attempt.SubmittedAt,
					LastClientSeq: attempt.LastClientSeq, ServerNow: now,
				}
			} else if g.EndAt != nil {
				seconds := int64(g.EndAt.Sub(now).Seconds())
				if effective != nil {
					if limit := int64(*effective * s.opts.MinuteSeconds); limit < seconds {
						seconds = limit
					}
				}
				if seconds < 0 {
					seconds = 0
				}
				v := int(seconds)
				item.EffectiveDurationSeconds = &v
			}
			item.CanStart, item.BlockedReason = canStart(phase, sec, hasAttempt, attempt, state.AcceptedAt != nil, byPosition, attemptsBySection, g.LatestStartAt, now)
			exam.Sections = append(exam.Sections, item)
		}
		exam.Result = visibleExamResult(g, attemptsByGroup[g.ID], len(secs))
		resp.Data = append(resp.Data, exam)
	}
	return resp, nil
}

func phaseFor(start, end *time.Time, now time.Time) string {
	if start != nil && now.Before(*start) {
		return "UPCOMING"
	}
	if end != nil && !now.Before(*end) {
		return "ENDED"
	}
	return "ONGOING"
}

func canStart(phase string, sec sectionRow, hasAttempt bool, attempt attemptRow, agreed bool,
	byPosition map[int]sectionRow, bySection map[uuid.UUID]attemptRow, latest *time.Time, now time.Time) (bool, *string) {
	blocked := func(reason string) (bool, *string) { return false, &reason }
	if hasAttempt {
		if attempt.Status == "IN_PROGRESS" {
			return true, nil
		}
		return blocked("ATTEMPT_ALREADY_SUBMITTED")
	}
	if phase == "UPCOMING" {
		return blocked("EXAM_NOT_OPEN")
	}
	if phase == "ENDED" {
		return blocked("EXAM_CLOSED")
	}
	if sec.Position == 1 && latest != nil && now.After(*latest) {
		return blocked("EXAM_LATEST_START_PASSED")
	}
	if sec.Position > 1 {
		prevSection, ok := byPosition[sec.Position-1]
		if !ok {
			return blocked("EXAM_SECTION_LOCKED")
		}
		prevAttempt, ok := bySection[prevSection.ID]
		if !ok || prevAttempt.Status == "IN_PROGRESS" {
			return blocked("EXAM_SECTION_LOCKED")
		}
	}
	if !agreed {
		return blocked("EXAM_AGREEMENT_REQUIRED")
	}
	return true, nil
}

func visibleExamResult(g groupRow, attempts []attemptRow, sectionCount int) *ExamResult {
	if g.ScoreVisibility == "NEVER" || len(attempts) != sectionCount {
		return nil
	}
	allGraded := true
	score, max := 0, 0
	for _, a := range attempts {
		if a.Status == "IN_PROGRESS" {
			return nil
		}
		if a.Status != "GRADED" {
			allGraded = false
		}
		max += a.MaxPoints
		if a.ScorePoints != nil {
			score += *a.ScorePoints
		}
	}
	if g.ScoreVisibility == "AFTER_GRADED" && !allGraded {
		return nil
	}
	if max <= 0 {
		return nil
	}
	result := &ExamResult{ScorePoints: score, MaxPoints: max, IsFinal: allGraded}
	if g.PassThreshold != nil {
		v := int(*g.PassThreshold)
		result.PassThresholdPercent = &v
		passed := score*100 >= v*max
		result.IsPassed = &passed
	}
	return result
}

// Agreement returns the current rules for a published group.
func (s *Service) Agreement(ctx context.Context, candidateID, groupID uuid.UUID) (Rules, *problem.Error) {
	g, err := s.repo.GroupForCandidate(ctx, candidateID, groupID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Rules{}, problem.New(problem.CodeNotFound, "exam group not found")
	}
	if err != nil {
		return Rules{}, problem.AsError(err)
	}
	secs, err := s.repo.Sections(ctx, []uuid.UUID{groupID})
	if err != nil {
		return Rules{}, problem.AsError(err)
	}
	rulesSections := make([]rulesSection, 0, len(secs))
	for _, sec := range secs {
		rulesSections = append(rulesSections, rulesSection{Position: sec.Position, DurationMinutes: sec.DurationMinutes})
	}
	hash := RulesVersionHash(g.ProctoringLevel, g.ViolationThreshold, g.ViolationAction, rulesSections)
	accepted, err := s.repo.AcceptedAt(ctx, candidateID, groupID, hash)
	if err != nil {
		return Rules{}, problem.AsError(err)
	}
	return Rules{
		GroupID: groupID, TemplateVersion: RulesTemplateVersion, VersionHash: hash,
		Text:            RulesText(g.ProctoringLevel, g.ViolationThreshold, g.ViolationAction),
		ProctoringLevel: g.ProctoringLevel, ViolationThreshold: g.ViolationThreshold,
		ViolationAction: g.ViolationAction, AcceptedAt: accepted,
	}, nil
}

// AcceptAgreement stores the current rules acceptance.
func (s *Service) AcceptAgreement(ctx context.Context, candidateID, groupID uuid.UUID, hash string, understood bool, meta Meta) (AgreementAcceptance, bool, *problem.Error) {
	if !understood {
		return AgreementAcceptance{}, false, problem.New(problem.CodeValidationFailed, "is_understood must be true")
	}
	current, perr := s.Agreement(ctx, candidateID, groupID)
	if perr != nil {
		return AgreementAcceptance{}, false, perr
	}
	if hash != current.VersionHash {
		return AgreementAcceptance{}, false, problem.New(problem.CodeExamAgreementOutdated, "The rules changed; reload and accept the current version")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AgreementAcceptance{}, false, problem.AsError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	at, created, err := s.repo.InsertAgreement(ctx, tx, groupID, candidateID, hash, meta.IP, meta.UserAgent)
	if err != nil {
		return AgreementAcceptance{}, false, problem.AsError(err)
	}
	if created {
		if err := s.audit.Record(ctx, tx, audit.Entry{
			EntityType: "exam_agreements", EntityID: groupID.String() + ":" + candidateID.String(),
			Action: "EXAM_AGREEMENT_ACCEPTED", Changes: map[string]any{"rules_version_hash": hash},
			RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
		}); err != nil {
			return AgreementAcceptance{}, false, problem.AsError(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return AgreementAcceptance{}, false, problem.AsError(err)
	}
	return AgreementAcceptance{GroupID: groupID, RulesVersionHash: hash, AcceptedAt: at}, created, nil
}

// Logout clears the portal cookie and records the event.
func (s *Service) Logout(ctx context.Context, candidateID uuid.UUID, meta Meta) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_ = s.audit.Record(ctx, tx, audit.Entry{
		EntityType: "candidates", EntityID: candidateID.String(), Action: "PORTAL_LOGOUT",
		RequestID: meta.RequestID, IPAddress: meta.IP, UserAgent: meta.UserAgent,
	})
	_ = tx.Commit(ctx)
}

func (s *Service) dbNow(ctx context.Context) time.Time {
	var now time.Time
	if err := s.pool.QueryRow(ctx, `SELECT NOW()`).Scan(&now); err != nil {
		return s.clock.Now()
	}
	return now
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

type Meta struct {
	RequestID string
	IP        string
	UserAgent string
}

func MetaFrom(ctx context.Context) Meta {
	return Meta{RequestID: reqctx.RequestID(ctx), IP: reqctx.ClientIP(ctx), UserAgent: reqctx.UserAgent(ctx)}
}

// CandidateIDFrom parses the portal principal in the request context.
func CandidateIDFrom(ctx context.Context) (uuid.UUID, bool) {
	c, ok := reqctx.CandidateFrom(ctx)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(c.CandidateID)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

// RedirectDenied is the fixed login denial target.
func RedirectDenied(origin string) string {
	u := strings.TrimRight(origin, "/") + "/portal/denied"
	return u + "?error=" + url.QueryEscape("EXAM_NOT_ELIGIBLE")
}
