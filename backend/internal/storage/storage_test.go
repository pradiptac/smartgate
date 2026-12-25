package storage_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/storage"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

const pdf = "application/pdf"

func send(t *testing.T, u storage.Upload, contentType, body string) int {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), u.Method, u.URL, strings.NewReader(body))
	testkit.Must(t, err)
	r.Header.Set("Content-Type", contentType)
	response, err := http.DefaultClient.Do(r)
	testkit.Must(t, err)
	testkit.Must(t, response.Body.Close())
	return response.StatusCode
}

func TestUploadLinkIsGoodForOneFileOnly(t *testing.T) {
	t.Parallel()
	s, ctx := testkit.Store(t), context.Background()
	key := "test/" + uuid.NewString()
	upload, err := s.PresignUpload(ctx, key, pdf, 5, time.Minute)
	testkit.Must(t, err)

	elsewhere := upload
	elsewhere.URL = strings.Replace(upload.URL, key, key+"x", 1)
	for name, status := range map[string]int{
		"larger":        send(t, upload, pdf, "123456"),
		"smaller":       send(t, upload, pdf, "1234"),
		"other type":    send(t, upload, "text/html", "12345"),
		"other key":     send(t, elsewhere, pdf, "12345"),
		"without a key": send(t, storage.Upload{Method: "PUT", URL: strings.Split(upload.URL, "?")[0]}, pdf, "12345"),
	} {
		if status < 400 || status >= 500 {
			t.Errorf("%s: got %d", name, status)
		}
	}
	if _, err := s.Get(ctx, key); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("something was stored: %v", err)
	}
	if status := send(t, upload, pdf, "12345"); status != 200 {
		t.Fatalf("the right file: got %d", status)
	}
	body, err := s.Get(ctx, key)
	testkit.Must(t, err)
	defer body.Close() //nolint:errcheck // Test code.
	if data, _ := io.ReadAll(body); string(data) != "12345" {
		t.Fatalf("read %q", data)
	}

	expired, err := s.PresignUpload(ctx, key, pdf, 5, time.Second)
	testkit.Must(t, err)
	time.Sleep(2100 * time.Millisecond)
	if status := send(t, expired, pdf, "12345"); status != 403 {
		t.Fatalf("expired link: got %d", status)
	}
}

func TestFilesCanOnlyBeReadWithALink(t *testing.T) {
	t.Parallel()
	s, ctx := testkit.Store(t), context.Background()
	key := "test/" + uuid.NewString()
	testkit.Must(t, s.Put(ctx, key, "text/html", []byte("hello")))
	link, err := s.PresignDownload(ctx, key, pdf, time.Minute)
	testkit.Must(t, err)
	get := func(url string) (int, http.Header) {
		t.Helper()
		r, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		testkit.Must(t, err)
		response, err := http.DefaultClient.Do(r)
		testkit.Must(t, err)
		testkit.Must(t, response.Body.Close())
		return response.StatusCode, response.Header
	}
	if status, _ := get(strings.Split(link, "?")[0]); status != 403 {
		t.Errorf("without a signature: got %d", status)
	}
	if status, h := get(link); status != 200 || h.Get("Content-Type") != pdf || h.Get("Cache-Control") != "private, no-store" {
		t.Errorf("with a signature: got %d %v", status, h)
	}
	testkit.Must(t, s.Delete(ctx, key, key+"-never-existed"))
	if status, _ := get(link); status != 404 {
		t.Errorf("after deletion: got %d", status)
	}
}

func TestOnlyOurWebAppsMayUploadFromABrowser(t *testing.T) {
	t.Parallel()
	s := testkit.Store(t)
	upload, err := s.PresignUpload(context.Background(), "test/"+uuid.NewString(), pdf, 5, time.Minute)
	testkit.Must(t, err)
	for origin, want := range map[string]string{testkit.WebOrigin: testkit.WebOrigin, "https://evil.example": ""} {
		r, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, upload.URL, nil)
		testkit.Must(t, err)
		r.Header.Set("Origin", origin)
		r.Header.Set("Access-Control-Request-Method", "PUT")
		r.Header.Set("Access-Control-Request-Headers", "content-type")
		response, err := http.DefaultClient.Do(r)
		testkit.Must(t, err)
		testkit.Must(t, response.Body.Close())
		if got := response.Header.Get("Access-Control-Allow-Origin"); got != want {
			t.Errorf("%s: got %q", origin, got)
		}
	}
}
