package router

import (
	"io/fs"
	"net/http"

	"github.com/Doratou/Backend/internal/application/adapter"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
	"github.com/Doratou/Backend/internal/domain/repository/cache"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
	"github.com/Doratou/Backend/internal/infrastructure/telemetry"
	"github.com/Doratou/Backend/internal/presentation/api/middleware"
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

// Dependencies bundles all handlers and presentation dependencies needed to wire routes.
type Dependencies struct {
	AttachmentHandler          *handler.AttachmentHandler
	AuthHandler                *handler.AuthHandler
	UserHandler                *handler.UserHandler
	AdminStatisticsHandler     *handler.AdminStatisticsHandler
	AdminPricingHandler        *handler.AdminPricingHandler
	CaptchaHandler             *handler.CaptchaHandler
	AdminReportHandler         *handler.AdminReportHandler
	FriendshipHandler          *handler.FriendshipHandler
	GroupHandler               *handler.GroupHandler
	GroupPlanHandler           *handler.GroupPlanHandler
	PollHandler                *handler.PollHandler
	ChecklistHandler           *handler.ChecklistHandler
	GalleryHandler             *handler.GalleryHandler
	ExpenseHandler             *handler.ExpenseHandler
	SettlementHandler          *handler.SettlementHandler
	FinancialReportHandler     *handler.FinancialReportHandler
	LuckyDrawHandler           *handler.LuckyDrawHandler
	HamyarHandler              *handler.HamyarHandler
	InviteHandler              *handler.InviteHandler
	NotificationHandler        *handler.NotificationHandler
	BadgeHandler               *handler.BadgeHandler
	TokenPriceHandler          *handler.TokenPriceHandler
	WalletHandler              *handler.WalletHandler
	WSHandler                  *handler.WSHandler
	TelegramAccountLinkHandler *handler.TelegramAccountLinkHandler
	CaptchaService             adapter.CaptchaService
	CaptchaEnabled             bool
	TokenMaker                 jwt.TokenMaker
	TokenRepo                  cache.AuthnTokenRepository
	EmailFontFiles             fs.FS
	RateLimiters               RouteLimiters
	Logger                     domainlogger.Logger
	Telemetry                  *telemetry.Runtime
	DevGinLogger               bool
}

// New builds the fully configured Gin engine with global middlewares and versioned routes.
func New(deps Dependencies) *gin.Engine {
	engine := gin.New()
	middlewares := []gin.HandlerFunc{middleware.Tracing(deps.Telemetry)}
	if deps.DevGinLogger {
		middlewares = append(middlewares, gin.Logger())
	}
	middlewares = append(middlewares, middleware.RequestLogger(deps.Logger), middleware.CORS())
	engine.Use(middlewares...)
	if deps.EmailFontFiles != nil {
		RegisterEmailFontRoutes(engine, deps.EmailFontFiles)
	}

	engine.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})

	// OAuth2 & Telegram Link developer test UIs
	engine.GET("/oauth-test", handler.OAuthTestUI)
	engine.GET("/telegram-link-test", handler.TelegramLinkTestUI)

	var authMiddleware gin.HandlerFunc
	var optionalAuthMiddleware gin.HandlerFunc
	if deps.TokenMaker != nil && deps.TokenRepo != nil {
		var hooks []gin.HandlerFunc
		if deps.GroupPlanHandler != nil {
			hooks = append(hooks, deps.GroupPlanHandler.AdvanceDueGroup)
		}
		authMiddleware = middleware.Auth(deps.TokenMaker, deps.TokenRepo, hooks...)
		optionalAuthMiddleware = middleware.OptionalAuth(deps.TokenMaker, deps.TokenRepo)
	}

	var captchaMiddleware gin.HandlerFunc
	if deps.CaptchaService != nil {
		captchaMiddleware = middleware.CaptchaGuard(deps.CaptchaService, deps.CaptchaEnabled)
	}

	v1 := engine.Group("/api/v1")
	if deps.RateLimiters.GlobalIP != nil {
		v1.Use(deps.RateLimiters.GlobalIP)
	}
	if deps.GroupPlanHandler != nil {
		plans := v1.Group("/groups/:groupID", authMiddleware)
		plans.GET("/plan", withChain(deps.RateLimiters.Read, deps.GroupPlanHandler.Get)...)
		plans.POST("/premium/quote", withChain(deps.RateLimiters.GroupWrite, deps.GroupPlanHandler.Quote)...)
		plans.POST("/premium/purchases", withChain(deps.RateLimiters.AIHeavy, deps.GroupPlanHandler.Purchase)...)
		plans.GET("/premium/payments", withChain(deps.RateLimiters.Read, deps.GroupPlanHandler.ListPremiumPayments)...)
		plans.POST("/premium/payments/share", withChain(deps.RateLimiters.GroupWrite, deps.GroupPlanHandler.SharePremiumPayments)...)
	}
	RegisterAuthRoutes(v1, deps.AuthHandler, authMiddleware, captchaMiddleware, deps.RateLimiters)
	if deps.UserHandler != nil {
		RegisterUserRoutes(v1, deps.UserHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.TelegramAccountLinkHandler != nil {
		RegisterTelegramRoutes(v1, deps.TelegramAccountLinkHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.AdminStatisticsHandler != nil {
		registerAdminStatisticsRoutes(v1, deps.AdminStatisticsHandler, authMiddleware, deps.RateLimiters)
	}
	registerAdminPricingRoutes(v1, deps.AdminPricingHandler, authMiddleware, deps.RateLimiters)
	registerAdminGroupRoutes(v1, deps, authMiddleware)
	RegisterCaptchaRoutes(v1, deps.CaptchaHandler, deps.RateLimiters)
	RegisterAttachmentRoutes(v1, deps.AttachmentHandler, authMiddleware, optionalAuthMiddleware, deps.RateLimiters)
	RegisterAdminReportRoutes(v1, deps.AdminReportHandler, authMiddleware, deps.RateLimiters)

	if deps.FriendshipHandler != nil {
		RegisterFriendshipRoutes(v1, deps.FriendshipHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.GroupHandler != nil {
		RegisterGroupRoutes(v1, deps.GroupHandler, authMiddleware, deps.RateLimiters)
		if deps.PollHandler != nil {
			RegisterPollRoutes(v1, deps.PollHandler, authMiddleware, deps.RateLimiters)
		}
	}
	if deps.InviteHandler != nil {
		RegisterInviteRoutes(v1, deps.InviteHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.LuckyDrawHandler != nil {
		RegisterLuckyDrawRoutes(v1, deps.LuckyDrawHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.ExpenseHandler != nil {
		RegisterExpenseRoutes(v1, deps.ExpenseHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.ChecklistHandler != nil {
		RegisterChecklistRoutes(v1, deps.ChecklistHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.GalleryHandler != nil {
		RegisterGalleryRoutes(v1, deps.GalleryHandler, authMiddleware, deps.RateLimiters)
	}

	if deps.SettlementHandler != nil {
		RegisterSettlementRoutes(v1, deps.SettlementHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.FinancialReportHandler != nil {
		RegisterFinancialReportRoutes(v1, deps.FinancialReportHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.HamyarHandler != nil {
		RegisterHamyarRoutes(v1, deps.HamyarHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.NotificationHandler != nil {
		RegisterNotificationRoutes(v1, deps.NotificationHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.BadgeHandler != nil {
		RegisterBadgeRoutes(v1, deps.BadgeHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.TokenPriceHandler != nil {
		RegisterTokenPriceRoutes(v1, deps.TokenPriceHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.WalletHandler != nil {
		RegisterWalletRoutes(v1, deps.WalletHandler, authMiddleware, deps.RateLimiters)
	}
	if deps.WSHandler != nil {
		RegisterWSRoutes(v1, deps.WSHandler, authMiddleware, deps.RateLimiters)
	}

	return engine
}
