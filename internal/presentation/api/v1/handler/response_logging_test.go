package handler

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/gin-gonic/gin"
)

func TestErrorEnvelopeAndCauseArePreservedForRequestLogger(t *testing.T) {
	gin.SetMode(gin.TestMode)
	response := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(response)
	cause := errors.New("private database failure")
	failLogged(ctx, exception.Wrap(exception.ErrInternal, cause))
	if response.Code != 500 || response.Body.String() != `{"code":"INTERNAL_SERVER_ERROR","error":"an internal server error occurred","success":false}` {
		t.Fatal("public error envelope changed")
	}
	err, ok := ctx.Get(middleware.LogErrorKey)
	if !ok || !errors.Is(err.(error), cause) {
		t.Fatal("technical cause lost")
	}
	if code, _ := ctx.Get(middleware.LogErrorCodeKey); code != exception.ErrInternal.Code {
		t.Fatal("error code lost")
	}
}
