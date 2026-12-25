package exception

import (
	"errors"
	"net/http"
)

var (
	ErrDomainUserNotFound           = errors.New("user not found")
	ErrDomainUserAlreadyExists      = errors.New("user already exists")
	ErrDomainUserEmailAlreadyExists = errors.New("user email already exists")
	ErrDomainUserPhoneAlreadyExists = errors.New("user phone already exists")
	ErrDomainUserInactive           = errors.New("user account is inactive")

	ErrDomainFriendCodeInvalid          = errors.New("friend code is invalid")
	ErrDomainAdminSelfRoleForbidden     = errors.New("administrators cannot change their own role")
	ErrDomainUserCardNumberInvalid      = errors.New("card number is invalid")
	ErrDomainTelegramLinkCodeInvalid    = errors.New("telegram link code is invalid or expired")
	ErrDomainTelegramAlreadyLinkedOther = errors.New("telegram account is already linked to another user")
	ErrDomainUserAlreadyLinkedOtherTG   = errors.New("user is already linked to another telegram account")
	ErrDomainTelegramNotLinked          = errors.New("telegram account is not linked to any doratou user")
)

// User
var (
	ErrUserNotFound           = &AppError{Code: "USER_NOT_FOUND", Message: "user not found", HTTPStatus: http.StatusNotFound, Err: ErrDomainUserNotFound}
	ErrUserAlreadyExists      = &AppError{Code: "USER_ALREADY_EXISTS", Message: "user already exists", HTTPStatus: http.StatusConflict, Err: ErrDomainUserAlreadyExists}
	ErrUserEmailAlreadyExists = &AppError{Code: "USER_EMAIL_ALREADY_EXISTS", Message: "email is already registered", HTTPStatus: http.StatusConflict, Err: ErrDomainUserEmailAlreadyExists}
	ErrUserPhoneAlreadyExists = &AppError{Code: "USER_PHONE_ALREADY_EXISTS", Message: "phone number is already registered", HTTPStatus: http.StatusConflict, Err: ErrDomainUserPhoneAlreadyExists}
	ErrUserInactive           = &AppError{Code: "USER_INACTIVE", Message: "user account is deactivated", HTTPStatus: http.StatusForbidden, Err: ErrDomainUserInactive}
	ErrUserCardNumberInvalid  = &AppError{Code: "USER_CARD_NUMBER_INVALID", Message: "card number must be a valid 16-digit bank card number", HTTPStatus: http.StatusBadRequest, Err: ErrDomainUserCardNumberInvalid}
)

var ErrFriendCodeInvalid = &AppError{
	Code:       "FRIEND_CODE_INVALID",
	Message:    "friend code must start with DR- followed by 5 or 12 letters or digits, excluding 0, 1, I and O",
	HTTPStatus: http.StatusBadRequest,
	Err:        ErrDomainFriendCodeInvalid,
}

var ErrAdminSelfBlock = &AppError{
	Code:       "CANNOT_BLOCK_OWN_ACCOUNT",
	Message:    "administrators cannot block their own account",
	HTTPStatus: http.StatusForbidden,
}

var ErrAdminSelfRoleChange = &AppError{
	Code:       "CANNOT_CHANGE_OWN_ROLE",
	Message:    "administrators cannot change their own role",
	HTTPStatus: http.StatusForbidden,
	Err:        ErrDomainAdminSelfRoleForbidden,
}

var (
	ErrTelegramLinkCodeInvalid = &AppError{
		Code:       "TELEGRAM_LINK_CODE_INVALID",
		Message:    "telegram link code is invalid or expired",
		HTTPStatus: http.StatusBadRequest,
		Err:        ErrDomainTelegramLinkCodeInvalid,
	}
	ErrTelegramAlreadyLinkedToOtherUser = &AppError{
		Code:       "TELEGRAM_ALREADY_LINKED_TO_OTHER_USER",
		Message:    "this telegram account is already linked to another user",
		HTTPStatus: http.StatusConflict,
		Err:        ErrDomainTelegramAlreadyLinkedOther,
	}
	ErrUserAlreadyLinkedToOtherTelegram = &AppError{
		Code:       "USER_ALREADY_LINKED_TO_OTHER_TELEGRAM",
		Message:    "your account is already linked to another telegram account; unlink it first",
		HTTPStatus: http.StatusConflict,
		Err:        ErrDomainUserAlreadyLinkedOtherTG,
	}
	ErrTelegramNotLinked = &AppError{
		Code:       "TELEGRAM_NOT_LINKED",
		Message:    "telegram account is not linked to a doratou account",
		HTTPStatus: http.StatusForbidden,
		Err:        ErrDomainTelegramNotLinked,
	}
)
