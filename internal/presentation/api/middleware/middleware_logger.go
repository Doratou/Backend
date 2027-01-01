package middleware

import (
	"fmt"
	"net/http"
	"regexp"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/Doratou/Backend/internal/domain/exception"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const LogErrorKey = "logger.operation_error"
const LogErrorCodeKey = "logger.error_code"

var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

var routeLogFields = map[string]string{
	"groupID": "group_id", "pollID": "poll_id", "itemID": "item_id",
	"expenseID": "expense_id", "settlementID": "settlement_id",
	"transactionID": "transaction_id", "attachmentID": "attachment_id",
	"memberID": "member_id", "userID": "target_user_id", "id": "resource_id",
	"drawID": "draw_id", "inviteID": "invite_id", "suggestionID": "suggestion_id",
}

func RequestLogger(log domainlogger.Logger) gin.HandlerFunc {
	log = domainlogger.OrNop(log)
	return func(c *gin.Context) {
		start := time.Now()
		id := c.GetHeader("X-Request-ID")
		if !validRequestID.MatchString(id) {
			id = uuid.NewString()
		}
		ctx := domainlogger.ContextWithRequestID(c.Request.Context(), id)
		ctx = domainlogger.ContextWithLogger(ctx, log)
		c.Request = c.Request.WithContext(ctx)
		c.Header("X-Request-ID", id)
		var panicFields []domainlogger.Field
		defer func() {
			ctx := c.Request.Context()
			if recovered := recover(); recovered != nil {
				panicFields = []domainlogger.Field{
					domainlogger.String("panic_type", fmt.Sprintf("%T", recovered)),
					domainlogger.String("stack", string(debug.Stack())),
				}
				c.Set(LogErrorCodeKey, exception.ErrInternal.Code)
				if !c.Writer.Written() {
					c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
						"success": false, "code": exception.ErrInternal.Code, "error": exception.ErrInternal.Message,
					})
				}
				c.Abort()
			}
			route := c.FullPath()
			if route == "" {
				route = "<unmatched>"
			}
			userID, _ := tokencontext.GetUserID(c)
			fields := []domainlogger.Field{
				domainlogger.String("event", "http.request"),
				domainlogger.String("method", c.Request.Method),
				domainlogger.String("route", route),
				domainlogger.Int("status", c.Writer.Status()),
				domainlogger.Int64("duration_ms", time.Since(start).Milliseconds()),
				domainlogger.Int64("response_bytes", int64(max(0, c.Writer.Size()))),
				domainlogger.Int64("user_id", userID),
			}
			for _, param := range c.Params {
				key, ok := routeLogFields[param.Key]
				if !ok {
					continue
				}
				if value, err := strconv.ParseInt(param.Value, 10, 64); err == nil {
					fields = append(fields, domainlogger.Int64(key, value))
				}
			}
			if code, ok := c.Get(LogErrorCodeKey); ok {
				fields = append(fields, domainlogger.Any("error_code", code))
			}
			if c.Writer.Status() >= 500 {
				if err, ok := c.Get(LogErrorKey); ok {
					fields = append(fields, domainlogger.Any("error", err))
				}
			}
			fields = append(fields, panicFields...)
			switch {
			case len(panicFields) > 0 || c.Writer.Status() >= 500:
				log.Error(ctx, "http request completed", fields...)
			case c.Writer.Status() >= 400:
				log.Warn(ctx, "http request completed", fields...)
			case route == "/health" || c.Request.Method == http.MethodOptions:
				log.Debug(ctx, "http request completed", fields...)
			default:
				log.Info(ctx, "http request completed", fields...)
			}
		}()
		c.Next()
	}
}
