package router

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

type galleryHTTPService struct {
	adapter.GalleryService
	called bool
}

func (s *galleryHTTPService) CreateAlbum(_ context.Context, userID, groupID int64, q dto.CreateGalleryAlbumRequest) (*dto.GalleryAlbumResponse, error) {
	s.called = true
	return &dto.GalleryAlbumResponse{ID: 5, GroupID: groupID, Title: q.Title}, nil
}

func (s *galleryHTTPService) DeleteMedia(context.Context, int64, int64, int64, int64) error {
	return exception.ErrGalleryEditorRequired
}

func TestGalleryHTTPContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &galleryHTTPService{}
	engine := gin.New()
	auth := func(c *gin.Context) {
		if c.GetHeader("X-Test-Anonymous") != "true" {
			tokencontext.SetClaims(c, &jwt.Claims{UserID: 12})
		}
	}
	RegisterGalleryRoutes(engine.Group("/api/v1"), handler.NewGalleryHandler(svc), auth)
	if len(engine.Routes()) != 10 {
		t.Fatal("expected ten gallery domain routes")
	}
	for _, tc := range []struct {
		method, path, body string
		status             int
		code               string
		anonymous          bool
	}{
		{"POST", "/api/v1/groups/1/gallery/albums", `{"title":"سفر شمال"}`, 201, "", false},
		{"POST", "/api/v1/groups/0/gallery/albums", `{"title":"test"}`, 400, "BAD_REQUEST", false},
		{"POST", "/api/v1/groups/1/gallery/albums", `{"description":"missing title"}`, 400, "BAD_REQUEST", false},
		{"POST", "/api/v1/groups/1/gallery/albums", `{"title":"test"}`, 401, "MISSING_TOKEN", true},
		{"PATCH", "/api/v1/groups/1/gallery/albums/5/media/6", `{"rotation":45}`, 400, "BAD_REQUEST", false},
		{"DELETE", "/api/v1/groups/1/gallery/albums/5/media/6", "", 403, "GALLERY_EDITOR_REQUIRED", false},
	} {
		t.Run(tc.method+tc.path+tc.code, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			if tc.anonymous {
				request.Header.Set("X-Test-Anonymous", "true")
			}
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("want %d got %d: %s", tc.status, response.Code, response.Body.String())
			}
			var body map[string]any
			if e := json.Unmarshal(response.Body.Bytes(), &body); e != nil {
				t.Fatal(e)
			}
			if tc.code != "" {
				if body["code"] != tc.code || body["success"] != false {
					t.Fatal(body)
				}
			} else if body["success"] != true || body["data"] == nil {
				t.Fatal(body)
			}
		})
	}
	if !svc.called {
		t.Fatal("handler never called service")
	}
}
