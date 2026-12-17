// Package s3storage guarda las fotos en un bucket privado de Amazon S3 y las
// sirve con URLs prefirmadas. Las credenciales salen de la cadena por defecto
// del SDK (en la EC2, el rol de la instancia).
package s3storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// credentialsWindow: las credenciales temporales se renuevan cuando les queda
// menos que esto. Una URL firmada deja de servir cuando vencen las credenciales
// que la firmaron, así que tiene que cubrir la hora de vida de las URLs.
const credentialsWindow = 70 * time.Minute

// Storage implementa ports.FileStorage con S3.
type Storage struct {
	bucket  string
	client  *s3.Client
	presign *s3.PresignClient
}

// NewFromEnv arma el cliente con la cadena de credenciales por defecto.
func NewFromEnv(ctx context.Context, bucket, region string) (*Storage, error) {
	if bucket == "" || region == "" {
		return nil, errors.New("S3 de fotos: faltan el bucket o la región")
	}
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region),
		config.WithCredentialsCacheOptions(func(o *aws.CredentialsCacheOptions) { o.ExpiryWindow = credentialsWindow }))
	if err != nil {
		return nil, fmt.Errorf("configuración de AWS: %w", err)
	}
	return New(cfg, bucket), nil
}

// New usa una configuración ya armada (los tests apuntan a un servidor local).
func New(cfg aws.Config, bucket string, opts ...func(*s3.Options)) *Storage {
	c := s3.NewFromConfig(cfg, opts...)
	return &Storage{bucket: bucket, client: c, presign: s3.NewPresignClient(c)}
}

func (s *Storage) Put(ctx context.Context, key, contentType string, data []byte) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		Body:          bytes.NewReader(data),
		ContentLength: aws.Int64(int64(len(data))),
		ContentType:   aws.String(contentType),
		CacheControl:  aws.String("private, max-age=3600"),
	})
	if err != nil {
		return fmt.Errorf("subiendo foto: %w", err)
	}
	return nil
}

func (s *Storage) SignedURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	req, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)},
		s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("firmando la URL de la foto: %w", err)
	}
	return req.URL, nil
}
