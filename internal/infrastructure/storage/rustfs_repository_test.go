package storage

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPresignedDownloadsUsePublicStorageOrigin(t *testing.T) {
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || r.URL.Path != "/doratou-storage/" {
			t.Errorf("unexpected storage request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer internal.Close()

	endpoint := strings.TrimPrefix(internal.URL, "http://")
	repo, err := NewRustFSRepository(t.Context(), &Config{
		Endpoint: endpoint, AccessKeyID: "test-key", SecretAccessKey: "test-secret",
		Bucket: "doratou-storage", PublicURLPrefix: "https://storage.example.test/doratou-storage/",
	})
	if err != nil {
		t.Fatal(err)
	}
	key := "attachments/gallery_image/photo #1.png"
	batch, err := repo.GetPresignedURLsBatch(t.Context(), []string{key}, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	download, err := url.Parse(batch[key])
	if err != nil {
		t.Fatal(err)
	}
	query := download.Query()
	if download.Scheme != "https" || download.Host != "storage.example.test" || download.Path != "/doratou-storage/"+key ||
		query.Get("X-Amz-Signature") == "" || query.Get("X-Amz-SignedHeaders") != "host" || query.Get("X-Amz-Expires") != "900" {
		t.Fatalf("unexpected presigned download: %s", download)
	}

	rawUpload, err := repo.GetPresignedUploadURL(t.Context(), key, 100, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	upload, err := url.Parse(rawUpload)
	if err != nil {
		t.Fatal(err)
	}
	if upload.Host != endpoint || upload.Scheme != "http" || upload.Path != download.Path {
		t.Fatalf("upload endpoint or object path changed: %s", upload)
	}
}
