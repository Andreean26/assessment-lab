package problem

// Code is a machine-readable error identifier from the 61-code catalog in
// ERD §5.9.4. Clients branch on Code, never on Detail.
type Code string

const (
	// 400
	CodeMalformedRequest  Code = "MALFORMED_REQUEST"
	CodeOAuthStateInvalid Code = "AUTH_OAUTH_STATE_INVALID"

	// 401
	CodeUnauthenticated      Code = "AUTH_UNAUTHENTICATED"
	CodeTokenExpired         Code = "AUTH_TOKEN_EXPIRED"
	CodeRefreshInvalid       Code = "AUTH_REFRESH_INVALID"
	CodeRefreshReuseDetected Code = "AUTH_REFRESH_REUSE_DETECTED"
	CodeExamSessionInvalid   Code = "EXAM_SESSION_INVALID"

	// 403
	CodeEmailNotVerified      Code = "AUTH_EMAIL_NOT_VERIFIED"
	CodeNotWhitelisted        Code = "AUTH_NOT_WHITELISTED"
	CodeUserDisabled          Code = "AUTH_USER_DISABLED"
	CodeForbidden             Code = "AUTH_FORBIDDEN"
	CodeExamNotEligible       Code = "EXAM_NOT_ELIGIBLE"
	CodeExamDeviceUnsupported Code = "EXAM_DEVICE_NOT_SUPPORTED"

	// 404, 405
	CodeNotFound         Code = "NOT_FOUND"
	CodeMethodNotAllowed Code = "METHOD_NOT_ALLOWED"

	// 409
	CodeConcurrencyConflict        Code = "CONCURRENCY_CONFLICT"
	CodeUserAlreadyExists          Code = "USER_ALREADY_EXISTS"
	CodeUserLastSuperAdmin         Code = "USER_LAST_SUPER_ADMIN"
	CodeDivisionCodeAlreadyExists  Code = "DIVISION_CODE_ALREADY_EXISTS"
	CodeDivisionInactive           Code = "DIVISION_INACTIVE"
	CodeCandidateEmailExists       Code = "CANDIDATE_EMAIL_ALREADY_EXISTS"
	CodeCandidateAnonymized        Code = "CANDIDATE_ANONYMIZED_READ_ONLY"
	CodeGroupNameAlreadyExists     Code = "GROUP_NAME_ALREADY_EXISTS"
	CodeGroupInvalidTransition     Code = "GROUP_INVALID_STATE_TRANSITION"
	CodeGroupOperationNotAllowed   Code = "GROUP_OPERATION_NOT_ALLOWED"
	CodeGroupMemberInactive        Code = "GROUP_MEMBER_INACTIVE"
	CodeExamNotOpen                Code = "EXAM_NOT_OPEN"
	CodeExamClosed                 Code = "EXAM_CLOSED"
	CodeExamDeadlinePassed         Code = "EXAM_DEADLINE_PASSED"
	CodeAttemptAlreadySubmitted    Code = "ATTEMPT_ALREADY_SUBMITTED"
	CodeAttemptNotSubmitted        Code = "ATTEMPT_NOT_SUBMITTED"
	CodeExamAgreementRequired      Code = "EXAM_AGREEMENT_REQUIRED"
	CodeExamAgreementOutdated      Code = "EXAM_AGREEMENT_OUTDATED"
	CodeExamLatestStartPassed      Code = "EXAM_LATEST_START_PASSED"
	CodeExamSectionLocked          Code = "EXAM_SECTION_LOCKED"
	CodeAttemptSessionReplaced     Code = "ATTEMPT_SESSION_REPLACED"
	CodeAttemptSessionElsewhere    Code = "ATTEMPT_SESSION_ACTIVE_ELSEWHERE"
	CodeAttemptExtensionNotAllowed Code = "ATTEMPT_EXTENSION_NOT_ALLOWED"
	CodeCategoryCodeAlreadyExists  Code = "CATEGORY_CODE_ALREADY_EXISTS"
	CodeCategoryInactive           Code = "CATEGORY_INACTIVE"
	CodeExportWebhookNotConfigured Code = "EXPORT_WEBHOOK_NOT_CONFIGURED"

	// 413, 415
	CodeMediaTooLarge    Code = "MEDIA_TOO_LARGE"
	CodeMediaUnsupported Code = "MEDIA_UNSUPPORTED_TYPE"

	// 422
	CodeValidationFailed             Code = "VALIDATION_FAILED"
	CodeQuestionInvalidOptions       Code = "QUESTION_INVALID_OPTIONS"
	CodeQuestionCorrectAnswer        Code = "QUESTION_CORRECT_ANSWER_REQUIRED"
	CodeQuestionEssayOptions         Code = "QUESTION_ESSAY_OPTIONS_NOT_ALLOWED"
	CodeQuestionTypeImmutable        Code = "QUESTION_TYPE_IMMUTABLE"
	CodeMediaLimitExceeded           Code = "MEDIA_LIMIT_EXCEEDED"
	CodeGroupInvalidDateRange        Code = "GROUP_INVALID_DATE_RANGE"
	CodeGroupPublishPrecondition     Code = "GROUP_PUBLISH_PRECONDITION_FAILED"
	CodeGroupBulkLimitExceeded       Code = "GROUP_BULK_LIMIT_EXCEEDED"
	CodeQuestionCodeLanguageRequired Code = "QUESTION_CODE_LANGUAGE_REQUIRED"
	CodeQuestionTestCasesInvalid     Code = "QUESTION_TEST_CASES_INVALID"
	CodeAttemptAnswerInvalid         Code = "ATTEMPT_ANSWER_INVALID"
	CodeAttemptScoreOutOfRange       Code = "ATTEMPT_SCORE_OUT_OF_RANGE"
	CodeSubmissionNotCoding          Code = "SUBMISSION_NOT_CODING_QUESTION"
	CodeGroupSectionsInvalid         Code = "GROUP_SECTIONS_INVALID"
	CodeQuestionWeightsInvalid       Code = "QUESTION_WEIGHTS_INVALID"

	// 429, 500
	CodeRateLimited Code = "RATE_LIMITED"
	CodeInternal    Code = "INTERNAL_ERROR"
)

var statusByCode = map[Code]int{
	CodeMalformedRequest:             400,
	CodeOAuthStateInvalid:            400,
	CodeUnauthenticated:              401,
	CodeTokenExpired:                 401,
	CodeRefreshInvalid:               401,
	CodeRefreshReuseDetected:         401,
	CodeExamSessionInvalid:           401,
	CodeEmailNotVerified:             403,
	CodeNotWhitelisted:               403,
	CodeUserDisabled:                 403,
	CodeForbidden:                    403,
	CodeExamNotEligible:              403,
	CodeExamDeviceUnsupported:        403,
	CodeNotFound:                     404,
	CodeMethodNotAllowed:             405,
	CodeConcurrencyConflict:          409,
	CodeUserAlreadyExists:            409,
	CodeUserLastSuperAdmin:           409,
	CodeDivisionCodeAlreadyExists:    409,
	CodeDivisionInactive:             409,
	CodeCandidateEmailExists:         409,
	CodeCandidateAnonymized:          409,
	CodeGroupNameAlreadyExists:       409,
	CodeGroupInvalidTransition:       409,
	CodeGroupOperationNotAllowed:     409,
	CodeGroupMemberInactive:          409,
	CodeExamNotOpen:                  409,
	CodeExamClosed:                   409,
	CodeExamDeadlinePassed:           409,
	CodeAttemptAlreadySubmitted:      409,
	CodeAttemptNotSubmitted:          409,
	CodeExamAgreementRequired:        409,
	CodeExamAgreementOutdated:        409,
	CodeExamLatestStartPassed:        409,
	CodeExamSectionLocked:            409,
	CodeAttemptSessionReplaced:       409,
	CodeAttemptSessionElsewhere:      409,
	CodeAttemptExtensionNotAllowed:   409,
	CodeCategoryCodeAlreadyExists:    409,
	CodeCategoryInactive:             409,
	CodeExportWebhookNotConfigured:   409,
	CodeMediaTooLarge:                413,
	CodeMediaUnsupported:             415,
	CodeValidationFailed:             422,
	CodeQuestionInvalidOptions:       422,
	CodeQuestionCorrectAnswer:        422,
	CodeQuestionEssayOptions:         422,
	CodeQuestionTypeImmutable:        422,
	CodeMediaLimitExceeded:           422,
	CodeGroupInvalidDateRange:        422,
	CodeGroupPublishPrecondition:     422,
	CodeGroupBulkLimitExceeded:       422,
	CodeQuestionCodeLanguageRequired: 422,
	CodeQuestionTestCasesInvalid:     422,
	CodeAttemptAnswerInvalid:         422,
	CodeAttemptScoreOutOfRange:       422,
	CodeSubmissionNotCoding:          422,
	CodeGroupSectionsInvalid:         422,
	CodeQuestionWeightsInvalid:       422,
	CodeRateLimited:                  429,
	CodeInternal:                     500,
}

// allCodes is compiled from the catalog so tests can assert completeness.
var allCodes = []Code{
	CodeMalformedRequest, CodeOAuthStateInvalid,
	CodeUnauthenticated, CodeTokenExpired, CodeRefreshInvalid, CodeRefreshReuseDetected, CodeExamSessionInvalid,
	CodeEmailNotVerified, CodeNotWhitelisted, CodeUserDisabled, CodeForbidden, CodeExamNotEligible, CodeExamDeviceUnsupported,
	CodeNotFound, CodeMethodNotAllowed,
	CodeConcurrencyConflict, CodeUserAlreadyExists, CodeUserLastSuperAdmin, CodeDivisionCodeAlreadyExists, CodeDivisionInactive,
	CodeCandidateEmailExists, CodeCandidateAnonymized, CodeGroupNameAlreadyExists, CodeGroupInvalidTransition,
	CodeGroupOperationNotAllowed, CodeGroupMemberInactive, CodeExamNotOpen, CodeExamClosed, CodeExamDeadlinePassed,
	CodeAttemptAlreadySubmitted, CodeAttemptNotSubmitted, CodeExamAgreementRequired, CodeExamAgreementOutdated,
	CodeExamLatestStartPassed, CodeExamSectionLocked, CodeAttemptSessionReplaced, CodeAttemptSessionElsewhere,
	CodeAttemptExtensionNotAllowed, CodeCategoryCodeAlreadyExists, CodeCategoryInactive, CodeExportWebhookNotConfigured,
	CodeMediaTooLarge, CodeMediaUnsupported,
	CodeValidationFailed, CodeQuestionInvalidOptions, CodeQuestionCorrectAnswer, CodeQuestionEssayOptions,
	CodeQuestionTypeImmutable, CodeMediaLimitExceeded, CodeGroupInvalidDateRange, CodeGroupPublishPrecondition,
	CodeGroupBulkLimitExceeded, CodeQuestionCodeLanguageRequired, CodeQuestionTestCasesInvalid, CodeAttemptAnswerInvalid,
	CodeAttemptScoreOutOfRange, CodeSubmissionNotCoding, CodeGroupSectionsInvalid, CodeQuestionWeightsInvalid,
	CodeRateLimited, CodeInternal,
}

// AllCodes returns the catalog for route/permission auditing and tests.
func AllCodes() []Code {
	out := make([]Code, len(allCodes))
	copy(out, allCodes)
	return out
}

// HTTPStatus maps a code to its documented HTTP status.
func HTTPStatus(c Code) int {
	if s, ok := statusByCode[c]; ok {
		return s
	}
	return 500
}

// Valid reports whether the code exists in the catalog.
func (c Code) Valid() bool {
	_, ok := statusByCode[c]
	return ok
}

// Title is the canonical English title for a code.
func Title(c Code) string {
	switch c {
	case CodeMalformedRequest:
		return "Malformed Request"
	case CodeValidationFailed:
		return "Validation Failed"
	case CodeNotFound:
		return "Not Found"
	case CodeMethodNotAllowed:
		return "Method Not Allowed"
	case CodeConcurrencyConflict:
		return "Concurrency Conflict"
	case CodeRateLimited:
		return "Rate Limited"
	case CodeInternal:
		return "Internal Error"
	case CodeUnauthenticated:
		return "Unauthenticated"
	case CodeTokenExpired:
		return "Token Expired"
	case CodeForbidden:
		return "Forbidden"
	case CodeRefreshInvalid:
		return "Refresh Token Invalid"
	case CodeRefreshReuseDetected:
		return "Refresh Token Reuse Detected"
	}
	// Fall back to a readable form of the code itself.
	return titleize(string(c))
}

func titleize(s string) string {
	words := make([]string, 0, 8)
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '_' {
			if i > start {
				words = append(words, s[start:i])
			}
			start = i + 1
		}
	}
	if start < len(s) {
		words = append(words, s[start:])
	}
	out := ""
	for i, w := range words {
		if i > 0 {
			out += " "
		}
		if w == "" {
			continue
		}
		out += string(w[0])
		if len(w) > 1 {
			out += lower(w[1:])
		}
	}
	return out
}

func lower(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}
