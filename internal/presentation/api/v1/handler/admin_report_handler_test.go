package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/application/service"
	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/enum"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/Doratou/Backend/internal/infrastructure/eventbus/inmemory"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/Doratou/Backend/internal/presentation/api/v1/router"
	"github.com/gin-gonic/gin"
)

type stubReportRepo struct {
	domainDB.AdminReportRepository
	nextID     int64
	reports    map[int64]*entity.AdminReport
	users      map[int64]*entity.User
	groups     map[int64]*entity.Group
	lastFilter domainDB.ReportFilter
}

func newStubReportRepo(users map[int64]*entity.User, groups map[int64]*entity.Group) *stubReportRepo {
	return &stubReportRepo{
		nextID:  1,
		reports: make(map[int64]*entity.AdminReport),
		users:   users,
		groups:  groups,
	}
}

func (r *stubReportRepo) Create(_ context.Context, report *entity.AdminReport) error {
	now := time.Now().UTC()
	report.ID = r.nextID
	r.nextID++
	report.CreatedAt = now
	report.UpdatedAt = now
	cp := *report
	r.reports[report.ID] = &cp
	return nil
}

func (r *stubReportRepo) FindByID(_ context.Context, id int64) (*entity.AdminReport, error) {
	rep, ok := r.reports[id]
	if !ok {
		return nil, exception.ErrReportNotFound
	}
	cp := *rep
	return &cp, nil
}

func (r *stubReportRepo) FindByIDWithRelations(_ context.Context, id int64) (*entity.AdminReport, error) {
	rep, ok := r.reports[id]
	if !ok {
		return nil, exception.ErrReportNotFound
	}
	cp := *rep
	if cp.ReporterUserID != nil {
		cp.ReporterUser = r.users[*cp.ReporterUserID]
	}
	if cp.ReportedUserID != nil {
		cp.ReportedUser = r.users[*cp.ReportedUserID]
	}
	if cp.ReportedGroupID != nil {
		cp.ReportedGroup = r.groups[*cp.ReportedGroupID]
	}
	if cp.ReviewedByUserID != nil {
		cp.ReviewedByUser = r.users[*cp.ReviewedByUserID]
	}
	return &cp, nil
}

func (r *stubReportRepo) FindByReporter(_ context.Context, reporterID int64, _, _ int) ([]*entity.AdminReport, int64, error) {
	var out []*entity.AdminReport
	for _, rep := range r.reports {
		if rep.ReporterUserID != nil && *rep.ReporterUserID == reporterID {
			hydrated, _ := r.FindByIDWithRelations(context.Background(), rep.ID)
			out = append(out, hydrated)
		}
	}
	return out, int64(len(out)), nil
}

func (r *stubReportRepo) FindAll(_ context.Context, filter domainDB.ReportFilter, _, _ int) ([]*entity.AdminReport, int64, error) {
	r.lastFilter = filter
	var out []*entity.AdminReport
	for _, rep := range r.reports {
		hydrated, _ := r.FindByIDWithRelations(context.Background(), rep.ID)
		out = append(out, hydrated)
	}
	return out, int64(len(out)), nil
}

func (r *stubReportRepo) FindScreenshot(_ context.Context, id int64) (*entity.ReportScreenshot, error) {
	if report := r.reports[id]; report != nil && report.Screenshot != nil {
		return report.Screenshot, nil
	}
	return nil, exception.ErrReportScreenshotNotFound
}

func (r *stubReportRepo) HasGroupHistory(_ context.Context, userID, groupID int64) (bool, error) {
	return userID == 1 && groupID == 10, nil
}

func (r *stubReportRepo) ResolvePending(_ context.Context, id int64, reviewerID int64, response string, resolvedAt time.Time) error {
	rep, ok := r.reports[id]
	if !ok {
		return exception.ErrReportNotFound
	}
	rep.Status = enum.ReportStatusResolved
	rep.ReviewedByUserID = &reviewerID
	resp := response
	rep.Response = &resp
	rep.ResolvedAt = &resolvedAt
	rep.UpdatedAt = time.Now().UTC()
	return nil
}

type stubReportUserRepo struct {
	domainDB.UserRepository
	users map[int64]*entity.User
}

func (r *stubReportUserRepo) FindByID(_ context.Context, id int64) (*entity.User, error) {
	if u, ok := r.users[id]; ok {
		return u, nil
	}
	return nil, exception.ErrUserNotFound
}

func (r *stubReportUserRepo) ExistsByID(_ context.Context, id int64) (bool, error) {
	_, ok := r.users[id]
	return ok, nil
}

type stubReportGroupRepo struct {
	domainDB.GroupRepository
	groups map[int64]*entity.Group
}

func (r *stubReportGroupRepo) ExistsByID(_ context.Context, id int64) (bool, error) {
	_, ok := r.groups[id]
	return ok, nil
}

func setupReportHandlerRouter(callerID int64, role enum.UserRole, svc adapter.AdminReportService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	apiV1 := r.Group("/api/v1")
	authMw := func(c *gin.Context) {
		if callerID > 0 {
			tokencontext.SetClaims(c, &jwt.Claims{UserID: callerID, Role: role})
		}
		c.Next()
	}
	router.RegisterAdminReportRoutes(apiV1, handler.NewAdminReportHandler(svc), authMw)
	return r
}

func newReportHandlerTestSvc() (adapter.AdminReportService, *stubReportRepo) {
	users := map[int64]*entity.User{
		1: {BaseEntity: entity.BaseEntity{ID: 1}, Name: "Active User", Status: enum.UserStatusActive, SystemRole: enum.UserRoleUser},
		2: {BaseEntity: entity.BaseEntity{ID: 2}, Name: "Inactive User", Status: enum.UserStatusInactive, SystemRole: enum.UserRoleUser},
		9: {BaseEntity: entity.BaseEntity{ID: 9}, Name: "Admin User", Status: enum.UserStatusActive, SystemRole: enum.UserRoleAdmin},
	}
	groups := map[int64]*entity.Group{
		10: {BaseEntity: entity.BaseEntity{ID: 10}, Title: "Shiraz Trip", Status: enum.GroupStatusActive},
	}
	reportRepo := newStubReportRepo(users, groups)
	bus := inmemory.NewInMemoryBus(inmemory.Config{Mode: inmemory.ModeSync})
	svc := service.NewAdminReportService(reportRepo, &stubReportUserRepo{users: users}, &stubReportGroupRepo{groups: groups}, nil, nil, bus)
	_, _ = event.Subscribe(bus, func(_ context.Context, _ event.AdminReportReviewed) error { return nil })
	_ = bus.Validate()
	return svc, reportRepo
}

func TestAdminReportHandler_SubmitAndPaginationAndReviewHTTPStatuses(t *testing.T) {
	svc, reportRepo := newReportHandlerTestSvc()

	// 1. Inactive user -> 403 USER_INACTIVE
	inactiveRouter := setupReportHandlerRouter(2, enum.UserRoleUser, svc)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reports", bytes.NewBufferString(`{"reported_group_id":10,"reason":"SPAM","description":"Spam messages here"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	inactiveRouter.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for inactive user, got %d body=%s", w.Code, w.Body.String())
	}

	// 2. Non-existent group -> 404 GROUP_NOT_FOUND
	userRouter := setupReportHandlerRouter(1, enum.UserRoleUser, svc)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/reports", bytes.NewBufferString(`{"reported_group_id":999,"reason":"SPAM","description":"Spam messages here"}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	userRouter.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing group, got %d body=%s", w.Code, w.Body.String())
	}

	// 3. Valid group report -> 201 with reported_group summary
	req = httptest.NewRequest(http.MethodPost, "/api/v1/reports", bytes.NewBufferString(`{"reported_group_id":10,"reason":"SPAM","description":"Spam messages here"}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	userRouter.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", w.Code, w.Body.String())
	}
	var createEnv struct {
		Success bool               `json:"success"`
		Data    dto.ReportResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &createEnv); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}
	if createEnv.Data.Status != enum.ReportStatusPending || !createEnv.Data.CanEdit {
		t.Fatalf("unexpected initial report: %+v", createEnv.Data)
	}
	if createEnv.Data.ReportedGroup == nil || createEnv.Data.ReportedGroup.Title != "Shiraz Trip" {
		t.Fatalf("expected reported_group in JSON response, got %+v", createEnv.Data.ReportedGroup)
	}

	// 4. ListMyReports invalid pagination -> 400
	for _, query := range []string{"?page=0", "?page=abc", "?limit=0", "?limit=101"} {
		req = httptest.NewRequest(http.MethodGet, "/api/v1/reports/my"+query, nil)
		w = httptest.NewRecorder()
		userRouter.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for /reports/my%s, got %d body=%s", query, w.Code, w.Body.String())
		}
	}

	// 5. AdminListReports invalid pagination -> 400, valid filter binds reviewed_by_user_id & resolved_at
	adminRouter := setupReportHandlerRouter(9, enum.UserRoleAdmin, svc)
	for _, query := range []string{"?page=0", "?limit=101", "?page=abc"} {
		req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports"+query, nil)
		w = httptest.NewRecorder()
		adminRouter.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for /admin/reports%s, got %d body=%s", query, w.Code, w.Body.String())
		}
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports?reviewed_by_user_id=9&order_by=resolved_at&order_desc=false", nil)
	w = httptest.NewRecorder()
	adminRouter.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid admin filter, got %d body=%s", w.Code, w.Body.String())
	}
	if reportRepo.lastFilter.ReviewedByUserID == nil || *reportRepo.lastFilter.ReviewedByUserID != 9 || reportRepo.lastFilter.OrderBy != "resolved_at" || reportRepo.lastFilter.OrderDesc {
		t.Fatalf("unexpected bound filter: %+v", reportRepo.lastFilter)
	}

	// 6. Only a single final response is allowed.
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/reports/1/review", bytes.NewBufferString(`{"status":"PENDING","response":"Invalid transition"}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	adminRouter.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for PENDING review status, got %d body=%s", w.Code, w.Body.String())
	}

	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/reports/1/review", bytes.NewBufferString(`{"status":"RESOLVED","response":"Confirmed and warned"}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	adminRouter.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 resolving report, got %d body=%s", w.Code, w.Body.String())
	}

	req = httptest.NewRequest(http.MethodPatch, "/api/v1/reports/1", bytes.NewBufferString(`{"description":"Attempt edit after review"}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	userRouter.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 updating non-pending report, got %d body=%s", w.Code, w.Body.String())
	}

	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/reports/1/review", bytes.NewBufferString(`{"status":"RESOLVED","response":"Duplicate review"}`))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	adminRouter.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 reviewing already resolved report, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestAdminReportHandler_TechnicalTicketScreenshot(t *testing.T) {
	svc, _ := newReportHandlerTestSvc()
	reporter := setupReportHandlerRouter(1, enum.UserRoleUser, svc)
	admin := setupReportHandlerRouter(9, enum.UserRoleAdmin, svc)

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("report_type", "TECHNICAL"); err != nil {
		t.Fatal(err)
	}
	if err := form.WriteField("description", "The expense button is not working."); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("screenshot", "screen.png")
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(part, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reports", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	reporter.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create multipart ticket: %d %s", w.Code, w.Body)
	}
	var result struct {
		Data dto.ReportResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	ticket := result.Data
	if ticket.Screenshot == nil || ticket.Type == nil || *ticket.Type != enum.ReportTypeTechnical ||
		ticket.Status != enum.ReportStatusPending || ticket.ReportedUserID != nil || ticket.ReportedGroupID != nil {
		t.Fatalf("invalid technical ticket: %+v", ticket)
	}

	for _, app := range []*gin.Engine{reporter, admin} {
		w = httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, ticket.Screenshot.DownloadURL, nil))
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("unexpected screenshot response: %d %v", w.Code, w.Header())
		}
		if _, err := png.Decode(w.Body); err != nil {
			t.Fatalf("response is not PNG: %v", err)
		}
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/reports", bytes.NewBufferString(`{"report_type":"TECHNICAL","description":"The expense button is not working.","status":"RESOLVED"}`))
	req.Header.Set("Content-Type", "application/json")
	reporter.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest || !bytes.Contains(w.Body.Bytes(), []byte("INVALID_REPORT_STATUS")) {
		t.Fatalf("accepted client initial status: %d %s", w.Code, w.Body)
	}
}

func TestAdminReportHandler_RejectsInvalidStatus(t *testing.T) {
	svc, _ := newReportHandlerTestSvc()
	admin := setupReportHandlerRouter(9, enum.UserRoleAdmin, svc)
	for _, status := range []string{"UNDER_REVIEW", "REJECTED", "DISMISSED", "UNKNOWN", "pending"} {
		w := httptest.NewRecorder()
		admin.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports?status="+status, nil))
		if w.Code != http.StatusBadRequest || !bytes.Contains(w.Body.Bytes(), []byte("INVALID_REPORT_STATUS")) {
			t.Fatalf("list accepted status %q: %d %s", status, w.Code, w.Body)
		}
		body, err := json.Marshal(dto.ReviewReportRequest{Status: enum.ReportStatus(status), Response: "Attempt invalid resolution"})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/reports/1/review", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w = httptest.NewRecorder()
		admin.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest || !bytes.Contains(w.Body.Bytes(), []byte("INVALID_REPORT_STATUS")) {
			t.Fatalf("review accepted status %q: %d %s", status, w.Code, w.Body)
		}
	}
}
