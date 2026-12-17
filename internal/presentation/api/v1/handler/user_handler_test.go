package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/service"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/Doratou/Backend/internal/presentation/api/v1/router"
	"github.com/gin-gonic/gin"
)

type stubUserRepo struct {
	domainDB.UserRepository
	users map[int64]*entity.User
}

func (r *stubUserRepo) FindByID(_ context.Context, id int64) (*entity.User, error) {
	if u, ok := r.users[id]; ok {
		cp := *u
		if u.CardNumber != nil {
			c := *u.CardNumber
			cp.CardNumber = &c
		}
		return &cp, nil
	}
	return nil, exception.ErrUserNotFound
}

func (r *stubUserRepo) UpdateProfile(_ context.Context, userID int64, name string, cardNumber *string, cardVisibility enum.CardVisibility) error {
	u, ok := r.users[userID]
	if !ok {
		return exception.ErrUserNotFound
	}
	u.Name = name
	u.CardVisibility = cardVisibility
	if cardNumber != nil {
		c := *cardNumber
		u.CardNumber = &c
	} else {
		u.CardNumber = nil
	}
	return nil
}

type stubFriendshipRepo struct {
	domainDB.FriendshipRepository
	accepted map[int64]bool
}

func (r *stubFriendshipRepo) FindAcceptedFriendIDs(_ context.Context, _ int64, targetUserIDs []int64) (map[int64]bool, error) {
	out := make(map[int64]bool)
	for _, id := range targetUserIDs {
		if r.accepted[id] {
			out[id] = true
		}
	}
	return out, nil
}

func setupUserTestRouter(callerID int64, svc adapter.UserService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	apiV1 := r.Group("/api/v1")
	authMw := func(c *gin.Context) {
		if callerID > 0 {
			tokencontext.SetClaims(c, &jwt.Claims{UserID: callerID, Role: enum.UserRoleUser})
		}
		c.Next()
	}
	router.RegisterUserRoutes(apiV1, handler.NewUserHandler(svc), authMw)
	return r
}

func TestUserHandler_PatchAndGetMe_CardLifecycle(t *testing.T) {
	users := &stubUserRepo{users: map[int64]*entity.User{
		1: {
			BaseEntity:     entity.BaseEntity{ID: 1, CreatedAt: time.Now().UTC()},
			Name:           "Matin Test",
			FriendCode:     "DR-7K9M2",
			SystemRole:     enum.UserRoleUser,
			Status:         enum.UserStatusActive,
			CardVisibility: enum.CardVisibilityPrivate,
		},
	}}
	svc := service.NewUserService(users, &stubFriendshipRepo{}, nil, nil, nil, nil, nil)
	r := setupUserTestRouter(1, svc)

	// 1. Initial GET /me omits card_number and includes default PRIVATE card_visibility.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /me expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"card_number"`) {
		t.Fatalf("expected card_number omitted when unset, got %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"card_visibility":"PRIVATE"`) {
		t.Fatalf("expected default card_visibility PRIVATE, got %s", rec.Body.String())
	}

	// 2. PATCH /me sets valid 16-digit Luhn card number and PUBLIC visibility.
	rec = httptest.NewRecorder()
	body := `{"name":"Matin Updated","card_number":"6037997512345670","card_visibility":"PUBLIC"}`
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /me expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"card_number":"6037997512345670"`) || !strings.Contains(rec.Body.String(), `"card_visibility":"PUBLIC"`) {
		t.Fatalf("unexpected PATCH /me response: %s", rec.Body.String())
	}

	// 3. PATCH /me omitting card_number deletes the card number.
	rec = httptest.NewRecorder()
	body = `{"name":"Matin Updated","card_visibility":"FULL_PRIVATE"}`
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /me omit card expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"card_number"`) {
		t.Fatalf("expected card_number deleted & omitted after omit, got %s", rec.Body.String())
	}
	if users.users[1].CardNumber != nil {
		t.Fatalf("expected stored CardNumber nil after omit, got %v", *users.users[1].CardNumber)
	}

	// 4. PATCH /me rejects invalid Luhn card number with 400 USER_CARD_NUMBER_INVALID.
	rec = httptest.NewRecorder()
	body = `{"name":"Matin Updated","card_number":"6037997512345671","card_visibility":"PRIVATE"}`
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PATCH /me invalid card expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	var errResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
	if errResp["code"] != exception.ErrUserCardNumberInvalid.Code {
		t.Fatalf("expected error code %q, got %v", exception.ErrUserCardNumberInvalid.Code, errResp)
	}

	// 5. PATCH /me rejects missing required card_visibility with 400.
	rec = httptest.NewRecorder()
	body = `{"name":"Matin Updated","card_number":"6037997512345670"}`
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PATCH /me missing card_visibility expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestUserHandler_GetUserByID_RespectsCardVisibility(t *testing.T) {
	c2 := "6037997512345670"
	c3 := "6219861012345673"
	users := &stubUserRepo{users: map[int64]*entity.User{
		1: {BaseEntity: entity.BaseEntity{ID: 1}, Name: "Caller", Status: enum.UserStatusActive},
		2: {BaseEntity: entity.BaseEntity{ID: 2}, Name: "FriendPrivate", Status: enum.UserStatusActive, CardNumber: &c2, CardVisibility: enum.CardVisibilityPrivate},
		3: {BaseEntity: entity.BaseEntity{ID: 3}, Name: "StrangerPrivate", Status: enum.UserStatusActive, CardNumber: &c3, CardVisibility: enum.CardVisibilityPrivate},
	}}
	svc := service.NewUserService(users, &stubFriendshipRepo{accepted: map[int64]bool{2: true}}, nil, nil, nil, nil, nil)
	r := setupUserTestRouter(1, svc)

	// Accepted friend sees PRIVATE card.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/users/2", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"card_number":"6037997512345670"`) {
		t.Fatalf("expected friend to see PRIVATE card, code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Non-friend does not see PRIVATE card.
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/users/3", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"card_number"`) {
		t.Fatalf("expected stranger not to see PRIVATE card, code=%d body=%s", rec.Code, rec.Body.String())
	}
}
