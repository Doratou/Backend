package router

import (
	"io/fs"
	"net/http"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/domain/repository/cache"
	"github.com/Doratou/Backend/internal/infrastructure/jwt"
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
	TokenPriceHandler          *handler.TokenPriceHandler
	WalletHandler              *handler.WalletHandler
	WSHandler                  *handler.WSHandler
	TelegramAccountLinkHandler *handler.TelegramAccountLinkHandler
	CaptchaService             adapter.CaptchaService
	CaptchaEnabled             bool
	TokenMaker                 jwt.TokenMaker
	TokenRepo                  cache.AuthnTokenRepository
	EmailFontFiles             fs.FS
}

// New builds the fully configured Gin engine with global middlewares and versioned routes.
func New(deps Dependencies) *gin.Engine {
	engine := gin.New()
	engine.Use(gin.Logger(), gin.Recovery(), middleware.CORS())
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
	if deps.GroupPlanHandler != nil {
		plans := v1.Group("/groups/:groupID", authMiddleware)
		plans.GET("/plan", deps.GroupPlanHandler.Get)
		plans.POST("/premium/quote", deps.GroupPlanHandler.Quote)
		plans.POST("/premium/purchases", deps.GroupPlanHandler.Purchase)
		plans.GET("/premium/payments", deps.GroupPlanHandler.ListPremiumPayments)
		plans.POST("/premium/payments/share", deps.GroupPlanHandler.SharePremiumPayments)
	}
	RegisterAuthRoutes(v1, deps.AuthHandler, authMiddleware, captchaMiddleware)
	if deps.UserHandler != nil {
		RegisterUserRoutes(v1, deps.UserHandler, authMiddleware)
	}
	if deps.TelegramAccountLinkHandler != nil {
		tg := v1.Group("/users/me/telegram", authMiddleware)
		{
			tg.GET("", deps.TelegramAccountLinkHandler.GetLinkStatus)
			tg.POST("/link-token", deps.TelegramAccountLinkHandler.CreateLinkToken)
			tg.DELETE("", deps.TelegramAccountLinkHandler.UnlinkTelegram)
		}
	}
	if deps.AdminStatisticsHandler != nil {
		registerAdminStatisticsRoutes(v1, deps.AdminStatisticsHandler, authMiddleware)
	}
	registerAdminPricingRoutes(v1, deps.AdminPricingHandler, authMiddleware)
	registerAdminGroupRoutes(v1, deps, authMiddleware)
	RegisterCaptchaRoutes(v1, deps.CaptchaHandler)
	RegisterAttachmentRoutes(v1, deps.AttachmentHandler, authMiddleware, optionalAuthMiddleware)
	RegisterAdminReportRoutes(v1, deps.AdminReportHandler, authMiddleware)

	if deps.FriendshipHandler != nil {
		RegisterFriendshipRoutes(v1, deps.FriendshipHandler, authMiddleware)
	}
	if deps.GroupHandler != nil {
		RegisterGroupRoutes(v1, deps.GroupHandler, authMiddleware)
		if deps.PollHandler != nil {
			RegisterPollRoutes(v1, deps.PollHandler, authMiddleware)
		}
	}
	if deps.InviteHandler != nil {
		RegisterInviteRoutes(v1, deps.InviteHandler, authMiddleware)
	}
	if deps.LuckyDrawHandler != nil {
		RegisterLuckyDrawRoutes(v1, deps.LuckyDrawHandler, authMiddleware)
	}
	if deps.ExpenseHandler != nil {
		RegisterExpenseRoutes(v1, deps.ExpenseHandler, authMiddleware)
	}
	if deps.ChecklistHandler != nil {
		RegisterChecklistRoutes(v1, deps.ChecklistHandler, authMiddleware)
	}
	if deps.GalleryHandler != nil {
		RegisterGalleryRoutes(v1, deps.GalleryHandler, authMiddleware)
	}

	if deps.SettlementHandler != nil {
		RegisterSettlementRoutes(v1, deps.SettlementHandler, authMiddleware)
	}
	if deps.FinancialReportHandler != nil {
		RegisterFinancialReportRoutes(v1, deps.FinancialReportHandler, authMiddleware)
	}
	if deps.HamyarHandler != nil {
		RegisterHamyarRoutes(v1, deps.HamyarHandler, authMiddleware)
	}
	if deps.NotificationHandler != nil {
		RegisterNotificationRoutes(v1, deps.NotificationHandler, authMiddleware)
	}
	if deps.TokenPriceHandler != nil {
		RegisterTokenPriceRoutes(v1, deps.TokenPriceHandler, authMiddleware)
	}
	if deps.WalletHandler != nil {
		RegisterWalletRoutes(v1, deps.WalletHandler, authMiddleware)
	}
	if deps.WSHandler != nil {
		RegisterWSRoutes(v1, deps.WSHandler, authMiddleware)
	}

	return engine
}
