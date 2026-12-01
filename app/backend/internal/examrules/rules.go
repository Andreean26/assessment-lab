// Package examrules owns the canonical proctoring-rules document so the
// portal and the attempt engine hash exactly the same bytes.
package examrules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
)

const TemplateVersion = "2026-11-01"

type Section struct {
	Position        int  `json:"position"`
	DurationMinutes *int `json:"duration_minutes"`
}

type document struct {
	TemplateVersion    string    `json:"template_version"`
	ProctoringLevel    string    `json:"proctoring_level"`
	ViolationThreshold *int16    `json:"violation_threshold"`
	ViolationAction    string    `json:"violation_action"`
	Sections           []Section `json:"sections"`
}

// VersionHash is the SHA-256 hex of the canonical rules JSON.
func VersionHash(level string, threshold *int16, action string, sections []Section) string {
	doc := document{TemplateVersion: TemplateVersion, ProctoringLevel: level, ViolationThreshold: threshold, ViolationAction: action, Sections: sections}
	raw, _ := json.Marshal(doc)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Text renders the Indonesian rules for a group.
func Text(level string, threshold *int16, action string) string {
	var text string
	if level == "BASIC" {
		text = "Selama ujian, sistem mencatat sinyal fokus dan aktivitas salin atau tempel. Anda tidak diwajibkan berada dalam mode layar penuh."
	} else {
		text = "Selama ujian Anda wajib berada dalam mode layar penuh, tidak boleh menyalin atau menempel teks, tidak boleh berpindah tab atau jendela, dan hanya boleh memakai satu perangkat."
	}
	text += " Setiap pelanggaran dicatat."
	if threshold != nil {
		if action == "AUTO_SUBMIT" {
			text += " Setelah " + strconv.Itoa(int(*threshold)) + " pelanggaran, ujian akan dikirim otomatis."
		} else {
			text += " Setelah " + strconv.Itoa(int(*threshold)) + " pelanggaran, ujian ditandai untuk ditinjau HR."
		}
	}
	text += " Sistem tidak dapat mendeteksi perangkat kedua; catatan ini adalah indikasi, bukan bukti."
	return text
}
