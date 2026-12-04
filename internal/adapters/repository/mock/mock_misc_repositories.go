package mock

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"hotels-management-backend-service/internal/core/domain"
	"hotels-management-backend-service/internal/core/ports"
)

// ── Adjuntos ────────────────────────────────────────────────────────────────

type attachmentRepository struct{ s *Store }

func NewAttachmentRepository(s *Store) ports.AttachmentRepository { return &attachmentRepository{s: s} }

func (r *attachmentRepository) Create(_ context.Context, a domain.StoredAttachment) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.attach = append(r.s.attach, a)
	return nil
}

func (r *attachmentRepository) ListByOwners(_ context.Context, hotelID string, owner domain.AttachmentOwner, ids []string) ([]domain.StoredAttachment, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	var out []domain.StoredAttachment
	for _, a := range r.s.attach {
		if a.HotelID == hotelID && a.OwnerType == owner && set[a.OwnerID] {
			out = append(out, a)
		}
	}
	return out, nil
}

func (r *attachmentRepository) CountByOwner(_ context.Context, hotelID string, owner domain.AttachmentOwner, id string) (int, error) {
	list, _ := r.ListByOwners(context.Background(), hotelID, owner, []string{id})
	return len(list), nil
}

// FileStorage guarda los archivos en memoria.
type FileStorage struct {
	mu    sync.Mutex
	Files map[string][]byte
}

func NewFileStorage() *FileStorage { return &FileStorage{Files: map[string][]byte{}} }

func (f *FileStorage) Put(_ context.Context, key, _ string, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Files[key] = data
	return nil
}

func (f *FileStorage) SignedURL(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://storage.test/" + key + "?signed=1", nil
}

// ── Notificaciones ──────────────────────────────────────────────────────────

type notificationRepository struct{ s *Store }

func NewNotificationRepository(s *Store) ports.NotificationRepository {
	return &notificationRepository{s: s}
}

func (r *notificationRepository) SaveSubscription(_ context.Context, sub domain.PushSubscription) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	r.s.subs[sub.Token] = sub
	return nil
}

func (r *notificationRepository) TokensForUsers(_ context.Context, hotelID string, userIDs []string) ([]string, error) {
	want := map[string]bool{}
	for _, id := range userIDs {
		want[id] = true
	}
	return r.tokens(hotelID, func(u *userRow) bool { return want[u.ID] }), nil
}

func (r *notificationRepository) TokensForRoles(_ context.Context, hotelID string, roles []domain.Role) ([]string, error) {
	return r.tokens(hotelID, func(u *userRow) bool { return containsRole(roles, u.Role) }), nil
}

func (r *notificationRepository) tokens(hotelID string, match func(*userRow) bool) []string {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	var out []string
	for _, sub := range r.s.subs {
		u, ok := r.s.users[sub.UserID]
		if ok && sub.HotelID == hotelID && u.InHotel(hotelID) && u.Active && match(u) {
			out = append(out, sub.Token)
		}
	}
	sort.Strings(out)
	return out
}

// PushSender registra los avisos enviados (para verificarlos en los tests).
type PushSender struct {
	mu   sync.Mutex
	Sent []domain.PushMessage
}

func (p *PushSender) Send(_ context.Context, m domain.PushMessage) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Sent = append(p.Sent, m)
	return nil
}

func (p *PushSender) Messages() []domain.PushMessage {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]domain.PushMessage(nil), p.Sent...)
}

// ── Avisos dentro de la app ─────────────────────────────────────────────────

type inboxRow struct {
	hotelID, userID string
	n               domain.InboxNotification
}

func (r *notificationRepository) AddInbox(_ context.Context, items []domain.NewInboxNotification) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	for _, it := range items {
		u, ok := r.s.users[it.UserID]
		if !ok || !u.Active || !u.InHotel(it.HotelID) {
			continue
		}
		r.s.inbox = append(r.s.inbox, inboxRow{hotelID: it.HotelID, userID: it.UserID, n: domain.InboxNotification{
			ID: uuid.NewString(), Type: it.Type, OrderID: it.OrderID, Title: it.Title, Body: it.Body, CreatedAt: it.CreatedAt,
		}})
	}
	return nil
}

func (r *notificationRepository) ListInbox(_ context.Context, hotelID, userID string, limit int) ([]domain.InboxNotification, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	out := []domain.InboxNotification{}
	// de la más nueva a la más vieja (se agregan en orden)
	for i := len(r.s.inbox) - 1; i >= 0 && len(out) < limit; i-- {
		row := r.s.inbox[i]
		if row.hotelID == hotelID && row.userID == userID {
			out = append(out, row.n)
		}
	}
	return out, nil
}

func (r *notificationRepository) UnreadCount(_ context.Context, hotelID, userID string) (int, error) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	n := 0
	for _, row := range r.s.inbox {
		if row.hotelID == hotelID && row.userID == userID && row.n.ReadAt == nil {
			n++
		}
	}
	return n, nil
}

func (r *notificationRepository) MarkRead(_ context.Context, hotelID, userID string, ids []string, at time.Time) error {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	for i := range r.s.inbox {
		row := &r.s.inbox[i]
		if row.hotelID == hotelID && row.userID == userID && row.n.ReadAt == nil && (len(ids) == 0 || want[row.n.ID]) {
			t := at
			row.n.ReadAt = &t
		}
	}
	return nil
}
