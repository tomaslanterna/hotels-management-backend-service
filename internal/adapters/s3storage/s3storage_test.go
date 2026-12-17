package s3storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"hotels-management-backend-service/internal/core/ports"
)

var _ ports.FileStorage = (*Storage)(nil)

func testConfig() aws.Config {
	return aws.Config{
		Region:      "sa-east-1",
		Credentials: credentials.NewStaticCredentialsProvider("AKIDEXAMPLE", "secreto-de-prueba", ""),
	}
}

func TestPutSendsTheObject(t *testing.T) {
	var gotMethod, gotPath, gotType, gotCache string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		gotType, gotCache = r.Header.Get("Content-Type"), r.Header.Get("Cache-Control")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	st := New(testConfig(), "fotos", func(o *s3.Options) {
		o.BaseEndpoint = aws.String(srv.URL)
		o.UsePathStyle = true
	})
	if err := st.Put(context.Background(), "hotels/h1/kenfix_review/r1/f1.jpeg", "image/jpeg", []byte("jpeg")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if gotMethod != http.MethodPut || gotPath != "/fotos/hotels/h1/kenfix_review/r1/f1.jpeg" {
		t.Fatalf("pedido %s %s", gotMethod, gotPath)
	}
	if gotType != "image/jpeg" || gotCache != "private, max-age=3600" {
		t.Fatalf("cabeceras: Content-Type %q, Cache-Control %q", gotType, gotCache)
	}
	if !strings.Contains(string(gotBody), "jpeg") {
		t.Fatalf("cuerpo: %q", gotBody)
	}
}

func TestPutReportsErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	st := New(testConfig(), "fotos", func(o *s3.Options) {
		o.BaseEndpoint = aws.String(srv.URL)
		o.UsePathStyle = true
		o.RetryMaxAttempts = 1
	})
	if err := st.Put(context.Background(), "k.jpeg", "image/jpeg", []byte("x")); err == nil {
		t.Fatal("se esperaba un error")
	}
}

func TestSignedURLIsAPresignedGet(t *testing.T) {
	st := New(testConfig(), "fotos")
	raw, err := st.SignedURL(context.Background(), "hotels/h1/kenfix_review/r1/f1.jpeg", time.Hour)
	if err != nil {
		t.Fatalf("SignedURL: %v", err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("URL inválida: %v", err)
	}
	if u.Scheme != "https" || u.Host != "fotos.s3.sa-east-1.amazonaws.com" || u.Path != "/hotels/h1/kenfix_review/r1/f1.jpeg" {
		t.Fatalf("URL %s", raw)
	}
	q := u.Query()
	if q.Get("X-Amz-Expires") != "3600" || q.Get("X-Amz-Signature") == "" {
		t.Fatalf("faltan la vigencia o la firma: %s", raw)
	}
}

func TestNewFromEnvNeedsBucketAndRegion(t *testing.T) {
	if _, err := NewFromEnv(context.Background(), "", "sa-east-1"); err == nil {
		t.Fatal("sin bucket tendría que fallar")
	}
	if _, err := NewFromEnv(context.Background(), "fotos", ""); err == nil {
		t.Fatal("sin región tendría que fallar")
	}
}
