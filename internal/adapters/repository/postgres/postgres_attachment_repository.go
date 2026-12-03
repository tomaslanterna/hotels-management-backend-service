package postgres

import (
	"context"
	"database/sql"

	"github.com/lib/pq"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

type attachmentRepository struct {
	db *sql.DB
}

func NewAttachmentRepository(db *sql.DB) ports.AttachmentRepository {
	return &attachmentRepository{db: db}
}

func (r *attachmentRepository) Create(ctx context.Context, a domain.StoredAttachment) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO attachments (id, hotel_id, owner_type, owner_id, storage_key, content_type, size_bytes, uploaded_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		a.ID, a.HotelID, string(a.OwnerType), a.OwnerID, a.StorageKey, a.ContentType, a.SizeBytes, a.UploadedBy, a.CreatedAt)
	return wrap(mapErr(err, "adjunto no encontrado"), "guardando adjunto")
}

func (r *attachmentRepository) ListByOwners(ctx context.Context, hotelID string, owner domain.AttachmentOwner, ownerIDs []string) ([]domain.StoredAttachment, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, hotel_id, owner_type, owner_id, storage_key, content_type, size_bytes, COALESCE(uploaded_by, ''), created_at
		FROM attachments
		WHERE hotel_id = $1 AND owner_type = $2 AND owner_id = ANY($3)
		ORDER BY created_at
		LIMIT 5000`, hotelID, string(owner), pq.Array(ownerIDs))
	if err != nil {
		return nil, wrap(err, "listando adjuntos")
	}
	defer rows.Close()
	var out []domain.StoredAttachment
	for rows.Next() {
		var a domain.StoredAttachment
		if err := rows.Scan(&a.ID, &a.HotelID, &a.OwnerType, &a.OwnerID, &a.StorageKey, &a.ContentType, &a.SizeBytes, &a.UploadedBy, &a.CreatedAt); err != nil {
			return nil, wrap(err, "leyendo adjuntos")
		}
		out = append(out, a)
	}
	return out, wrap(rows.Err(), "leyendo adjuntos")
}

func (r *attachmentRepository) CountByOwner(ctx context.Context, hotelID string, owner domain.AttachmentOwner, ownerID string) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM attachments WHERE hotel_id = $1 AND owner_type = $2 AND owner_id = $3`,
		hotelID, string(owner), ownerID).Scan(&n)
	return n, wrap(err, "contando adjuntos")
}
