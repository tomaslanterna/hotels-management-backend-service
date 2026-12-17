package domain

import (
	"bytes"
	"encoding/base64"
	"strings"
	"time"
)

type AttachmentOwner string

const (
	OwnerOrder        AttachmentOwner = "ORDER"
	OwnerLogbook      AttachmentOwner = "LOGBOOK"
	OwnerControlRun   AttachmentOwner = "CONTROL_RUN"
	OwnerKenfixReview AttachmentOwner = "KENFIX_REVIEW"
)

// MaxAttachmentBytes es el tamaño máximo de una foto (5 MB).
const MaxAttachmentBytes = 5 << 20

// MaxAttachmentsPerOwner limita las fotos por orden, novedad o control.
const MaxAttachmentsPerOwner = 10

// Attachment es una foto tal como la ve el cliente: URL firmada de corta duración.
type Attachment struct {
	ID          string    `json:"id"`
	ContentType string    `json:"contentType"`
	SizeBytes   int       `json:"sizeBytes"`
	URL         string    `json:"url"`
	CreatedAt   time.Time `json:"createdAt"`
}

// StoredAttachment es la fila guardada (sin URL).
type StoredAttachment struct {
	ID          string
	HotelID     string
	OwnerType   AttachmentOwner
	OwnerID     string
	StorageKey  string
	ContentType string
	SizeBytes   int
	UploadedBy  string
	CreatedAt   time.Time
}

// DetectImageType valida por contenido (no por la extensión ni el header) que
// sea JPEG, PNG o WEBP y devuelve el content type.
func DetectImageType(b []byte) (string, error) {
	switch {
	case len(b) == 0:
		return "", FieldError("file", "el archivo está vacío")
	case len(b) > MaxAttachmentBytes:
		return "", TooLarge("la foto no puede superar los 5 MB")
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg", nil
	case bytes.HasPrefix(b, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return "image/png", nil
	case len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp", nil
	}
	return "", FieldError("file", "solo se aceptan fotos JPEG, PNG o WEBP")
}

// DecodeDataURL decodifica una foto en base64, con o sin prefijo "data:image/...;base64,".
func DecodeDataURL(s string) ([]byte, error) {
	if i := strings.Index(s, ";base64,"); i >= 0 && strings.HasPrefix(s, "data:") {
		s = s[i+len(";base64,"):]
	}
	s = strings.TrimSpace(s)
	if base64.StdEncoding.DecodedLen(len(s)) > MaxAttachmentBytes+3 {
		return nil, TooLarge("la foto no puede superar los 5 MB")
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, FieldError("photoBase64", "la foto no está bien codificada en base64")
	}
	return b, nil
}
