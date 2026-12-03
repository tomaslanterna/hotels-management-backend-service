// Package firebase implementa los puertos de avisos push (FCM) y de
// almacenamiento de fotos (Firebase Storage) con el Admin SDK.
package firebase

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"cloud.google.com/go/storage"
	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"google.golang.org/api/option"

	"hotels-management-backend-service/internal/core/domain"
)

// Config: credenciales como JSON (FIREBASE_CREDENTIALS_JSON) o archivo
// (FIREBASE_CREDENTIALS_FILE). Sin credenciales, NewApp devuelve nil (modo simulación).
type Config struct {
	CredentialsJSON string
	CredentialsFile string
	StorageBucket   string
}

// NewApp inicializa Firebase. Devuelve (nil, nil) si no hay credenciales.
func NewApp(ctx context.Context, cfg Config) (*firebase.App, error) {
	var opts []option.ClientOption
	switch {
	case cfg.CredentialsJSON != "":
		opts = append(opts, option.WithCredentialsJSON([]byte(cfg.CredentialsJSON)))
	case cfg.CredentialsFile != "":
		opts = append(opts, option.WithCredentialsFile(cfg.CredentialsFile))
	default:
		return nil, nil
	}
	var fbCfg *firebase.Config
	if cfg.StorageBucket != "" {
		fbCfg = &firebase.Config{StorageBucket: cfg.StorageBucket}
	}
	app, err := firebase.NewApp(ctx, fbCfg, opts...)
	if err != nil {
		return nil, fmt.Errorf("inicializando Firebase: %w", err)
	}
	return app, nil
}

// PushSender implementa ports.PushSender con FCM.
type PushSender struct {
	client *messaging.Client
}

func NewPushSender(ctx context.Context, app *firebase.App) (*PushSender, error) {
	c, err := app.Messaging(ctx)
	if err != nil {
		return nil, fmt.Errorf("cliente FCM: %w", err)
	}
	return &PushSender{client: c}, nil
}

func (s *PushSender) Send(ctx context.Context, msg domain.PushMessage) error {
	for start := 0; start < len(msg.Tokens); start += 500 { // límite de FCM por envío
		end := min(start+500, len(msg.Tokens))
		resp, err := s.client.SendEachForMulticast(ctx, &messaging.MulticastMessage{
			Tokens:       msg.Tokens[start:end],
			Notification: &messaging.Notification{Title: msg.Title, Body: msg.Body},
			Data:         msg.Data,
			Android: &messaging.AndroidConfig{
				Priority:     "high",
				Notification: &messaging.AndroidNotification{Sound: "default", ClickAction: "OPEN_ORDER_DETAIL"},
			},
		})
		if err != nil {
			return fmt.Errorf("enviando push: %w", err)
		}
		slog.InfoContext(ctx, "push enviado", "ok", resp.SuccessCount, "failed", resp.FailureCount, "type", msg.Data["type"])
	}
	return nil
}

// Storage implementa ports.FileStorage con Firebase Storage (Cloud Storage).
type Storage struct {
	bucket *storage.BucketHandle
}

func NewStorage(ctx context.Context, app *firebase.App, bucket string) (*Storage, error) {
	if bucket == "" {
		return nil, errors.New("falta FIREBASE_STORAGE_BUCKET")
	}
	c, err := app.Storage(ctx)
	if err != nil {
		return nil, fmt.Errorf("cliente de Storage: %w", err)
	}
	b, err := c.Bucket(bucket)
	if err != nil {
		return nil, fmt.Errorf("bucket de Storage: %w", err)
	}
	return &Storage{bucket: b}, nil
}

func (s *Storage) Put(ctx context.Context, key, contentType string, data []byte) error {
	w := s.bucket.Object(key).NewWriter(ctx)
	w.ContentType = contentType
	w.CacheControl = "private, max-age=3600"
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return fmt.Errorf("subiendo foto: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("subiendo foto: %w", err)
	}
	return nil
}

func (s *Storage) SignedURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	return s.bucket.SignedURL(key, &storage.SignedURLOptions{
		Method:  "GET",
		Expires: time.Now().Add(ttl),
		Scheme:  storage.SigningSchemeV4,
	})
}

var _ io.Writer = (*storage.Writer)(nil)
