package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var (
	pngSignature  = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	jpegSignature = []byte{0xFF, 0xD8, 0xFF}
)

// DetectContentType returns the image MIME from magic bytes. SVG, HTML, and
// polyglots are rejected because only raster signatures are accepted.
func DetectContentType(head []byte) (string, bool) {
	switch {
	case len(head) >= 8 && bytes.Equal(head[:8], pngSignature):
		return "image/png", true
	case len(head) >= 3 && bytes.Equal(head[:3], jpegSignature):
		return "image/jpeg", true
	case len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")):
		return "image/webp", true
	default:
		return "", false
	}
}

// ExtensionFor maps a detected content type to an object-key extension.
func ExtensionFor(contentType string) string {
	switch contentType {
	case "image/png":
		return "png"
	case "image/jpeg":
		return "jpg"
	case "image/webp":
		return "webp"
	default:
		return "bin"
	}
}

// ObjectKey builds questions/{yyyy}/{mm}/{uuidv7}.{ext}; client filenames are
// never used as keys.
func ObjectKey(now time.Time, id uuid.UUID, contentType string) string {
	return fmt.Sprintf("questions/%04d/%02d/%s.%s", now.UTC().Year(), int(now.UTC().Month()), id.String(), ExtensionFor(contentType))
}

// Checksum returns the lowercase hex SHA-256 of the payload.
func Checksum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ErrNotFound is returned when a media row does not exist.
var ErrNotFound = errors.New("media not found")
