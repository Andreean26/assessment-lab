// Package pii implements the documented PII masking rules. Masking happens in
// the backend serializer, never in the UI.
package pii

import "strings"

// MaskEmail keeps the first and last rune of the local part and the domain.
// andi.contoh@example.com -> a***h@example.com
func MaskEmail(email string) string {
	at := strings.LastIndexByte(email, '@')
	if at <= 0 {
		if email == "" {
			return ""
		}
		return "***"
	}
	local, domain := email[:at], email[at+1:]
	runes := []rune(local)
	switch len(runes) {
	case 0:
		return "***@" + domain
	case 1:
		return "*@" + domain
	case 2:
		return string(runes[0]) + "*@" + domain
	default:
		return string(runes[0]) + "***" + string(runes[len(runes)-1]) + "@" + domain
	}
}

// MaskPhone keeps the first 5 characters and the last 2 digits.
// +6281200000006 -> +6281******06
func MaskPhone(phone string) string {
	if phone == "" {
		return ""
	}
	if len(phone) < 8 {
		return "***"
	}
	return phone[:5] + "******" + phone[len(phone)-2:]
}

// MaskName keeps the first rune of each word: "Maya Contoh" -> "M*** C***".
func MaskName(name string) string {
	words := strings.Fields(name)
	if len(words) == 0 {
		return ""
	}
	out := make([]string, 0, len(words))
	for _, w := range words {
		r := []rune(w)
		out = append(out, string(r[0])+"***")
	}
	return strings.Join(out, " ")
}
