// Package storage keeps files in a private bucket of any S3-compatible service.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"github.com/pradiptac/smartgate/backend/internal/metrics"
)

// Config says where the bucket is.
type Config struct {
	// Endpoint is how our own programs reach the service. Empty means Amazon S3.
	Endpoint string
	// PublicEndpoint is how browsers reach it. Empty means the same address.
	PublicEndpoint string
	Region         string
	Bucket         string
	AccessKey      string
	SecretKey      string
}

// ErrNotFound means that there is no file under a key.
var ErrNotFound = errors.New("file not found")

// Store is one bucket. Keys come from our own code and never from a client.
type Store struct {
	client  *s3.Client
	presign *s3.PresignClient
	bucket  string
}

// Open prepares a client. It does not connect.
func Open(c Config) *Store {
	client := func(endpoint string) *s3.Client {
		options := s3.Options{
			Region: c.Region, Credentials: credentials.NewStaticCredentialsProvider(c.AccessKey, c.SecretKey, ""),
			// Services other than Amazon's do not all understand the newer checksums.
			RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
			ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
		}
		if endpoint != "" {
			options.BaseEndpoint, options.UsePathStyle = &endpoint, true
		}
		return s3.New(options)
	}
	public := c.PublicEndpoint
	if public == "" {
		public = c.Endpoint
	}
	return &Store{client: client(c.Endpoint), presign: s3.NewPresignClient(client(public)), bucket: c.Bucket}
}

// Upload lets a browser send one file. The signature covers the key, the type and the
// exact size, so nothing else can be sent with it.
type Upload struct {
	URL       string            `json:"url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// PresignUpload allows an upload for a short time.
func (s *Store) PresignUpload(ctx context.Context, key, contentType string, size int64, lifetime time.Duration) (Upload, error) {
	request, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.bucket, Key: &key, ContentType: &contentType, ContentLength: &size,
	}, s3.WithPresignExpires(lifetime))
	if err != nil {
		return Upload{}, fmt.Errorf("presign upload: %w", err)
	}
	return Upload{
		URL: request.URL, Method: request.Method, Headers: map[string]string{"Content-Type": contentType},
		ExpiresAt: time.Now().Add(lifetime).UTC().Truncate(time.Second),
	}, nil
}

// PresignDownload returns a link that shows a file for a short time. The type is the one
// we checked, whatever the storage service recorded.
func (s *Store) PresignDownload(ctx context.Context, key, contentType string, lifetime time.Duration) (string, error) {
	return s.presignGet(ctx, key, contentType, "inline", lifetime)
}

// PresignSave returns a link that makes a browser save a file under a name.
func (s *Store) PresignSave(ctx context.Context, key, contentType, name string, lifetime time.Duration) (string, error) {
	return s.presignGet(ctx, key, contentType, mime.FormatMediaType("attachment", map[string]string{"filename": name}), lifetime)
}

func (s *Store) presignGet(ctx context.Context, key, contentType, disposition string, lifetime time.Duration) (string, error) {
	request, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: &s.bucket, Key: &key, ResponseContentType: &contentType,
		ResponseContentDisposition: &disposition, ResponseCacheControl: aws.String("private, no-store"),
	}, s3.WithPresignExpires(lifetime))
	if err != nil {
		return "", fmt.Errorf("presign download: %w", err)
	}
	return request.URL, nil
}

// Put stores a file.
func (s *Store) Put(ctx context.Context, key, contentType string, data []byte) error {
	return s.PutFile(ctx, key, contentType, bytes.NewReader(data), int64(len(data)))
}

// PutFile stores a file that need not be in memory.
func (s *Store) PutFile(ctx context.Context, key, contentType string, data io.ReadSeeker, size int64) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.bucket, Key: &key, ContentType: &contentType, ContentLength: &size, Body: data,
	})
	metrics.Storage("put", err)
	if err != nil {
		return fmt.Errorf("store file: %w", err)
	}
	return nil
}

// Get opens a file. The caller closes it and limits how much it reads.
func (s *Store) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	if errors.As(err, new(*types.NoSuchKey)) {
		metrics.Storage("get", nil)
		return nil, ErrNotFound
	}
	metrics.Storage("get", err)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	return out.Body, nil
}

// Delete removes files. A file that is already gone is not an error.
func (s *Store) Delete(ctx context.Context, keys ...string) error {
	for _, key := range keys {
		_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key})
		if hasCode(err, "NoSuchKey") {
			err = nil
		}
		metrics.Storage("delete", err)
		if err != nil {
			return fmt.Errorf("delete file: %w", err)
		}
	}
	return nil
}

// Prepare creates the bucket if it is missing, and lets the given web origins upload to it
// from a browser. Nobody can read anything without a signed link.
func (s *Store) Prepare(ctx context.Context, origins []string) error {
	_, err := s.client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &s.bucket})
	if err != nil && !hasCode(err, "BucketAlreadyOwnedByYou") && !hasCode(err, "BucketAlreadyExists") {
		return fmt.Errorf("create bucket: %w", err)
	}
	if len(origins) == 0 {
		return nil
	}
	_, err = s.client.PutBucketCors(ctx, &s3.PutBucketCorsInput{Bucket: &s.bucket, CORSConfiguration: &types.CORSConfiguration{
		CORSRules: []types.CORSRule{{
			AllowedOrigins: origins, AllowedMethods: []string{http.MethodPut}, AllowedHeaders: []string{"Content-Type"},
			MaxAgeSeconds: aws.Int32(600),
		}},
	}})
	if err != nil {
		return fmt.Errorf("allow uploads from browsers: %w", err)
	}
	return nil
}

func hasCode(err error, code string) bool {
	var known smithy.APIError
	return errors.As(err, &known) && known.ErrorCode() == code
}
