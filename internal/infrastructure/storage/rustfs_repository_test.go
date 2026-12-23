package storage

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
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

func TestPublicDownloadThroughRustFS(t *testing.T) {
	endpoint := os.Getenv("DORATOU_TEST_RUSTFS_ENDPOINT")
	if endpoint == "" {
		t.Skip("set DORATOU_TEST_RUSTFS_ENDPOINT for a disposable local RustFS instance")
	}
	host, _, err := net.SplitHostPort(endpoint)
	if err != nil || (host != "127.0.0.1" && host != "localhost") {
		t.Fatal("DORATOU_TEST_RUSTFS_ENDPOINT must be a loopback host and port")
	}

	bucket := "doratou-presign-test-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	gateway := httptest.NewTLSServer(&httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(&url.URL{Scheme: "http", Host: endpoint})
			request.Out.Host = request.In.Host
		},
	})
	t.Cleanup(gateway.Close)

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	storage, err := NewRustFSRepository(ctx, &Config{
		Endpoint: endpoint, AccessKeyID: "doratou-test", SecretAccessKey: "doratou-test-password",
		Bucket: bucket, PublicURLPrefix: gateway.URL + "/" + bucket,
	})
	if err != nil {
		t.Fatal(err)
	}
	repo := storage.(*rustFSRepository)
	key := "attachments/gallery_previews/photo #1.png"
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := repo.client.RemoveObject(cleanup, bucket, key, minio.RemoveObjectOptions{}); err != nil {
			t.Error(err)
		}
		if err := repo.client.RemoveBucket(cleanup, bucket); err != nil {
			t.Error(err)
		}
	})
	if _, err := repo.UploadFile(ctx, key, bytes.NewReader(photo.Bytes()), int64(photo.Len()), "image/png"); err != nil {
		t.Fatal(err)
	}

	urls, err := repo.GetPresignedURLsBatch(ctx, []string{key}, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urls[key], nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := gateway.Client().Do(req)
	if err != nil {
		t.Fatal("request for signed preview failed")
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !bytes.Equal(body, photo.Bytes()) || response.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("signed preview: got status %d, type %s, and %d bytes", response.StatusCode, response.Header.Get("Content-Type"), len(body))
	}

	unsigned := *req.URL
	unsigned.RawQuery = ""
	unsignedRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, unsigned.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	unsignedResponse, err := gateway.Client().Do(unsignedRequest)
	if err != nil {
		t.Fatal("request for unsigned preview failed")
	}
	defer unsignedResponse.Body.Close()
	if unsignedResponse.StatusCode != http.StatusForbidden {
		t.Fatalf("unsigned preview: got status %d, want 403", unsignedResponse.StatusCode)
	}
}
