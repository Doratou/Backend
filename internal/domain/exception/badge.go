package exception

import (
	"errors"
	"net/http"
)

var (
	ErrDomainBadgeInvalidKey        = errors.New("invalid badge key")
	ErrDomainGroupAwardsNotClosed   = errors.New("group awards are only available after the group is closed")
	ErrDomainBadgeProgressDuplicate = errors.New("badge progress already recorded")
)

var (
	ErrBadgeInvalidKey      = &AppError{Code: "BADGE_INVALID_KEY", Message: "badge key is invalid", HTTPStatus: http.StatusBadRequest, Err: ErrDomainBadgeInvalidKey}
	ErrGroupAwardsNotClosed = &AppError{Code: "GROUP_NOT_CLOSED", Message: "group awards are only issued once the group is closed", HTTPStatus: http.StatusConflict, Err: ErrDomainGroupAwardsNotClosed}
)
