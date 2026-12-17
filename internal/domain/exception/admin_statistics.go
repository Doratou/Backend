package exception

import "net/http"

var ErrAdminStatisticsUnavailable = &AppError{
	Code:       "ADMIN_STATISTICS_UNAVAILABLE",
	Message:    "statistics are temporarily unavailable, please retry",
	HTTPStatus: http.StatusServiceUnavailable,
}
