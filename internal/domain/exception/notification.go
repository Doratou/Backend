package exception

import (
	"errors"
	"net/http"
)

var (
	ErrDomainNotificationNotFound                = errors.New("notification not found")
	ErrDomainNotificationPreferenceNotFound      = errors.New("notification preference not found")
	ErrDomainNotificationPreferenceAlreadyExists = errors.New("notification preference already exists")
	ErrDomainNotificationPreferenceUnsupported   = errors.New("notification event is not supported on this platform")
	ErrDomainNotificationPreferenceMandatory     = errors.New("mandatory notification event cannot be modified")
)

// Notification domain and application errors
var (
	ErrNotificationNotFound = &AppError{
		Code:       "NOTIFICATION_NOT_FOUND",
		Message:    "notification not found",
		HTTPStatus: http.StatusNotFound,
		Err:        ErrDomainNotificationNotFound,
	}
	ErrNotificationPreferenceNotFound = &AppError{
		Code:       "NOTIFICATION_PREFERENCE_NOT_FOUND",
		Message:    "notification preference not found",
		HTTPStatus: http.StatusNotFound,
		Err:        ErrDomainNotificationPreferenceNotFound,
	}
	ErrNotificationPreferenceAlreadyExists = &AppError{
		Code:       "NOTIFICATION_PREFERENCE_ALREADY_EXISTS",
		Message:    "notification preference already exists",
		HTTPStatus: http.StatusConflict,
		Err:        ErrDomainNotificationPreferenceAlreadyExists,
	}
	ErrNotificationPreferenceUnsupported = &AppError{
		Code:       "NOTIFICATION_PREFERENCE_UNSUPPORTED",
		Message:    "notification event is not supported on the specified platform",
		HTTPStatus: http.StatusBadRequest,
		Err:        ErrDomainNotificationPreferenceUnsupported,
	}
	ErrNotificationPreferenceMandatory = &AppError{
		Code:       "NOTIFICATION_PREFERENCE_MANDATORY",
		Message:    "mandatory notification event cannot be modified or disabled",
		HTTPStatus: http.StatusBadRequest,
		Err:        ErrDomainNotificationPreferenceMandatory,
	}
)
