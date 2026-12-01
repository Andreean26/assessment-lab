// Package validate provides explicit request-validation helpers. There is no
// validation library: each request type implements Validate() []FieldError.
package validate

import (
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"assessmentlab/internal/platform/problem"
)

var (
	e164Re    = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
	divCodeRe = regexp.MustCompile(`^[A-Z0-9_]{2,32}$`)
	tagRe     = regexp.MustCompile(`^[a-z0-9-]{2,30}$`)
)

// Err builds a field error with a stable code and English message.
func Err(field, code, message string) problem.FieldError {
	return problem.FieldError{Field: field, Code: code, Message: message}
}

// RequiredText trims and enforces the inclusive rune length.
func RequiredText(field, value string, min, max int) (string, *problem.FieldError) {
	v := strings.TrimSpace(value)
	if v == "" {
		e := Err(field, "REQUIRED", field+" is required")
		return v, &e
	}
	n := utf8.RuneCountInString(v)
	if n < min || n > max {
		e := Err(field, "INVALID_LENGTH", field+" must be between "+itoa(min)+" and "+itoa(max)+" characters")
		return v, &e
	}
	return v, nil
}

// OptionalText enforces an upper bound on an optional field.
func OptionalText(field, value string, max int) *problem.FieldError {
	if value == "" {
		return nil
	}
	if utf8.RuneCountInString(value) > max {
		e := Err(field, "INVALID_LENGTH", field+" must be at most "+itoa(max)+" characters")
		return &e
	}
	return nil
}

// Email normalises with trim + lowercase and applies RFC 5321 length limits.
// It intentionally does not strip dots or plus aliases.
func Email(field, value string) (string, *problem.FieldError) {
	v := strings.ToLower(strings.TrimSpace(value))
	if v == "" {
		e := Err(field, "REQUIRED", field+" is required")
		return v, &e
	}
	if len(v) < 3 || len(v) > 254 {
		e := Err(field, "INVALID_EMAIL", field+" must be between 3 and 254 characters")
		return v, &e
	}
	addr, err := mail.ParseAddress(v)
	if err != nil || addr.Address != v || !strings.Contains(v, "@") {
		e := Err(field, "INVALID_EMAIL", field+" must be a valid email address")
		return v, &e
	}
	return v, nil
}

// Phone accepts E.164 or empty.
func Phone(field, value string) (string, *problem.FieldError) {
	v := strings.TrimSpace(value)
	if v == "" {
		return "", nil
	}
	if !e164Re.MatchString(v) {
		e := Err(field, "INVALID_PHONE_FORMAT", field+" must be in E.164 format (e.g. +628123456789)")
		return v, &e
	}
	return v, nil
}

// DivisionCode enforces the uppercase code format.
func DivisionCode(field, value string) (string, *problem.FieldError) {
	v := strings.ToUpper(strings.TrimSpace(value))
	if !divCodeRe.MatchString(v) {
		e := Err(field, "INVALID_CODE", field+" must match ^[A-Z0-9_]{2,32}$")
		return v, &e
	}
	return v, nil
}

// Tags normalises tags and enforces at most max entries.
func Tags(field string, tags []string, max int) ([]string, *problem.FieldError) {
	if len(tags) > max {
		e := Err(field, "TOO_MANY_TAGS", field+" must contain at most "+itoa(max)+" entries")
		return tags, &e
	}
	out := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, t := range tags {
		v := strings.ToLower(strings.TrimSpace(t))
		if v == "" {
			continue
		}
		if !tagRe.MatchString(v) {
			e := Err(field, "INVALID_TAG", field+" entries must match ^[a-z0-9-]{2,30}$")
			return tags, &e
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out, nil
}

// OneOf validates an enum value, treating empty as absent.
func OneOf(field, value string, allowed ...string) *problem.FieldError {
	if value == "" {
		return nil
	}
	for _, a := range allowed {
		if value == a {
			return nil
		}
	}
	e := Err(field, "INVALID_VALUE", field+" must be one of "+strings.Join(allowed, ", "))
	return &e
}

// RequiredOneOf is OneOf with an emptiness failure.
func RequiredOneOf(field, value string, allowed ...string) *problem.FieldError {
	if value == "" {
		e := Err(field, "REQUIRED", field+" is required")
		return &e
	}
	return OneOf(field, value, allowed...)
}

// UUID validates a canonical UUID string.
func UUID(field, value string) *problem.FieldError {
	if strings.TrimSpace(value) == "" {
		e := Err(field, "REQUIRED", field+" is required")
		return &e
	}
	if _, err := parseUUID(value); err != nil {
		e := Err(field, "INVALID_UUID", field+" must be a valid UUID")
		return &e
	}
	return nil
}

// Pagination clamps and validates page/page_size plus optional search text.
type Pagination struct {
	Page     int
	PageSize int
	Q        string
}

// ParsePagination reads page/page_size/q. page defaults to 1, page_size to 20,
// max 100. q must be at least 2 characters after trim when provided.
func ParsePagination(pageRaw, sizeRaw, q string) (Pagination, []problem.FieldError) {
	p := Pagination{Page: 1, PageSize: 20}
	var errs []problem.FieldError
	if strings.TrimSpace(pageRaw) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(pageRaw))
		if err != nil || n < 1 {
			errs = append(errs, Err("page", "INVALID_PAGE", "page must be an integer greater than or equal to 1"))
		} else {
			p.Page = n
		}
	}
	if strings.TrimSpace(sizeRaw) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(sizeRaw))
		if err != nil || n < 1 || n > 100 {
			errs = append(errs, Err("page_size", "INVALID_PAGE_SIZE", "page_size must be between 1 and 100"))
		} else {
			p.PageSize = n
		}
	}
	p.Q = strings.TrimSpace(q)
	if p.Q != "" && utf8.RuneCountInString(p.Q) < 2 {
		errs = append(errs, Err("q", "INVALID_QUERY", "q must be at least 2 characters"))
	}
	if utf8.RuneCountInString(p.Q) > 150 {
		errs = append(errs, Err("q", "INVALID_QUERY", "q must be at most 150 characters"))
	}
	return p, errs
}

// Offset converts a page/page_size pair into a SQL OFFSET.
func (p Pagination) Offset() int32 { return int32((p.Page - 1) * p.PageSize) }

// EscapeLike escapes LIKE wildcards so user input cannot broaden a search.
func EscapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// SearchPattern returns a safe contains-pattern for ILIKE.
func SearchPattern(s string) string { return "%" + EscapeLike(s) + "%" }

// Time parses an optional RFC 3339 timestamp and normalises to UTC.
func Time(field, value string) (*time.Time, *problem.FieldError) {
	v := strings.TrimSpace(value)
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		e := Err(field, "INVALID_TIMESTAMP", field+" must be an RFC 3339 timestamp")
		return nil, &e
	}
	u := t.UTC()
	return &u, nil
}

// IntRange validates an inclusive integer range.
func IntRange(field string, value, min, max int) *problem.FieldError {
	if value < min || value > max {
		e := Err(field, "OUT_OF_RANGE", field+" must be between "+itoa(min)+" and "+itoa(max))
		return &e
	}
	return nil
}

func itoa(n int) string { return strconv.Itoa(n) }

func parseUUID(s string) (string, error) {
	s = strings.TrimSpace(s)
	// Delegate to the uuid package without importing it here for a single check.
	if len(s) != 36 {
		return "", errInvalidUUID
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return "", errInvalidUUID
			}
		default:
			if !isHex(byte(c)) {
				return "", errInvalidUUID
			}
		}
	}
	return s, nil
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

type uuidError struct{}

func (uuidError) Error() string { return "invalid uuid" }

var errInvalidUUID = uuidError{}
