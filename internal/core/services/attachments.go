package services

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// photoURLTTL es cuánto dura la URL firmada de una foto.
const photoURLTTL = time.Hour

// attachmentStore guarda fotos en el FileStorage y su referencia en la base.
// Lo usan los services de órdenes, novedades y controles después de verificar
// que el usuario puede ver el recurso dueño de la foto.
type attachmentStore struct {
	repo    ports.AttachmentRepository
	storage ports.FileStorage // nil si Storage no está configurado
	now     ports.Clock
}

func newAttachmentStore(repo ports.AttachmentRepository, storage ports.FileStorage, now ports.Clock) *attachmentStore {
	if now == nil {
		now = time.Now
	}
	return &attachmentStore{repo: repo, storage: storage, now: now}
}

func (s *attachmentStore) enabled() bool { return s != nil && s.storage != nil && s.repo != nil }

func (s *attachmentStore) save(ctx context.Context, hotelID string, owner domain.AttachmentOwner, ownerID, userID string, data []byte) (*domain.Attachment, error) {
	if !s.enabled() {
		return nil, domain.Unavailable("el almacenamiento de fotos no está configurado")
	}
	contentType, err := domain.DetectImageType(data)
	if err != nil {
		return nil, err
	}
	n, err := s.repo.CountByOwner(ctx, hotelID, owner, ownerID)
	if err != nil {
		return nil, err
	}
	if n >= domain.MaxAttachmentsPerOwner {
		return nil, domain.Validation("se alcanzó el máximo de fotos")
	}
	id := uuid.NewString()
	ext := strings.TrimPrefix(contentType, "image/")
	key := "hotels/" + hotelID + "/" + strings.ToLower(string(owner)) + "/" + ownerID + "/" + id + "." + ext
	if err := s.storage.Put(ctx, key, contentType, data); err != nil {
		return nil, err
	}
	stored := domain.StoredAttachment{
		ID: id, HotelID: hotelID, OwnerType: owner, OwnerID: ownerID, StorageKey: key,
		ContentType: contentType, SizeBytes: len(data), UploadedBy: userID, CreatedAt: s.now(),
	}
	if err := s.repo.Create(ctx, stored); err != nil {
		return nil, err
	}
	return s.toPublic(ctx, stored), nil
}

// photos devuelve las fotos de varios dueños, con URL firmada, agrupadas por dueño.
func (s *attachmentStore) photos(ctx context.Context, hotelID string, owner domain.AttachmentOwner, ownerIDs []string) map[string][]domain.Attachment {
	out := map[string][]domain.Attachment{}
	if !s.enabled() || len(ownerIDs) == 0 {
		return out
	}
	rows, err := s.repo.ListByOwners(ctx, hotelID, owner, ownerIDs)
	if err != nil {
		slog.ErrorContext(ctx, "no se pudieron leer las fotos", "err", err, "owner", owner)
		return out
	}
	for _, r := range rows {
		out[r.OwnerID] = append(out[r.OwnerID], *s.toPublic(ctx, r))
	}
	return out
}

func (s *attachmentStore) toPublic(ctx context.Context, a domain.StoredAttachment) *domain.Attachment {
	url, err := s.storage.SignedURL(ctx, a.StorageKey, photoURLTTL)
	if err != nil {
		slog.ErrorContext(ctx, "no se pudo firmar la URL de una foto", "err", err, "attachment_id", a.ID)
	}
	return &domain.Attachment{ID: a.ID, ContentType: a.ContentType, SizeBytes: a.SizeBytes, URL: url, CreatedAt: a.CreatedAt}
}
