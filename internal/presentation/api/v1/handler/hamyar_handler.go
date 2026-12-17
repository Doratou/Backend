package handler

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/application/service"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/tokencontext"
	"github.com/gin-gonic/gin"
)

type HamyarHandler struct {
	tripSuggestion adapter.TripSuggestionService
	weather        service.WeatherService
	groups         adapter.GroupService
}

func NewHamyarHandler(tripSuggestion adapter.TripSuggestionService, weather service.WeatherService, groups adapter.GroupService) *HamyarHandler {
	return &HamyarHandler{tripSuggestion: tripSuggestion, weather: weather, groups: groups}
}

func (h *HamyarHandler) RequireGroupOwner() gin.HandlerFunc {
	return func(c *gin.Context) {
		groupID, err := parseIDParam(c, "groupID")
		if err != nil || groupID <= 0 {
			failLogged(c, exception.ErrGroupInvalidID)
			c.Abort()
			return
		}
		userID, ok := tokencontext.GetUserID(c)
		role, roleOK := tokencontext.GetUserRole(c)
		if !ok || !roleOK {
			failLogged(c, exception.ErrMissingToken)
			c.Abort()
			return
		}
		group, err := h.groups.Get(c.Request.Context(), userID, role, groupID)
		if err != nil {
			failLogged(c, err)
			c.Abort()
			return
		}
		if group.CreatedByUserID != userID {
			failLogged(c, exception.ErrGroupOwnerRequired)
			c.Abort()
			return
		}
		c.Next()
	}
}

func (h *HamyarHandler) RequireGroupMember() gin.HandlerFunc {
	return func(c *gin.Context) {
		groupID, err := parseIDParam(c, "groupID")
		if err != nil || groupID <= 0 {
			failLogged(c, exception.ErrGroupInvalidID)
			c.Abort()
			return
		}
		userID, ok := tokencontext.GetUserID(c)
		if !ok {
			failLogged(c, exception.ErrMissingToken)
			c.Abort()
			return
		}
		isMember, err := h.groups.IsActiveMember(c.Request.Context(), groupID, userID)
		if err != nil {
			failLogged(c, err)
			c.Abort()
			return
		}
		if !isMember {
			failLogged(c, exception.ErrGroupForbidden)
			c.Abort()
			return
		}
		c.Next()
	}
}

func (h *HamyarHandler) ListSuggestions(c *gin.Context) {
	groupID, err := parseIDParam(c, "groupID")
	if err != nil || groupID <= 0 {
		failLogged(c, exception.ErrGroupInvalidID)
		return
	}
	page, limit, offset, err := parsePagination(c)
	if err != nil {
		failLogged(c, exception.ErrGroupInvalidPagination)
		return
	}
	result, err := h.tripSuggestion.ListByGroup(c.Request.Context(), groupID, page, limit, offset)
	if err != nil {
		log.Printf("list trip suggestions error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	success(c, http.StatusOK, dto.PaginatedResponse[dto.TripSuggestionListItem]{
		Items:      result.Items,
		Pagination: dto.PaginationResponse{Page: page, Limit: limit, Total: result.Total},
	})
}

func (h *HamyarHandler) GetSuggestion(c *gin.Context) {
	groupID, err := parseIDParam(c, "groupID")
	if err != nil || groupID <= 0 {
		failLogged(c, exception.ErrGroupInvalidID)
		return
	}
	suggestionID, err := parseIDParam(c, "suggestionID")
	if err != nil || suggestionID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid suggestion id"})
		return
	}
	item, err := h.tripSuggestion.GetByID(c.Request.Context(), groupID, suggestionID)
	if err != nil {
		if errors.Is(err, exception.ErrTripSuggestionNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "trip suggestion not found"})
			return
		}
		log.Printf("get trip suggestion error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	success(c, http.StatusOK, item)
}

func (h *HamyarHandler) Suggest(c *gin.Context) {
	var req dto.TripSuggestionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body", "details": err.Error()})
		return
	}
	groupID, err := parseIDParam(c, "groupID")
	if err != nil {
		failLogged(c, exception.ErrGroupInvalidID)
		return
	}
	userID, ok := tokencontext.GetUserID(c)
	if !ok {
		failLogged(c, exception.ErrMissingToken)
		return
	}
	res, err := h.tripSuggestion.SuggestItems(c.Request.Context(), groupID, userID, req)
	if err != nil {
		var appErr *exception.AppError
		switch {
		case errors.As(err, &appErr):
			failLogged(c, appErr)
		case errors.Is(err, exception.ErrInvalidTripInput):
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		case errors.Is(err, exception.ErrTripSuggestionInProgress):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		case errors.Is(err, exception.ErrAIUnavailable):
			log.Printf("trip suggestion ai error: %v", err)
			c.JSON(http.StatusBadGateway, gin.H{"error": "ai service is currently unavailable, please try again"})
		case errors.Is(err, exception.ErrAIBadResponse):
			log.Printf("trip suggestion ai bad response: %v", err)
			c.JSON(http.StatusBadGateway, gin.H{"error": "ai service returned an invalid response, please try again"})
		default:
			log.Printf("trip suggestion error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		}
		return
	}
	success(c, http.StatusAccepted, res)
}

func parseWeatherForecastParams(c *gin.Context) (float64, float64, string, string, bool) {
	lat, errLat := strconv.ParseFloat(c.Query("lat"), 64)
	lng, errLng := strconv.ParseFloat(c.Query("lng"), 64)
	if errLat != nil || errLng != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "lat and lng query parameters are required numeric coordinates"})
		return 0, 0, "", "", false
	}
	startDate, endDate := c.Query("start_date"), c.Query("end_date")
	const dateLayout = "2006-01-02"
	start, startErr := time.Parse(dateLayout, startDate)
	end, endErr := time.Parse(dateLayout, endDate)
	if startErr != nil || endErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "start_date and end_date are required in YYYY-MM-DD format"})
		return 0, 0, "", "", false
	}
	today, _ := time.Parse(dateLayout, time.Now().UTC().Format(dateLayout))
	latestDate := today.AddDate(0, 0, 14)
	if end.Before(start) || start.Before(today) || start.After(latestDate) || end.After(latestDate) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "start_date and end_date must be between today and " + latestDate.Format(dateLayout) + ", and end_date must be on or after start_date (14-day forecast limit)"})
		return 0, 0, "", "", false
	}
	return lat, lng, startDate, endDate, true
}

func (h *HamyarHandler) Forecast(c *gin.Context) {
	lat, lng, startDate, endDate, ok := parseWeatherForecastParams(c)
	if !ok {
		return
	}
	forecast, err := h.weather.ForecastForDates(c.Request.Context(), lat, lng, startDate, endDate)
	if err != nil {
		if errors.Is(err, exception.ErrInvalidWeatherCoordinates) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		log.Printf("weather forecast error: %v", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "weather service is currently unavailable"})
		return
	}
	c.JSON(http.StatusOK, forecast)
}

func (h *HamyarHandler) CachedForecast(c *gin.Context) {
	lat, lng, startDate, endDate, ok := parseWeatherForecastParams(c)
	if !ok {
		return
	}
	forecast, hit, err := h.weather.CachedForecastForDates(c.Request.Context(), lat, lng, startDate, endDate)
	if err != nil {
		if errors.Is(err, exception.ErrInvalidWeatherCoordinates) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		log.Printf("cached weather forecast error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	if !hit || forecast == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "cached weather forecast not found"})
		return
	}
	c.JSON(http.StatusOK, forecast)
}

func (h *HamyarHandler) PopularCities(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"cities": h.weather.PopularCities()})
}
