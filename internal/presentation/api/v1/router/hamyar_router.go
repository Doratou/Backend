package router

import (
	"github.com/Doratou/Backend/internal/presentation/api/v1/handler"
	"github.com/gin-gonic/gin"
)

func RegisterHamyarRoutes(rg *gin.RouterGroup, h *handler.HamyarHandler, auth gin.HandlerFunc, limiters ...RouteLimiters) {
	if auth == nil {
		panic("hamyar routes require authentication middleware")
	}
	rl := resolveLimiters(limiters)
	hamyar := rg.Group("/groups/:groupID/hamyar", auth)
	{
		hamyar.GET("/trip-suggestions", withChain(rl.Read, h.RequireGroupMember(), h.ListSuggestions)...)
		hamyar.GET("/trip-suggestions/:suggestionID", withChain(rl.Read, h.RequireGroupMember(), h.GetSuggestion)...)
	}

	ownerHamyar := rg.Group("/groups/:groupID/hamyar", auth, h.RequireGroupOwner())
	{
		ownerHamyar.POST("/trip-suggestions", withChain(rl.AIHeavy, h.Suggest)...)
		ownerHamyar.GET("/weather", withChain(rl.Weather, h.Forecast)...)
		ownerHamyar.GET("/weather/cached", withChain(rl.Weather, h.CachedForecast)...)
		ownerHamyar.GET("/cities", withChain(rl.Read, h.PopularCities)...)
	}
}
